#!/usr/bin/env python3
"""Tag pending photos with CLIP: reject non-photos, score quality, assign genres.

    python tagger.py                 # tag every pending photo, then exit
    python tagger.py --limit 50      # stop after 50 photos (for trying it out)
    python tagger.py --rescore       # re-apply genres/thresholds from the database
                                     # to already-tagged photos (no downloads)
    python tagger.py --retry-errors  # give photos that failed to download another go

Every photo gets three log lines: downloaded, processed, and its final status
with quality and genres. Progress and an ETA are logged after each batch.

Scoring
  Genres are scored independently (not against each other): for each genre we
  compare the photo to that genre's prompts and to a neutral "a photo"
  baseline, and squash the difference to 0-1. A photo can therefore have
  several genres or none. Thresholds and prompts live in the `genres` table.

  Quality is the LAION aesthetic predictor (roughly 1-10), a small linear
  model trained on OpenAI CLIP ViT-B/32 embeddings, which is why we use the
  OpenAI weights rather than LAION's.
"""
import argparse
import io
import logging
import os
import sys
import time
from dataclasses import dataclass

import numpy as np
import open_clip
import psycopg
import requests
import torch
from PIL import Image, UnidentifiedImageError
from pgvector.psycopg import register_vector

log = logging.getLogger("tagger")

MODEL, PRETRAINED = "ViT-B-32", "openai"
AESTHETIC_URL = "https://github.com/LAION-AI/aesthetic-predictor/raw/main/sa_0_4_vit_b_32_linear.pth"
NEUTRAL_PROMPTS = ["a photo", "a photo of something", "a picture"]
LOGIT_SCALE = 100.0  # CLIP's own temperature
MAX_ATTEMPTS = 3
USER_AGENT = "photospots/0.1 (hobby photo-spot finder; thumbnail tagger)"
MODEL_DIR = os.environ.get("MODEL_DIR", os.path.expanduser("~/.cache/photospots"))
# Test-only: random weights so the pipeline can run without downloading models.
FAKE_WEIGHTS = os.environ.get("TAGGER_FAKE_WEIGHTS") == "1"


# --------------------------------------------------------------------------- models

class Models:
    def __init__(self):
        t0 = time.time()
        if FAKE_WEIGHTS:
            log.warning("TAGGER_FAKE_WEIGHTS=1: using RANDOM weights, results are meaningless")
            torch.manual_seed(0)
        self.clip, _, self.preprocess = open_clip.create_model_and_transforms(
            MODEL, pretrained=None if FAKE_WEIGHTS else PRETRAINED)
        self.clip.eval()
        self.tokenizer = open_clip.get_tokenizer(MODEL)
        self.aesthetic = torch.nn.Linear(512, 1)
        if not FAKE_WEIGHTS:
            self.aesthetic.load_state_dict(torch.load(self._aesthetic_weights(), map_location="cpu"))
        self.aesthetic.eval()
        log.info("models loaded in %.1fs (CLIP %s/%s + LAION aesthetic head)",
                 time.time() - t0, MODEL, "random" if FAKE_WEIGHTS else PRETRAINED)

    @staticmethod
    def _aesthetic_weights() -> str:
        path = os.path.join(MODEL_DIR, "sa_0_4_vit_b_32_linear.pth")
        if not os.path.exists(path):
            os.makedirs(MODEL_DIR, exist_ok=True)
            log.info("downloading aesthetic model from %s", AESTHETIC_URL)
            r = requests.get(AESTHETIC_URL, timeout=60, headers={"User-Agent": USER_AGENT})
            r.raise_for_status()
            with open(path + ".tmp", "wb") as f:
                f.write(r.content)
            os.replace(path + ".tmp", path)
        return path

    @torch.no_grad()
    def text_vector(self, prompts: list[str]) -> torch.Tensor:
        v = self.clip.encode_text(self.tokenizer(prompts))
        v = v / v.norm(dim=-1, keepdim=True)
        v = v.mean(dim=0)
        return v / v.norm()

    @torch.no_grad()
    def embed(self, images: list[Image.Image]) -> torch.Tensor:
        batch = torch.stack([self.preprocess(im) for im in images])
        v = self.clip.encode_image(batch)
        return v / v.norm(dim=-1, keepdim=True)

    @torch.no_grad()
    def quality(self, embeddings: torch.Tensor) -> torch.Tensor:
        return self.aesthetic(embeddings).squeeze(-1)


