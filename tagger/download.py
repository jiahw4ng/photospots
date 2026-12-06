"""Polite thumbnail downloads."""

import io
import logging
import time

import requests
from PIL import Image, UnidentifiedImageError

log = logging.getLogger("tagger")

USER_AGENT = "photospots/0.1 (hobby photo-spot finder; thumbnail tagger)"


class NoImage(Exception):
    """There is no image to tag: the photo should be rejected, not retried."""


class Downloader:
    def __init__(self, delay: float):
        self.delay = delay
        self.session = requests.Session()
        self.session.headers["User-Agent"] = USER_AGENT

    def image(self, url: str) -> tuple[Image.Image, int]:
        """Downloads and decodes an image; returns it and its size in bytes.

        Raises NoImage when there is nothing to download; other errors
        (network, server) are worth retrying in a later run."""
        if not url:
            raise NoImage("no thumbnail URL")
        r = self.get(url)
        if r.status_code in (404, 410):
            raise NoImage(f"image gone (HTTP {r.status_code})")
        r.raise_for_status()
        try:
            return Image.open(io.BytesIO(r.content)).convert("RGB"), len(r.content)
        except UnidentifiedImageError:
            raise NoImage("unreadable image") from None

    def get(self, url: str) -> requests.Response:
        """GET politely; waits out 429/503 using Retry-After, up to 5 tries."""
        for attempt in range(5):
            time.sleep(self.delay)
            r = self.session.get(url, timeout=30)
            if r.status_code not in (429, 503):
                return r
            self._back_off(r, url, attempt)
        return r

    def _back_off(self, r: requests.Response, url: str, attempt: int) -> None:
        wait = int(r.headers.get("Retry-After", "0") or 0) or 5 * (attempt + 1)
        log.warning("rate limited by %s (HTTP %d), waiting %ds", url.split("/")[2], r.status_code, wait)
        self.delay = min(self.delay * 2, 5.0)  # stay slower for the rest of the run
        time.sleep(wait)
