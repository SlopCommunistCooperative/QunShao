"""Evaluate whole articles from Matters Spam Research Subset, Matters Lab, CC BY 4.0."""

import argparse
import hashlib
import importlib
import json
from collections import Counter
from collections.abc import Iterable, Iterator
from pathlib import Path

from build import DATA, key
from features import MODEL_DIR
from sources import fetch
from train import measure, score

SOURCE = "https://huggingface.co/datasets/thematters/matters-spam-research"
REVISION = "422ce11485dbd0f8f8512dd3392bcfbc4f44848b"
HASHES = {
    "train": "d2a92c517a0666bb9229574797ce372ff455ac0df0af5ba4b16ff792f8a992c4",
    "validation": "38893c43eb2bac2ba88c1d882db276acc060c8875f621ac5580365634fd93046",
    "test": "0f3b5a465e1530552119f236fe5bf1f1da9807f54387f17e12489a85a45ebe61",
}
THRESHOLD = 0.90
Article = tuple[str, str, list[str], float]


def verified_file(cache: Path, split: str) -> Path:
    name = f"{split}-00000-of-00001.parquet"
    url = f"{SOURCE}/resolve/{REVISION}/data/{name}"
    return fetch(cache / name, url, HASHES[split], 2_000_000)


def articles(cache: Path) -> Iterator[Article]:
    duckdb = importlib.import_module("duckdb")
    for split in HASHES:
        table = duckdb.read_parquet(str(verified_file(cache, split)))
        yield from table.project("text, label, label_source, label_weight").fetchall()


def evaluate(model: dict, rows: Iterable[Article], dataset: Path | None) -> dict:
    excluded = set()
    if dataset is not None:
        with dataset.open(encoding="utf-8") as data:
            excluded = {key(json.loads(line)["text"]) for line in data}
    skipped = 0
    labels: Counter[tuple[tuple[str, ...], float]] = Counter()
    results = []
    for text, label, sources, weight in rows:
        if excluded and key(text) in excluded:
            skipped += 1
            continue
        labels[tuple(sources), weight] += 1
        results.append(({"spam": 1, "ham": 0}[label], score(model, text)))
    names = ["count", "tp", "fp", "tn", "fn", "precision", "recall", "fpr", "f1"]
    metrics = dict(zip(names, measure(results, THRESHOLD), strict=True))
    return {
        "scope": "Matters Spam Research Subset, Matters Lab · CC BY 4.0 · 整篇文章外域评估，非群聊",
        "revision": REVISION,
        "overlap_excluded": skipped if dataset is not None else None,
        "annotations": [
            {"label_source": list(sources), "label_weight": weight, "count": count}
            for (sources, weight), count in sorted(labels.items())
        ],
        "threshold": THRESHOLD,
        "metrics": {k: int(v) if v.isdigit() else v for k, v in metrics.items()},
    }


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__, epilog=SOURCE)
    parser.add_argument("--model", type=Path, default=MODEL_DIR / "model.json")
    parser.add_argument("--dataset", type=Path, help="排除本地语料中已出现的特征集合")
    parser.add_argument("--cache", type=Path, default=DATA / "matters-research")
    args = parser.parse_args()
    raw = args.model.read_bytes()
    report = evaluate(json.loads(raw), articles(args.cache), args.dataset)
    report["model_sha256"] = hashlib.sha256(raw).hexdigest()
    print(json.dumps(report, indent=2, ensure_ascii=False))


if __name__ == "__main__":
    main()