@dataclass
class Genre:
    id: int
    slug: str
    name: str
    kind: str
    threshold: float


class Scorer:
    """Independent 0-1 score per genre: genre prompts vs a neutral baseline."""

    def __init__(self, models: Models, conn):
        rows = conn.execute(
            "SELECT id, slug, name, kind, prompts, threshold FROM genres ORDER BY sort, id").fetchall()
        if not rows:
            sys.exit("genres table is empty: run `photospots migrate` first")
        self.genres = [Genre(r[0], r[1], r[2], r[3], r[5]) for r in rows]
        self.text = torch.stack([models.text_vector(r[4]) for r in rows])
        self.neutral = models.text_vector(NEUTRAL_PROMPTS)
        log.info("scoring %d genres: %s", len(self.genres),
                 ", ".join(f"{g.slug}{' (reject)' if g.kind == 'reject' else ''}" for g in self.genres))

    def scores(self, emb: torch.Tensor) -> torch.Tensor:
        diff = emb @ self.text.T - (emb @ self.neutral).unsqueeze(-1)
        return torch.sigmoid(LOGIT_SCALE * diff)

    def verdict(self, scores: list[float]) -> tuple[str, str | None, list[tuple[Genre, float]]]:
        """Returns (status, reject_reason, genres passing their threshold, best first)."""
        rejects = [(g, s) for g, s in zip(self.genres, scores) if g.kind == "reject" and s >= g.threshold]
        if rejects:
            g, s = max(rejects, key=lambda x: x[1])
            return "rejected", f"{g.slug} {s:.2f}", []
        passed = [(g, s) for g, s in zip(self.genres, scores) if g.kind == "genre" and s >= g.threshold]
        return "ok", None, sorted(passed, key=lambda x: -x[1])


def describe(status: str, reason: str | None, quality: float, passed: list[tuple[Genre, float]]) -> str:
    if status == "rejected":
        return f"REJECTED ({reason}) quality {quality:.1f}"
    genres = ", ".join(f"{g.slug} {s:.2f}" for g, s in passed) or "none"
    return f"OK quality {quality:.1f}/10 genres: {genres}"


# --------------------------------------------------------------------------- downloads

class Downloader:
    def __init__(self, delay: float):
        self.delay = delay
        self.session = requests.Session()
        self.session.headers["User-Agent"] = USER_AGENT

    def get(self, url: str) -> requests.Response:
        """GET politely; waits out 429/503 using Retry-After, up to 5 tries."""
        for attempt in range(5):
            time.sleep(self.delay)
            r = self.session.get(url, timeout=30)
            if r.status_code not in (429, 503):
                return r
            wait = int(r.headers.get("Retry-After", "0") or 0) or 5 * (attempt + 1)
            log.warning("rate limited by %s (HTTP %d), waiting %ds", url.split("/")[2], r.status_code, wait)
            self.delay = min(self.delay * 2, 5.0)  # stay slower for the rest of the run
            time.sleep(wait)
        return r


# --------------------------------------------------------------------------- database

def connect(url: str):
    conn = psycopg.connect(url)
    register_vector(conn)
    return conn


def counts(conn) -> dict[str, int]:
    return dict(conn.execute("SELECT status, count(*) FROM photos GROUP BY status").fetchall())


def save(conn, key, status, reason, quality, emb, genre_scores, genres):
    source, source_id = key
    conn.execute(
        """UPDATE photos SET status = %s, reject_reason = %s, quality = %s, embedding = %s,
                  tagged_at = now(), tag_error = NULL
           WHERE source = %s AND source_id = %s""",
        (status, reason, quality, emb, source, source_id))
    with conn.cursor() as cur:
        cur.executemany(
            """INSERT INTO photo_genres (source, source_id, genre_id, score) VALUES (%s, %s, %s, %s)
               ON CONFLICT (source, source_id, genre_id) DO UPDATE SET score = EXCLUDED.score""",
            [(source, source_id, g.id, float(s)) for g, s in zip(genres, genre_scores)])


