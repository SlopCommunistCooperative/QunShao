"""Replay frozen event panels with a fresh chat per message."""

import argparse
import json
from collections import Counter
from pathlib import Path

from build import DATA, ROOT, input_key
from compare import judge
from stress_cases import pairs, release_checks


def panels() -> dict[str, list[dict]]:
    path = ROOT / "training/context_holdout.jsonl"
    independent = [
        json.loads(line) for line in path.read_text(encoding="utf-8").splitlines()
    ]
    balance = Counter((r["scene"], r["label"]) for r in independent)
    scenes = {r["scene"] for r in independent}
    if len(scenes) != 11 or balance != Counter(
        {(s, i): 5 for s in scenes for i in (0, 1)}
    ):
        raise ValueError("unexpected acceptance panel")
    return {
        "回归": [
            {"scene": pair.scene, "label": i, "event": event}
            for pair in [*pairs(), *release_checks()]
            for i, event in enumerate(pair[1:])
        ],
        "另写": independent,
    }


def overlaps(rows: list[dict], signatures: set[str]) -> int:
    count = 0
    for row in rows:
        event = row["event"]
        text = event.get("text", "")
        combined = "\n".join([text, *event.get("links", [])])
        if {input_key(text), input_key(combined)} & signatures:
            count += 1
    return count


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--bot", type=Path, default=ROOT / "bin/adbot")
    parser.add_argument(
        "--model", type=Path, default=ROOT / "internal/model/model.json"
    )
    parser.add_argument("--dataset", type=Path, default=DATA / "dataset.jsonl")
    args = parser.parse_args()
    with args.dataset.open(encoding="utf-8") as f:
        training = {
            input_key(r["text"]) for r in map(json.loads, f) if r["split"] == "train"
        }
    training.discard(input_key(""))
    print("# 合成事件逐场景回放")
    print(
        "\n命中包含复核和删除建议。另写的 110 条事件在首次评估后用于修正规则，两组都未参与模型训练。见[版本对比与限制](validation.md)。"
    )
    for name, rows in panels().items():
        print(f"\n## {name}样本\n")
        print("|事件|广告|命中|建议删除广告|正常|误报|其中中高复核|建议误删|")
        print("|---|---:|---:|---:|---:|---:|---:|---:|")
        counts: dict[str, Counter[str]] = {}
        results = judge([r["event"] for r in rows], args.bot, args.model)
        for row, result in zip(rows, results, strict=True):
            label = "ad" if row["label"] else "normal"
            for scene in (row["scene"], name + "合计"):
                c = counts.setdefault(scene, Counter())
                c[label] += 1
                if result["action"] != "allow":
                    c[label + "_flag"] += 1
                if result["action"] == "delete":
                    c[label + "_delete"] += 1
                if result.get("review_confidence") in {"medium", "high"}:
                    c[label + "_hold"] += 1
        for scene in sorted(counts, key=lambda s: s == name + "合计"):
            c = counts[scene]
            print(
                f"|{scene}|{c['ad']}|{c['ad_flag']}|{c['ad_delete']}|{c['normal']}|"
                f"{c['normal_flag']}|{c['normal_hold']}|{c['normal_delete']}|"
            )
        print(
            f"\n正文或正文加链接与训练集非空特征集合重合 {overlaps(rows, training)} 条。"
        )


if __name__ == "__main__":
    main()
