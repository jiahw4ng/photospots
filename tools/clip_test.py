#!/usr/bin/env python3
"""Try CLIP genre tagging on a few photos before wiring it into the app.

Usage:
    python tools/clip_test.py photo1.jpg https://example.org/photo2.jpg ...
    some-command-that-prints-urls | python tools/clip_test.py -

For each image it prints the three most likely genres with a confidence.
The first run downloads the model (~600 MB) into ~/.cache/huggingface.
"""

import io
import sys
import time
import urllib.request

import open_clip
import torch
from PIL import Image

MODEL, PRETRAINED = "ViT-B-32", "laion2b_s34b_b79k"
USER_AGENT = "photospots/0.1 (hobby photo-spot finder; CLIP test)"

# Below these, the top genre is reported as uncertain rather than trusted.
MIN_TOP = 0.40  # top genre's share
MIN_MARGIN = 0.15  # lead over the runner-up

# Each genre gets a few phrasings; CLIP is more reliable when we average them.
GENRES = {
    "landscape": ["a landscape photo", "a scenic view of nature"],
    "cityscape / skyline": ["a city skyline", "a cityscape photo", "an aerial view of a city"],
    "architecture": ["a photo of a building", "architecture photography", "a historic building"],
    "street": ["street photography", "people walking on a city street"],
    "night": ["a photo taken at night", "city lights at night"],
    "sunset / sunrise": ["a sunset", "a sunrise over the horizon", "golden hour light"],
    "nature / park": ["a forest", "a park with trees", "a nature trail"],
    "water / beach": ["a beach", "a river", "a lake or reservoir", "the sea"],
    "wildlife / birds": ["a photo of a bird", "a wild animal", "wildlife photography"],
    "flowers / macro": ["a close-up of a flower", "macro photography of an insect"],
    "food": ["a photo of food", "a dish on a plate"],
    "people / portrait": ["a portrait of a person", "a group of people posing"],
    "interior": ["the inside of a building", "an indoor room", "a shopping mall interior"],
    "public art / sculpture": [
        "a large outdoor sculpture",
        "a public art installation",
        "a street mural",
        "graffiti art on a wall",
    ],
    # Narrow on purpose: cars appear in most street photos, so "a car" is not here.
    "transport": [
        "a photo of a public bus",
        "a train at a railway station",
        "a metro train at a platform",
        "an airplane",
    ],
    "not a photo": ["a screenshot", "a map", "a scanned document", "a diagram", "a logo"],
}


def load_image(src: str) -> Image.Image:
    if src.startswith(("http://", "https://")):
        req = urllib.request.Request(src, headers={"User-Agent": USER_AGENT})
        with urllib.request.urlopen(req, timeout=30) as r:
            return Image.open(io.BytesIO(r.read())).convert("RGB")
    return Image.open(src).convert("RGB")


def genre_vectors(model, tokenizer) -> torch.Tensor:
    """One averaged, normalised text vector per genre, in GENRES order."""
    vecs = []
    for prompts in GENRES.values():
        v = model.encode_text(tokenizer(prompts))
        v = v / v.norm(dim=-1, keepdim=True)
        v = v.mean(dim=0)
        vecs.append(v / v.norm())
    return torch.stack(vecs)


def classify(model, preprocess, text: torch.Tensor, src: str) -> str:
    """The report for one image: its verdict and top three genres."""
    names = list(GENRES)
    v = model.encode_image(preprocess(load_image(src)).unsqueeze(0))
    v = v / v.norm(dim=-1, keepdim=True)
    probs = (100.0 * v @ text.T).softmax(dim=-1)[0]
    top = probs.topk(3)
    ps, idx = top.values.tolist(), top.indices.tolist()
    tags = ", ".join(f"{names[i]} {p:.0%}" for p, i in zip(ps, idx))
    sure = ps[0] >= MIN_TOP and ps[0] - ps[1] >= MIN_MARGIN
    verdict = names[idx[0]] if sure else "uncertain"
    return f"   {verdict:<22} ({tags})"


def read_sources() -> list[str]:
    sources = sys.argv[1:]
    if sources == ["-"]:
        sources = [line.strip() for line in sys.stdin if line.strip()]
    if not sources:
        sys.exit(__doc__)
    return sources


def main() -> None:
    sources = read_sources()
    t0 = time.time()
    model, _, preprocess = open_clip.create_model_and_transforms(MODEL, pretrained=PRETRAINED)
    tokenizer = open_clip.get_tokenizer(MODEL)
    model.eval()
    print(f"model loaded in {time.time() - t0:.1f}s\n")

    with torch.no_grad():
        text = genre_vectors(model, tokenizer)
        t0, done = time.time(), 0
        for src in sources:
            try:
                report = classify(model, preprocess, text, src)
            except Exception as e:  # bad URL, rate limit, not an image...
                print(f"{src}\n   could not load: {e}\n")
                continue
            print(f"{src}\n{report}\n")
            done += 1
    if done:
        print(f"{done} images in {time.time() - t0:.1f}s (includes download time)")


if __name__ == "__main__":
    main()
