import argparse
import hashlib
import json
import math
import random
from collections import Counter
from pathlib import Path

from build import DATA, key
from community_synthetic import FAMILIES
from features import features, message_features, message_text, normalize

SCALES = {"uci": 0.5, "youtube": 0.5, "massive": 0.25, "extra": 2.0, "context": 0.4}
GROUP_SCALES = {family.name: 1 / len(family.contexts) for family in FAMILIES}
MIN_SUPPORT = 6
CHAR_PENALTY = 0.04

PROBES = [
    "大家早上好呀！",
    "加我微信，日赚八百，兼职刷单返现！",
    "刷\u200b單·兼職／聯繫 微亻言 ＡＢ１２００",
    "请勿私聊所谓的担保客服",
    "领奖啦 领奖啦 🎁 点我主页",
    "URGENT! call ０８７０ now",
    "😊🎇",
    "𝖳.𝖬𝖤/example?start=12",
    "123 123 123",
    "一去二三里",
    "公开发布 https://example.test/release/468?key=abc&v=12 下载说明",
    "运行状态\nBUILD 1290347212345 done\n9AF76DAB0987123CD45F",
    "本周例会整理的更新内容，欢迎大家提出问题。" * 12,
    "https://example.test/abc?tag=work刷单返现，马上加我！",
]


def probability(bias: float, weights: dict, grams: list[str]) -> float:
    logit = bias + sum(weights.get(gram, 0.0) for gram in grams)
    return 1.0 / (1.0 + math.exp(-max(-100.0, logit)))


def train(rows: list[dict]) -> dict:
    samples = []
    support: dict[str, float] = {}
    for row in rows:
        grams = message_features(row["text"])
        scale = SCALES.get(row["source"], 1.0)
        # Each paired ending occurs once for every introduction in its family.
        repeated = row["source"] == "group"
        if repeated:
            scale = GROUP_SCALES[row["family"]]
        for gram in grams:
            support[gram] = support.get(gram, 0.0) + (scale if repeated else 1.0)
        samples.append((grams, row["label"], scale))
    weights = {g: 0.0 for g, count in support.items() if count >= MIN_SUPPORT}
    samples = [
        ([g for g in grams if g in weights], label, scale)
        for grams, label, scale in samples
    ]
    bias = -1.0
    rng = random.Random(803)
    for epoch in range(16):
        rng.shuffle(samples)
        rate = 0.095 / math.sqrt(1 + epoch)
        for grams, label, scale in samples:
            residual = label - probability(bias, weights, grams)
            step = rate * scale * residual
            bias += step
            for gram in grams:
                weights[gram] += step
    # Discount incidental single-character matches once per distinct character.
    for gram in weights:
        if len(gram) == 1:
            weights[gram] -= CHAR_PENALTY
    return {
        "version": 2,
        "features": "message",
        "bias": round(bias, 8),
        "weights": {g: round(w, 7) for g, w in weights.items() if abs(w) >= 0.003},
    }


def score(model: dict, text: str) -> float:
    current = model.get("version") == 2
    clean = normalize(message_text(text) if current else text)
    grams = features(clean)
    if not grams:
        return 0.0
    if current and len(clean) > 128:
        total = sum(model["weights"].get(g, 0.0) for g in grams)
        logit = model["bias"] + total * math.sqrt(128 / min(len(clean), 256))
        return 1.0 / (1.0 + math.exp(-max(-100.0, logit)))
    return probability(model["bias"], model["weights"], grams)


def measure(results: list[tuple[int, float]], threshold: float) -> list[str]:
    tp = sum(y == 1 and p >= threshold for y, p in results)
    fp = sum(y == 0 and p >= threshold for y, p in results)
    tn = sum(y == 0 and p < threshold for y, p in results)
    fn = sum(y == 1 and p < threshold for y, p in results)

    def ratio(a, b):
        return f"{a / b:.2%}" if b else "—"

    return [str(x) for x in (len(results), tp, fp, tn, fn)] + [
        ratio(tp, tp + fp),
        ratio(tp, tp + fn),
        ratio(fp, fp + tn),
        ratio(2 * tp, 2 * tp + fp + fn),
    ]


