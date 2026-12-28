import argparse
import bz2
import hashlib
import json
import re
from collections import Counter
from pathlib import Path
from zipfile import ZipFile

from community import public_rows
from community_synthetic import generate as group_examples
from context_samples import generate as context_examples
from features import ROOT, features, message_features, normalize
from sources import fetch
from synthetic import fragments, generate

SOURCES = Path(__file__).resolve().parent
DATA = ROOT / "data"
SMS_URL = "https://archive.ics.uci.edu/static/public/228/sms+spam+collection.zip"
SMS_HASH = "1587ea43e58e82b14ff1f5425c88e17f8496bfcdb67a583dbff9eefaf9963ce3"


def digest(text: str) -> str:
    return hashlib.sha256(text.encode()).hexdigest()


def snapshot(archive: Path) -> None:
    lines = []
    with bz2.open(archive, "rt", encoding="utf-8") as source:
        for line in source:
            number, lang, text, author, _, _ = line.rstrip("\n").split("\t")
            if (
                lang == "cmn"
                and author not in {"", r"\N"}
                and re.fullmatch(r"[一-鿿，。！？、]{6,35}", text)
            ):
                lines.append(f"{number}\t{author}\t{text}\n")
    selected = sorted(lines, key=digest)[:3000]
    if len(selected) != 3000:
        raise ValueError("incomplete Tatoeba export")
    (SOURCES / "tatoeba.tsv").write_text("".join(selected), encoding="utf-8")


def sms_rows():
    path = fetch(DATA / "sms.zip", SMS_URL, SMS_HASH, 1_000_000)
    with ZipFile(path) as archive:
        for row in archive.read("SMSSpamCollection").decode().splitlines():
            label, text = row.split("\t", 1)
            yield {"spam": 1, "ham": 0}[label], re.sub(r"\d", "0", text)


def corpus():
    yield from (("synthetic", *row) for row in generate())
    yield from (("synthetic", *row) for row in fragments())
    for line in (SOURCES / "challenge.tsv").read_text(encoding="utf-8").splitlines():
        label, text = line.split("\t", 1)
        yield "challenge", "test", "manual", int(label), text
    for label, text in sms_rows():
        yield "uci", "", "", label, text
    for line in (SOURCES / "tatoeba.tsv").read_text(encoding="utf-8").splitlines():
        _, _, text = line.split("\t")
        yield "tatoeba", "", "", 0, text
    yield from public_rows(DATA / "community")
    yield from (("group", *row) for row in group_examples())
    yield from (("context", *row) for row in context_examples())


def key(text: str) -> str:
    return digest("\0".join(sorted(features(normalize(text)))))


def input_key(text: str) -> str:
    return digest("\0".join(sorted(message_features(text))))


def distinct_inputs(records: list[dict], stats: Counter) -> list[dict]:
    # Retain the historical test panel, removing matching training inputs.
    evaluation = {input_key(r["text"]) for r in records if r["split"] == "test"}
    result = []
    assigned: dict[str, dict] = {}
    conflicts: set[str] = set()
    empty = key("")
    for row in records:
        if row["split"] == "test":
            result.append(row)
            continue
        signature = input_key(row["text"])
        if signature == empty or signature in evaluation or signature in assigned:
            if row["source"] == "extra":
                raise ValueError("extra sample has empty or overlapping model input")
            stats["excluded_inputs"] += 1
            other = assigned.get(signature)
            if other and other["label"] != row["label"]:
                conflicts.add(signature)
            continue
        assigned[signature] = row
        result.append(row)
    if conflicts:
        stats["excluded_inputs"] += len(conflicts)
        stats["input_conflicts"] += len(conflicts)
        result = [r for r in result if input_key(r["text"]) not in conflicts]
    return result


def prepare(extra: Path | None = None) -> tuple[list[dict], Counter]:
    rows: dict[str, dict | None] = {}
    stats: Counter[str] = Counter()
    for source, split, family, label, text in corpus():
        stats["input"] += 1
        signature = key(text)
        if not normalize(text):
            stats["empty"] += 1
            continue
        if signature in rows:
            stats["duplicates"] += 1
            if (previous := rows[signature]) and previous["label"] != label:
                rows[signature] = None
                stats["conflicts"] += 1
            continue
        if not split:
            split = "test" if int(signature, 16) % 5 == 0 else "train"
        rows[signature] = {
            "source": source,
            "split": split,
            "family": family,
            "label": label,
            "text": text,
        }
    if extra:
        for number, line in enumerate(
            extra.read_text(encoding="utf-8").splitlines(), 1
        ):
            record = json.loads(line)
            text, label = record["text"], record["label"]
            if (
                type(label) is not int
                or label not in (0, 1)
                or not isinstance(text, str)
                or len(text) > 4096
                or not normalize(text)
            ):
                raise ValueError(f"invalid sample on line {number}")
            signature = key(text)
            if signature in rows:
                raise ValueError(
                    f"extra sample overlaps existing data on line {number}"
                )
            rows[signature] = {
                "source": "extra",
                "split": "train",
                "family": "",
                "label": label,
                "text": text,
            }
    return distinct_inputs([row for row in rows.values() if row], stats), stats


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--extra", type=Path)
    parser.add_argument(
        "--snapshot", type=Path, help="replace the pinned Tatoeba subset"
    )
    args = parser.parse_args()
    if args.snapshot:
        snapshot(args.snapshot)
    DATA.mkdir(exist_ok=True)
    rows, stats = prepare(args.extra)
    with (DATA / "dataset.jsonl").open("w", encoding="utf-8") as output:
        for row in rows:
            print(json.dumps(row, ensure_ascii=False), file=output)
    print(dict(stats), len(rows), Counter(row["split"] for row in rows))


if __name__ == "__main__":
    main()
