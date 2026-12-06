"""Tagging pending photos: download, one CLIP pass per batch, save."""

import logging
import time
from dataclasses import dataclass

import numpy as np
from PIL import Image

import db
from download import Downloader, NoImage
from models import Models
from scoring import Scorer
from timefmt import fmt_duration

log = logging.getLogger("tagger")


@dataclass
class Tally:
    """What this run did so far."""

    done: int = 0
    ok: int = 0
    rejected: int = 0
    failed: int = 0

    def __str__(self) -> str:
        return f"{self.done} photos ({self.ok} ok, {self.rejected} rejected, {self.failed} failed)"


class Tagger:
    def __init__(self, conn, models: Models, scorer: Scorer, args):
        self.conn, self.models, self.scorer = conn, models, scorer
        self.limit, self.batch_size = args.limit, args.batch_size
        self.dl = Downloader(args.delay)
        self.tally = Tally()
        self.skip: set[db.Key] = set()  # failed this run: stay pending, but don't retry them in the same run
        self.start = time.time()

    def run(self) -> None:
        c = db.counts(self.conn)
        log.info(
            "starting: %d pending, %d ok, %d rejected, %d error",
            c.get("pending", 0),
            c.get("ok", 0),
            c.get("rejected", 0),
            c.get("error", 0),
        )
        while rows := self._next_batch():
            images, keys = self._download_all(rows)
            if images:
                self._tag(images, keys)
            self.conn.commit()
            self._log_progress()
        self._log_finished()

    def _next_batch(self) -> list[tuple]:
        if self.limit is not None and self.tally.done >= self.limit:
            return []
        size = self.batch_size if self.limit is None else min(self.batch_size, self.limit - self.tally.done)
        return db.pending(self.conn, size, self.skip)

    def _download_all(self, rows) -> tuple[list[Image.Image], list[db.Key]]:
        images, keys = [], []
        for source, source_id, url, title in rows:
            self.tally.done += 1
            img = self._download((source, source_id), url, title)
            if img is not None:
                images.append(img)
                keys.append((source, source_id))
        return images, keys

    def _download(self, key: db.Key, url: str, title: str) -> Image.Image | None:
        """The photo's image, or None after rejecting it or recording a failure."""
        name = f"{key[0]}/{key[1]}"
        t0 = time.time()
        try:
            img, size = self.dl.image(url)
        except NoImage as e:
            db.reject_without_image(self.conn, key, str(e))
            log.info("%s REJECTED: %s", name, e)
            self.tally.rejected += 1
            return None
        except Exception as e:
            self.tally.failed += 1
            self.skip.add(key)
            log.warning("%s download failed: %s (%s)", name, e, db.fail(self.conn, key, str(e)[:500]))
            return None
        log.info("%s downloaded %d KB in %.2fs  %r", name, size // 1024, time.time() - t0, title[:70])
        return img

    def _tag(self, images: list[Image.Image], keys: list[db.Key]) -> None:
        """One CLIP pass for the whole batch, then a verdict and save per photo."""
        t0 = time.time()
        emb = self.models.embed(images)
        qual = self.models.quality(emb).tolist()
        scores = self.scorer.scores(emb).tolist()
        per_image = (time.time() - t0) / len(images)
        embs = emb.numpy().astype(np.float32)
        for key, q, sc, e in zip(keys, qual, scores, embs):
            name = f"{key[0]}/{key[1]}"
            log.info("%s processed in %.2fs", name, per_image)
            v = self.scorer.verdict(sc)
            db.save(self.conn, key, v.status, v.reason, q, e, sc, self.scorer.genres)
            log.info("%s %s", name, v.describe(q))
            self.tally.ok += v.status == "ok"
            self.tally.rejected += v.status == "rejected"

    def _log_progress(self) -> None:
        pending = db.counts(self.conn).get("pending", 0)
        rate = self.tally.done / max(time.time() - self.start, 1e-6)
        eta = pending / rate if rate > 0 else 0
        log.info(
            "-- batch done: this run %s | %.1f photos/s | %d still pending, ETA %s",
            self.tally,
            rate,
            pending,
            fmt_duration(eta),
        )

    def _log_finished(self) -> None:
        c = db.counts(self.conn)
        log.info(
            "finished: this run %s in %s. Database now: "
            "%d ok, %d rejected, %d pending, %d error. Run `photospots cluster` next.",
            self.tally,
            fmt_duration(time.time() - self.start),
            c.get("ok", 0),
            c.get("rejected", 0),
            c.get("pending", 0),
            c.get("error", 0),
        )