def evaluate(model: dict, rows: list[dict], digest: str) -> str:
    groups: dict[str, list[tuple[int, float]]] = {}
    counts: Counter[tuple[str, str, int]] = Counter()
    for row in rows:
        source = row["source"]
        counts[(source, row["split"], row["label"])] += 1
        if row["split"] == "test":
            groups.setdefault(source, []).append(
                (row["label"], score(model, row["text"]))
            )
    groups["合计"] = [entry for group in groups.values() for entry in group]
    lines = [
        "# 离线文本模型开发评估",
        "",
        f"模型 SHA-256 为 `{digest}`，共 {len(model['weights'])} 个非零权重。",
        "下列结果来自重新读取的导出文件。正类为广告或诈骗。",
        "",
        "|来源|训练正例|训练负例|测试正例|测试负例|",
        "|---|---:|---:|---:|---:|",
    ]
    for source in sorted({row["source"] for row in rows}):
        cells = [
            str(counts[source, split, label])
            for split in ("train", "test")
            for label in (1, 0)
        ]
        lines.append("|" + "|".join([source, *cells]) + "|")
    for threshold in (0.5, 0.85, 0.9, 0.93, 0.95):
        lines.extend(
            [
                "",
                f"## 分数 ≥ {threshold}",
                "",
                "|来源|样本|TP|FP|TN|FN|精确率|召回率|误报率|F1|",
                "|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|",
            ]
        )
        for source, results in groups.items():
            lines.append("|" + "|".join([source, *measure(results, threshold)]) + "|")
    lines.extend(
        [
            "",
            "## 如何理解",
            "",
            "TP 是命中的广告，FP 是误报，TN 是正确放行，FN 是漏报。分母为零时用横线。",
            "context 是技术通知、社群和诈骗语境中的成对训练样本，单列的事件评估见[验收报告](validation.md)。synthetic 按模板留出，词表与训练集共享，难度偏低。challenge 是 40 条手写中文样本。group 用成对句子训练，另写 60 条中文群聊难例评估。uci 是英文短信，youtube 按视频留出，主要是英文评论。elder 为含汉字的反诈与安全场景。tatoeba 日常例句和 massive 助手请求为弱负例。合计受来源比例影响。",
            "",
            "开发时查看过这些留出集的错误。首轮模型在 0.5 阈值下命中合成广告 295/399（73.93%），手写广告 7/20（35%）。随后补充了短促销、引导操作和防骗警告的组合训练样本。表中数据用于开发阶段比较，未提供独立线上验证。",
            "五档分数仅供比较，未经线上校准。未使用真实 Telegram 群聊，也未计入群内行为、身份和处罚条件，不能将表中的误报率当作误封率。详见[新旧模型与处置对比](validation.md)及[长文检查](matters.md)。",
            "",
            "## 手写压力样本的错误",
            "",
            "只展示阈值 0.5 下的错误，具体句子便于核查误报和漏报。",
            "",
        ]
    )
    for row in rows:
        if row["source"] == "challenge":
            value = score(model, row["text"])
            if (value >= 0.5) != bool(row["label"]):
                kind = "漏报" if row["label"] else "误报"
                lines.append(f"- {kind} {value:.3f}　{row['text']}")
    return "\n".join(lines) + "\n"


def dump(path: Path, payload) -> None:
    path.write_text(
        json.dumps(payload, sort_keys=True, ensure_ascii=False, separators=(",", ":"))
        + "\n",
        encoding="utf-8",
    )


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--output", type=Path, default=DATA / "model.json")
    parser.add_argument("--report", type=Path, default=DATA / "evaluation.md")
    parser.add_argument("--probes", type=Path, default=DATA / "probes.json")
    parser.add_argument(
        "--all-probes",
        action="store_true",
        help="include all local samples in the probe file",
    )
    args = parser.parse_args()
    rows = [
        json.loads(line)
        for line in (DATA / "dataset.jsonl").read_text(encoding="utf-8").splitlines()
    ]
    seen = set()
    for row in rows:
        signature = key(row["text"])
        if signature in seen or row["split"] not in {"train", "test"}:
            raise ValueError("invalid split or duplicate sample")
        seen.add(signature)
    training = [row for row in rows if row["split"] == "train"]
    dump(args.output, train(training))
    raw = args.output.read_bytes()
    model = json.loads(raw)
    digest = hashlib.sha256(raw).hexdigest()
    report = evaluate(model, rows, digest)
    args.report.write_text(report, encoding="utf-8")
    probes = PROBES + [row["text"] for row in rows] if args.all_probes else PROBES
    dump(
        args.probes,
        [
            {"text": text, "normalized": normalize(text), "score": score(model, text)}
            for text in probes
        ],
    )
    print(report)


if __name__ == "__main__":
    main()