def fail(conn, key, error: str) -> str:
    """Record a failed attempt; after MAX_ATTEMPTS the photo is marked 'error'."""
    row = conn.execute(
        """UPDATE photos SET tag_attempts = tag_attempts + 1, tag_error = %s,
                  status = CASE WHEN tag_attempts + 1 >= %s THEN 'error' ELSE status END
           WHERE source = %s AND source_id = %s RETURNING tag_attempts, status""",
        (error, MAX_ATTEMPTS, *key)).fetchone()
    return f"attempt {row[0]}/{MAX_ATTEMPTS}" + (", giving up (status error)" if row[1] == "error" else ", will retry next run")


# --------------------------------------------------------------------------- modes

def tag_pending(conn, models: Models, scorer: Scorer, args) -> None:
    dl = Downloader(args.delay)
    done = ok = rejected = failed = 0
    skip: set = set()  # photos that failed this run stay pending; don't retry them in the same run
    start = time.time()
    c = counts(conn)
    log.info("starting: %d pending, %d ok, %d rejected, %d error",
             c.get("pending", 0), c.get("ok", 0), c.get("rejected", 0), c.get("error", 0))

    while args.limit is None or done < args.limit:
        size = args.batch_size if args.limit is None else min(args.batch_size, args.limit - done)
        rows = conn.execute(
            """SELECT source, source_id, thumb_url, title FROM photos
               WHERE status = 'pending' ORDER BY fetched_at, source_id LIMIT %s""", (size + len(skip),)).fetchall()
        rows = [r for r in rows if (r[0], r[1]) not in skip][:size]
        if not rows:
            break

        # 1. download
        images, keys = [], []
        for source, source_id, url, title in rows:
            key = (source, source_id)
            name = f"{source}/{source_id}"
            done += 1
            if not url:
                save_rejected_without_image(conn, key, "no thumbnail URL")
                log.info("%s REJECTED (no thumbnail URL)", name)
                rejected += 1
                continue
            t0 = time.time()
            try:
                r = dl.get(url)
                if r.status_code in (404, 410):
                    save_rejected_without_image(conn, key, f"image gone (HTTP {r.status_code})")
                    log.info("%s REJECTED (image gone, HTTP %d)", name, r.status_code)
                    rejected += 1
                    continue
                r.raise_for_status()
                img = Image.open(io.BytesIO(r.content)).convert("RGB")
            except UnidentifiedImageError:
                save_rejected_without_image(conn, key, "unreadable image")
                log.info("%s REJECTED (unreadable image)", name)
                rejected += 1
                continue
            except Exception as e:
                failed += 1
                skip.add(key)
                log.warning("%s download failed: %s (%s)", name, e, fail(conn, key, str(e)[:500]))
                continue
            log.info("%s downloaded %d KB in %.2fs  %r", name, len(r.content) // 1024, time.time() - t0, title[:70])
            images.append(img)
            keys.append(key)

        # 2. process (one CLIP pass for the whole batch)
        if images:
            t0 = time.time()
            emb = models.embed(images)
            qual = models.quality(emb).tolist()
            scores = scorer.scores(emb).tolist()
            per_image = (time.time() - t0) / len(images)
            embs = emb.numpy().astype(np.float32)

            # 3. decide and save
            for i, key in enumerate(keys):
                name = f"{key[0]}/{key[1]}"
                log.info("%s processed in %.2fs", name, per_image)
                status, reason, passed = scorer.verdict(scores[i])
                save(conn, key, status, reason, qual[i], embs[i], scores[i], scorer.genres)
                log.info("%s %s", name, describe(status, reason, qual[i], passed))
                ok += status == "ok"
                rejected += status == "rejected"
        conn.commit()

        # progress
        c = counts(conn)
        pending = c.get("pending", 0)
        rate = done / max(time.time() - start, 1e-6)
        eta = pending / rate if rate > 0 else 0
        log.info("-- batch done: this run %d photos (%d ok, %d rejected, %d failed) | %.1f photos/s | "
                 "%d still pending, ETA %s", done, ok, rejected, failed, rate, pending, fmt_duration(eta))

    c = counts(conn)
    log.info("finished: this run %d photos (%d ok, %d rejected, %d failed) in %s. Database now: "
             "%d ok, %d rejected, %d pending, %d error. Run `photospots cluster` next.",
             done, ok, rejected, failed, fmt_duration(time.time() - start),
             c.get("ok", 0), c.get("rejected", 0), c.get("pending", 0), c.get("error", 0))


def save_rejected_without_image(conn, key, reason: str) -> None:
    conn.execute(
        """UPDATE photos SET status = 'rejected', reject_reason = %s, tagged_at = now(), tag_error = NULL
           WHERE source = %s AND source_id = %s""", (reason, *key))


def rescore(conn, scorer: Scorer) -> None:
    """Re-apply genres and thresholds to every photo that has an embedding."""
    start = time.time()
    total = changed = 0
    log.info("rescoring tagged photos from stored embeddings (no downloads)")
    with conn.cursor(name="emb") as cur:  # server-side cursor: don't load everything at once
        cur.itersize = 2000
        cur.execute("""SELECT source, source_id, status, reject_reason, quality, embedding FROM photos
                       WHERE embedding IS NOT NULL
                         AND (status = 'ok' OR (status = 'rejected' AND reject_reason !~ '^(image gone|unreadable|no thumbnail)'))""")
        while batch := cur.fetchmany(2000):
            emb = torch.tensor(np.stack([as_array(r[5]) for r in batch]))
            scores = scorer.scores(emb).tolist()
            with conn.transaction():
                for r, sc in zip(batch, scores):
                    key, old_status, old_reason = (r[0], r[1]), r[2], r[3]
                    status, reason, passed = scorer.verdict(sc)
                    save(conn, key, status, reason, r[4], r[5], sc, scorer.genres)
                    if status != old_status:
                        changed += 1
                        log.info("%s/%s %s -> %s", key[0], key[1], old_status, describe(status, reason, r[4], passed))
            total += len(batch)
            log.info("-- rescored %d photos, %d changed status", total, changed)
    conn.commit()
    log.info("rescore finished in %s: %d photos, %d changed status. Run `photospots cluster` next.",
             fmt_duration(time.time() - start), total, changed)


def as_array(v) -> np.ndarray:
    """pgvector returns numpy arrays in older versions and Vector objects in newer ones."""
    return np.asarray(v.to_numpy() if hasattr(v, "to_numpy") else v, dtype=np.float32)


def fmt_duration(seconds: float) -> str:
    seconds = int(seconds)
    if seconds < 60:
        return f"{seconds}s"
    if seconds < 3600:
        return f"{seconds // 60}m{seconds % 60:02d}s"
    return f"{seconds // 3600}h{seconds % 3600 // 60:02d}m"


def main() -> None:
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("--limit", type=int, help="stop after this many photos")
    p.add_argument("--batch-size", type=int, default=32)
    p.add_argument("--delay", type=float, default=0.25, help="seconds between thumbnail downloads")
    p.add_argument("--rescore", action="store_true", help="re-apply genre prompts/thresholds, no downloads")
    p.add_argument("--retry-errors", action="store_true", help="move photos with status 'error' back to pending")
    p.add_argument("--log-file", help="also write the log to this file")
    args = p.parse_args()

    handlers = [logging.StreamHandler(sys.stdout)]
    if args.log_file:
        handlers.append(logging.FileHandler(args.log_file))
    # Root at WARNING hides libraries' chatter (open_clip logs a lot at INFO);
    # our own logger stays at INFO.
    logging.basicConfig(level=logging.WARNING, format="%(asctime)s %(levelname)-5s %(message)s",
                        datefmt="%H:%M:%S", handlers=handlers)
    log.setLevel(logging.INFO)
    torch.set_num_threads(os.cpu_count() or 1)

    conn = connect(os.environ.get("DATABASE_URL", "postgres://spots:spots@localhost:5432/photospots"))
    if args.retry_errors:
        n = conn.execute("UPDATE photos SET status = 'pending', tag_attempts = 0 WHERE status = 'error'").rowcount
        conn.commit()
        log.info("moved %d photos from error back to pending", n)

    models = Models()
    scorer = Scorer(models, conn)
    if args.rescore:
        rescore(conn, scorer)
    else:
        tag_pending(conn, models, scorer, args)


if __name__ == "__main__":
    try:
        main()
    except KeyboardInterrupt:
        log.info("interrupted; finished batches are saved, run again to continue")
