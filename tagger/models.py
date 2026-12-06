"""CLIP and the LAION aesthetic head.

Quality is the LAION aesthetic predictor (roughly 1-10), a small linear model
trained on OpenAI CLIP ViT-B/32 embeddings, which is why we use the OpenAI
weights rather than LAION's.
"""

import logging
import os
import time

import open_clip
import requests
import torch
from PIL import Image

from download import USER_AGENT

log = logging.getLogger("tagger")

MODEL, PRETRAINED = "ViT-B-32", "openai"
AESTHETIC_URL = "https://github.com/LAION-AI/aesthetic-predictor/raw/main/sa_0_4_vit_b_32_linear.pth"
MODEL_DIR = os.environ.get("MODEL_DIR", os.path.expanduser("~/.cache/photospots"))
# Test-only: random weights so the pipeline can run without downloading models.
FAKE_WEIGHTS = os.environ.get("TAGGER_FAKE_WEIGHTS") == "1"


class Models:
    def __init__(self):
        t0 = time.time()
        if FAKE_WEIGHTS:
            log.warning("TAGGER_FAKE_WEIGHTS=1: using RANDOM weights, results are meaningless")
            torch.manual_seed(0)
        self.clip, _, self.preprocess = open_clip.create_model_and_transforms(
            MODEL, pretrained=None if FAKE_WEIGHTS else PRETRAINED
        )
        self.clip.eval()
        self.tokenizer = open_clip.get_tokenizer(MODEL)
        self.aesthetic = torch.nn.Linear(512, 1)
        if not FAKE_WEIGHTS:
            self.aesthetic.load_state_dict(torch.load(aesthetic_weights(), map_location="cpu"))
        self.aesthetic.eval()
        log.info(
            "models loaded in %.1fs (CLIP %s/%s + LAION aesthetic head)",
            time.time() - t0,
            MODEL,
            "random" if FAKE_WEIGHTS else PRETRAINED,
        )

    @torch.no_grad()
    def text_vector(self, prompts: list[str]) -> torch.Tensor:
        """The normalised mean of the prompts' embeddings."""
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


def aesthetic_weights() -> str:
    """Path to the aesthetic head's weights, downloaded on first use."""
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
