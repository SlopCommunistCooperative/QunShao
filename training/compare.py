"""Compare exported models through the same offline Go policy, one chat per row."""

import argparse
import hashlib
import json
import subprocess
from collections import Counter
from pathlib import Path

from build import DATA, ROOT, key

ORIGINAL = {"synthetic", "challenge", "tatoeba", "uci"}


def load_cases(dataset: Path, holdout: Path) -> list[dict]:
    cases = []
    seen: set[str] = set()
    with dataset.open(encoding="utf-8") as stream:
        for line in stream:
            row = json.loads(line)
            signature = key(row["text"])
            if signature in seen:
                raise ValueError("duplicate in corpus")
            seen.add(signature)
            if row["split"] == "test":
                cases.append(row)
    if not cases:
        raise ValueError("no evaluation rows")
    for line in holdout.read_text(encoding="utf-8").splitlines():
        label, text = line.split("\t", 1)
        signature = key(text)
        if signature in seen:
            raise ValueError("overlapping holdout")
        seen.add(signature)
        cases.append({"source": "holdout", "label": int(label), "text": text})
    return cases


def judge(inputs: list[dict], bot: Path, model: Path) -> list[dict]:
    """Assign a fresh chat to every event so no behavioral state is shared."""
    events = [
        {**event, "chat_id": -i, "actor_id": 42, "message_id": i, "time": i}
        for i, event in enumerate(inputs, 1)
    ]
    output = subprocess.run(
        [bot, "-replay", "-", "-model", model],
        input=b"".join(json.dumps(e).encode() + b"\n" for e in events),
        stdout=subprocess.PIPE,
        check=True,
    ).stdout
    decisions = []
    for event, line in zip(events, output.splitlines(), strict=True):
        result = json.loads(line)
        if any(result[k] != event[k] for k in ("chat_id", "message_id")):
            raise ValueError("misaligned replay output")
        decisions.append(result)
    return decisions


def replay(cases: list[dict], bot: Path, model: Path) -> dict[str, Counter[str]]:
    decisions = judge([{"text": row["text"]} for row in cases], bot, model)
    counts: dict[str, Counter[str]] = {}
    for row, result in zip(cases, decisions, strict=True):
        source = row["source"]
        groups = [source]
        if source in ORIGINAL:
            groups.append("original")
        if source != "holdout":
            groups.append("total")
        for group in groups:
            tally = counts.setdefault(group, Counter())
            label = "spam" if row["label"] else "normal"
            tally[label] += 1
            if result["score"] >= 0.9:
                tally[label + "_model"] += 1
            if result["action"] != "allow":
                tally[label + "_flag"] += 1
            if result["action"] == "delete":
                tally[label + "_delete"] += 1
            if result.get("review_confidence") in {"medium", "high"}:
                tally[label + "_hold"] += 1
    return counts


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("models", nargs="+", type=Path)
    parser.add_argument("--bot", type=Path, default=ROOT / "bin/adbot")
    args = parser.parse_args()
    cases = load_cases(
        DATA / "dataset.jsonl", ROOT / "internal/guard/testdata/holdout.tsv"
    )
    for model in args.models:
        print(model, hashlib.sha256(model.read_bytes()).hexdigest())
        print(
            "source spam normal model_tp model_fp flag_tp flag_fp delete_tp delete_fp hold_tp hold_fp"
        )
        for source, count in sorted(replay(cases, args.bot, model).items()):
            values = [
                count[label + suffix]
                for suffix in ("", "_model", "_flag", "_delete", "_hold")
                for label in ("spam", "normal")
            ]
            print(source, *values)


if __name__ == "__main__":
    main()
