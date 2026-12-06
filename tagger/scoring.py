"""Genre scores and the ok/rejected verdict.

Genres are scored independently (not against each other): for each genre we
compare the photo to that genre's prompts and to a neutral "a photo"
baseline, and squash the difference to 0-1. A photo can therefore have
several genres or none. Thresholds and prompts live in the `genres` table.
"""

import logging
import sys
from dataclasses import dataclass

import torch

from models import Models

log = logging.getLogger("tagger")

NEUTRAL_PROMPTS = ["a photo", "a photo of something", "a picture"]
LOGIT_SCALE = 100.0  # CLIP's own temperature


@dataclass
class Genre:
    id: int
    slug: str
    name: str
    kind: str  # 'genre', or 'reject' for things that aren't photos of a place
    threshold: float


# A genre that passed its threshold, with its score.
Passed = list[tuple[Genre, float]]


@dataclass
class Verdict:
    status: str  # 'ok' or 'rejected'
    reason: str | None  # the reject genre and score, when rejected
    passed: Passed  # genres passing their threshold, best first

    def describe(self, quality: float) -> str:
        if self.status == "rejected":
            return f"REJECTED ({self.reason}) quality {quality:.1f}"
        genres = ", ".join(f"{g.slug} {s:.2f}" for g, s in self.passed) or "none"
        return f"OK quality {quality:.1f}/10 genres: {genres}"


class Scorer:
    """Independent 0-1 score per genre: genre prompts vs a neutral baseline."""

    def __init__(self, models: Models, conn):
        rows = conn.execute("SELECT id, slug, name, kind, prompts, threshold FROM genres ORDER BY sort, id").fetchall()
        if not rows:
            sys.exit("genres table is empty: run `photospots migrate` first")
        self.genres = [Genre(r[0], r[1], r[2], r[3], r[5]) for r in rows]
        self.text = torch.stack([models.text_vector(r[4]) for r in rows])
        self.neutral = models.text_vector(NEUTRAL_PROMPTS)
        log.info(
            "scoring %d genres: %s",
            len(self.genres),
            ", ".join(f"{g.slug}{' (reject)' if g.kind == 'reject' else ''}" for g in self.genres),
        )

    def scores(self, emb: torch.Tensor) -> torch.Tensor:
        diff = emb @ self.text.T - (emb @ self.neutral).unsqueeze(-1)
        return torch.sigmoid(LOGIT_SCALE * diff)

    def verdict(self, scores: list[float]) -> Verdict:
        """Rejected if any reject genre passes its threshold, else ok with the genres that pass."""
        rejects = self._passing(scores, "reject")
        if rejects:
            g, s = max(rejects, key=lambda x: x[1])
            return Verdict("rejected", f"{g.slug} {s:.2f}", [])
        return Verdict("ok", None, sorted(self._passing(scores, "genre"), key=lambda x: -x[1]))

    def _passing(self, scores: list[float], kind: str) -> Passed:
        return [(g, s) for g, s in zip(self.genres, scores) if g.kind == kind and s >= g.threshold]
