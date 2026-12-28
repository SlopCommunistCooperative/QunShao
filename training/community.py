"""Short-text corpora with published licenses and fixed source partitions."""

import csv
import hashlib
import html
import json
import re
import tarfile
from collections.abc import Iterator
from io import TextIOWrapper
from pathlib import Path
from zipfile import ZipFile

from sources import fetch

Row = tuple[str, str, str, int, str]
MASSIVE = (
    "https://amazon-massive-nlu-dataset.s3.amazonaws.com/amazon-massive-dataset-1.1.tar.gz",
    "4cba5faa11c71437928e17cb1b9b3d8b8e727e7ea363a3a9a8045e19c0491577",
)
YOUTUBE = (
    "https://archive.ics.uci.edu/static/public/380/youtube+spam+collection.zip",
    "bd6182891adb3cfc8334b82c062176dfbebc563bf0ba07e31c2645f916865a0a",
)
ELDER_BASE = (
    "https://huggingface.co/datasets/vanila434/multilingual-elder-safety-msgs/"
    "resolve/b800377502098c8aa851e5c91eb8ff85848b4d21/"
)
ELDER_FILES = {
    "training_rows.csv": "5c7914d45d63d8a6a948fffa61f6a8b311b1ae2ef06229c8c470a39ab4dafd55",
    "holdout_rows.csv": "7f83d2555c9638b67875e9336e4eaefcb4cd7f0931e27ce87fb0783c7e2fabe9",
}
SCENARIOS = {"social", "email", "recommendation", "transport", "news", "qa", "takeaway"}
HAN = re.compile("[一-鿿]")


def scrub(text: str) -> str:
    # Do not teach the classifier a correlation with a synthetic replacement URL.
    text = re.sub(r"<[^<>\n]{1,120}>", " ", html.unescape(text))
    text = re.sub(r"(?i)(?:https?://|www\.)[^\s，。！？]+", " ", text)
    text = re.sub(r"[a-zA-Z0-9_.+-]*@[a-zA-Z0-9_.-]+", " ", text)
    return " ".join(re.sub(r"\d", "0", text).split())


def select_locale(identifier: str) -> str:
    # Translations of an utterance share its ID. Keep exactly one script.
    return ("zh-CN", "zh-TW")[hashlib.sha256(identifier.encode()).digest()[0] % 2]


def massive_rows(path: Path) -> Iterator[Row]:
    with tarfile.open(path, "r|gz") as archive:
        for member in archive:
            if member.name not in {"1.1/data/zh-CN.jsonl", "1.1/data/zh-TW.jsonl"}:
                continue
            data = archive.extractfile(member)
            if data is None:
                raise ValueError("missing MASSIVE data")
            for line in data:
                record = json.loads(line)
                locale, split = record["locale"], record["partition"]
                if (
                    split not in {"train", "test"}
                    or record["scenario"] not in SCENARIOS
                ):
                    continue
                if locale != select_locale(record["id"]):
                    continue
                text = scrub(record["utt"])
                if not HAN.search(text) or not 5 <= len(text) <= 160:
                    continue
                yield "massive", split, locale + "/" + record["intent"], 0, text


def elder_rows(path: Path, split: str) -> Iterator[Row]:
    with path.open(encoding="utf-8-sig", newline="") as data:
        for row in csv.DictReader(data):
            if row["label"] == "ambiguous" or not HAN.search(row["text"]):
                continue
            label = {"safe": 0, "scam": 1}[row["label"]]
            yield "elder", split, row["sub_type"], label, scrub(row["text"])


def youtube_rows(path: Path) -> Iterator[Row]:
    with ZipFile(path) as archive:
        videos = sorted(
            name for name in archive.namelist() if name.startswith("Youtube")
        )
        # Reserve the last video, excluding its authors from the other videos.
        held_out: set[str] = set()
        for video in reversed(videos):
            split = "test" if video == videos[-1] else "train"
            with TextIOWrapper(
                archive.open(video), encoding="utf-8-sig", newline=""
            ) as stream:
                for row in csv.DictReader(stream):
                    author = row["AUTHOR"].strip().casefold()
                    if split == "test":
                        held_out.add(author)
                    elif author in held_out:
                        continue
                    text = scrub(row["CONTENT"])
                    # A removed link can leave a greeting or a single name.
                    if (
                        re.search(r"(?i)https?://|www\.|@", row["CONTENT"])
                        and len(text.split()) < 3
                    ):
                        continue
                    if len(text) <= 512:
                        yield "youtube", split, video[:9], int(row["CLASS"]), text


def public_rows(cache: Path) -> Iterator[Row]:
    for name, sha in ELDER_FILES.items():
        path = fetch(cache / name, ELDER_BASE + name, sha, 500_000)
        yield from elder_rows(path, "train" if name.startswith("training") else "test")
    yield from youtube_rows(fetch(cache / "youtube.zip", *YOUTUBE, 500_000))
    yield from massive_rows(fetch(cache / "massive.tar.gz", *MASSIVE, 45_000_000))
