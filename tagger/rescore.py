"""Re-applying genres and thresholds to stored embeddings, without downloads."""

import logging
import time

import numpy as np
import torch

import db
from scoring import Scorer
from timefmt import fmt_duration

log = logging.getLogger("tagger")

BATCH = 2000


def rescore(conn, scorer: Scorer) -> None:
    """Re-apply genres and thresholds to every photo that has an embedding."""
    start = time.time()
    total = changed = 0
    log.info("rescoring tagged photos from stored embeddings (no downloads)")
    for batch in db.tagged(conn, BATCH):
        changed += rescore_batch(conn, scorer, batch)
        total += len(batch)
        log.info("-- rescored %d photos, %d changed status", total, changed)
    conn.commit()
    log.info(
        "rescore finished in %s: %d photos, %d changed status. Run `photospots cluster` next.",
        fmt_duration(time.time() - start),
        total,
        changed,
    )


def rescore_batch(conn, scorer: Scorer, batch) -> int:
    """Saves new scores and verdicts for a batch; returns how many changed status."""
    emb = torch.tensor(np.stack([as_array(r[5]) for r in batch]))
    scores = scorer.scores(emb).tolist()
    changed = 0
    with conn.transaction():
        for (source, source_id, old_status, _, quality, embedding), sc in zip(batch, scores):
            v = scorer.verdict(sc)
            db.save(conn, (source, source_id), v.status, v.reason, quality, embedding, sc, scorer.genres)
            if v.status != old_status:
                changed += 1
                log.info("%s/%s %s -> %s", source, source_id, old_status, v.describe(quality))
    return changed


def as_array(v) -> np.ndarray:
    """pgvector returns numpy arrays in older versions and Vector objects in newer ones."""
    return np.asarray(v.to_numpy() if hasattr(v, "to_numpy") else v, dtype=np.float32)
