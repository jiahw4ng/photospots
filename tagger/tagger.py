#!/usr/bin/env python3
"""Tag pending photos with CLIP: reject non-photos, score quality, assign genres.

    python tagger.py                 # tag every pending photo, then exit
    python tagger.py --limit 50      # stop after 50 photos (for trying it out)
    python tagger.py --rescore       # re-apply genres/thresholds from the database
                                     # to already-tagged photos (no downloads)
    python tagger.py --retry-errors  # give photos that failed to download another go

Every photo gets three log lines: downloaded, processed, and its final status
with quality and genres. Progress and an ETA are logged after each batch.

Scoring (see scoring.py and models.py)
  Each genre gets an independent 0-1 score against a neutral baseline, so a
  photo can have several genres or none. Quality is the LAION aesthetic
  predictor (roughly 1-10).
"""
import argparse
import logging
import os
import sys

import torch

import db
from models import Models
from rescore import rescore
from scoring import Scorer
from tag import Tagger

log = logging.getLogger("tagger")


def parse_args() -> argparse.Namespace:
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("--limit", type=int, help="stop after this many photos")
    p.add_argument("--batch-size", type=int, default=32)
    p.add_argument("--delay", type=float, default=0.25, help="seconds between thumbnail downloads")
    p.add_argument("--rescore", action="store_true", help="re-apply genre prompts/thresholds, no downloads")
    p.add_argument("--retry-errors", action="store_true", help="move photos with status 'error' back to pending")
    p.add_argument("--log-file", help="also write the log to this file")
    return p.parse_args()


def setup_logging(log_file: str | None) -> None:
    handlers = [logging.StreamHandler(sys.stdout)]
    if log_file:
        handlers.append(logging.FileHandler(log_file))
    # Root at WARNING hides libraries' chatter (open_clip logs a lot at INFO);
    # our own logger stays at INFO.
    logging.basicConfig(level=logging.WARNING, format="%(asctime)s %(levelname)-5s %(message)s",
                        datefmt="%H:%M:%S", handlers=handlers)
    log.setLevel(logging.INFO)


def main() -> None:
    args = parse_args()
    setup_logging(args.log_file)
    torch.set_num_threads(os.cpu_count() or 1)

    conn = db.connect(os.environ.get("DATABASE_URL", "postgres://spots:spots@localhost:5432/photospots"))
    if args.retry_errors:
        log.info("moved %d photos from error back to pending", db.retry_errors(conn))

    models = Models()
    scorer = Scorer(models, conn)
    if args.rescore:
        rescore(conn, scorer)
    else:
        Tagger(conn, models, scorer, args).run()


if __name__ == "__main__":
    try:
        main()
    except KeyboardInterrupt:
        log.info("interrupted; finished batches are saved, run again to continue")
