"""Run the hard-negative study locally, without changing published weights."""

import hashlib
import json
import re
from collections import Counter, defaultdict
from pathlib import Path

from build import DATA, ROOT, key
from compare import judge, load_cases, replay
from features import MODEL_DIR, features, normalize
from stress_cases import Pair, pairs, release_checks
from stress_fit import supplements
from train import dump, score, train

OUT = DATA / "stress"
BOT = ROOT / "bin/adbot"
VARIANTS = (
    ("plain", "普通短句", "none", False),
    ("hard", "定向正常", "all", False),
    ("ads", "普通短句和伪装广告", "none", True),
    ("paired", "定向正常和伪装广告", "all", True),
    ("build_only", "只替换构建通知", "build", True),
    ("no_build", "只替换其余正常样本", "other", True),
)
COVERAGE = (
    ("含 HTTP(S) 地址", r"https?://"),
    ("含两个以上 HTTP(S) 地址", r"https?://.*https?://"),
    ("GitHub 或 GitLab 路径", r"(?:github|gitlab)\.com/"),
    ("X 或 Twitter 帖子路径", r"(?:x|twitter)\.com/[^/\s]+/status/"),
    ("换行", r"\n"),
    ("连续至少 16 位数字", r"\d{16}"),
    ("独立的 32 至 64 位十六进制串", r"\b[0-9a-f]{32,64}\b"),
    ("至少 500 个字符", r"^.{500}"),
)


def coverage(training: list[dict]) -> list[str]:
    lines = ["|训练原文匹配项|正常|广告|", "|---|---:|---:|"]
    for title, pattern in (("总数", "^"), *COVERAGE):
        rx = re.compile(pattern, re.IGNORECASE | re.DOTALL)
        count = Counter(r["label"] for r in training if rx.search(r["text"]))
        lines.append(f"|{title}|{count[0]}|{count[1]}|")
    return lines


def number_check(training: list[dict], samples: list[Pair], model: dict) -> list[str]:
    grams = {"00", "000"}
    counts: Counter[tuple[str, int]] = Counter()
    for row in training:
        for gram in grams.intersection(features(normalize(row["text"]))):
            counts[gram, row["label"]] += 1
    lines = [
        "",
        "数字归零后，每个片段每条消息最多计一次。下表权重作用于对数几率。",
        "",
        "|片段|正常训练消息|广告训练消息|内置权重|",
        "|---|---:|---:|---:|",
    ]
    for gram in sorted(grams):
        weight = model["weights"].get(gram, 0.0)
        lines.append(f"|`{gram}`|{counts[gram, 0]}|{counts[gram, 1]}|{weight:.4f}|")
    without = {
        **model,
        "weights": {k: v for k, v in model["weights"].items() if k not in grams},
    }
    lines += [
        "",
        "仅在内存中移除这两个权重，分别对 12 条正常样本的正文与实体拼接结果打分。此处不执行 Go 的分段和处置逻辑。",
        "",
        "|场景|原分数 ≥ 0.90|移除后 ≥ 0.90|",
        "|---|---:|---:|",
    ]
    for scene in ("单条推文与伪装跳转", "提交摘要", "构建与发布"):
        texts = [combined(p.normal) for p in samples if p.scene == scene]
        before, after = [
            sum(score(m, text) >= 0.9 for text in texts) for m in (model, without)
        ]
        lines.append(f"|{scene}|{before}|{after}|")
    return lines


def combined(event: dict) -> str:
    return event["text"] + "\n" + " ".join(event.get("links", []))


def exclude_overlap(events: list[dict], reserved: set[str]) -> set[str]:
    keys = {key(text) for e in events for text in (e["text"], combined(e))}
    if keys & reserved:
        raise ValueError("evaluation text overlaps the original data")
    return reserved | keys


def fit(
    training: list[dict], reserved: set[str], scope: str, decoys: bool, path: Path
) -> None:
    extra = list(supplements(scope, decoys))
    keys = {key(row["text"]) for row in extra}
    if len(keys) != len(extra) or keys & reserved:
        raise ValueError("duplicate or overlapping trial supplement")
    dump(path, train(training + extra))


def summarize(samples: list[Pair], decisions: list[dict]) -> dict[str, Counter[str]]:
    counts: dict[str, Counter[str]] = defaultdict(Counter)
    for pair, normal, spam in zip(
        samples, decisions[::2], decisions[1::2], strict=True
    ):
        for group in (pair.scene, "合计"):
            c = counts[group]
            c["false"] += normal["action"] != "allow"
            c["delete"] += normal["action"] == "delete"
            c["hold"] += normal.get("review_confidence") in {"medium", "high"}
            c["hit"] += spam["action"] != "allow"
            c["both"] += normal["action"] == "allow" and spam["action"] != "allow"
    return counts


def coverage_report(
    training: list[dict], samples: list[Pair], decisions: list[dict], rules: list[dict]
) -> list[str]:
    base = MODEL_DIR / "model.json"
    model = json.loads(base.read_bytes())
    lines = [
        "# 合成群消息误报诊断",
        "",
        f"内置权重 SHA-256 为 `{hashlib.sha256(base.read_bytes()).hexdigest()}`。每个场景 12 对，合计 {len(samples)} 条正常消息和同样数量的广告或骗局。每条单独回放。模板共享，数字仅用于暴露问题，不能外推为线上概率。[结论和补样优先级](validation.md#正常消息覆盖诊断) · [复现步骤](training.md#合成误报诊断)",
        "",
        "## 训练覆盖",
        "",
        "对去重后的训练原文直接匹配，大小写不敏感。未还原混淆或上游清理掉的链接。各行可能重叠。",
        "",
        *coverage(training),
        *number_check(training, samples, model),
        "",
        "## 正常消息误判",
        "",
        "正文、拼接两列按纯模型分数 ≥ 0.90 计数，后者额外拼入链接实体。两列都不含简介和按钮。规则列用固定极低分重放，完整列使用实际判定策略和内置模型。完整误判包括建议复核或删除，另列其中的中高置信度复核与建议删除。最后一列为完整策略对配对广告的命中数。",
        "",
        "|场景|正文|拼接|规则|完整|中高复核|建议删除|命中广告|",
        "|---|---:|---:|---:|---:|---:|---:|---:|",
    ]
    stats = summarize(samples, decisions)
    quiet = summarize(samples, rules)
    for pair in samples:
        body = score(model, pair.normal["text"]) >= 0.9
        raw = score(model, combined(pair.normal)) >= 0.9
        for group in (pair.scene, "合计"):
            stats[group]["body"] += body
            stats[group]["combined"] += raw
    for group in [s for s in stats if s != "合计"] + ["合计"]:
        c = stats[group]
        lines.append(
            f"|{group}|{c['body']}|{c['combined']}|{quiet[group]['false']}|{c['false']}|{c['hold']}|{c['delete']}|{c['hit']}|"
        )
    return lines


def rule_checks(samples: list[Pair], neutral: Path) -> list[str]:
    lines = [
        "",
        "## 保持链接不变的措辞对照",
        "",
        "只替换正常消息中的一处文字，记录修改后仍被误判的条数。每行 12 条，均保留原链接实体。",
        "",
        "|唯一变化|规则误判（前 → 后）|完整策略误判（前 → 后）|",
        "|---|---:|---:|",
    ]
    for scene, before, after in (
        ("代理配置讨论", "反向代理", "网关"),
        ("公益活动与招募", "招募", "寻找"),
        ("反诈引用", "", "谨防诈骗，"),
    ):
        source = [p.normal for p in samples if p.scene == scene]
        changed = [{**e, "text": e["text"].replace(before, after, 1)} for e in source]
        label = f"「{before}」改为「{after}」" if before else f"引用前加「{after}」"
        counts = []
        for model in (neutral, MODEL_DIR / "model.json"):
            hits = [
                sum(d["action"] != "allow" for d in judge(group, BOT, model))
                for group in (source, changed)
            ]
            counts.append(f"{hits[0]} → {hits[1]}")
        lines.append("|" + "|".join([label, *counts]) + "|")
    return lines


def compare_trials(
    cases: list[dict], samples: list[Pair], paths: list[tuple[str, str, Path]]
) -> list[str]:
    by_scene: dict[str, list[str]] = defaultdict(list)
    comparisons = []
    follow = list(release_checks())
    for slug, title, path in paths:
        stats = {}
        for batch, suffix in ((samples, ""), (follow, "-followup")):
            decisions = judge([e for pair in batch for e in pair[1:]], BOT, path)
            dump(OUT / (slug + suffix + "-decisions.json"), decisions)
            stats.update(
                {
                    k: v
                    for k, v in summarize(batch, decisions).items()
                    if k != "合计" or not suffix
                }
            )
        for group, c in stats.items():
            by_scene[group].append(f"{c['false']} / {c['hit']}")
        result = replay(cases, BOT, path)
        dev, hand = result["total"], result["holdout"]
        c = stats["合计"]
        comparisons.append(
            f"|{title}|{c['false']}|{c['hold']}|{c['delete']}|{c['hit']}|{c['both']}|{dev['normal_flag']} / {dev['spam_flag']}|{dev['normal_delete']}|{hand['normal_flag']} / {hand['spam_flag']}|"
        )
    lines = [
        "",
        "## 补训对照",
        "",
        "各实验从原训练集重新训练，追加 192 条，保持行序、种子、轮次和阈值一致。奇数行 96 条为普通短句或定向正常消息，偶数行 96 条为另一批普通短句或伪装广告。额外样本权重为 1。内置版未追加样本。两侧正确要求正常消息放行且对应广告触发复核或删除。",
        "",
        "末两行是追加排查，以「普通短句和伪装广告」为对照，只替换 12 条构建通知或只替换另外 84 条正常消息，广告保持一致。开发集为 3,766 条，手写集为 64 条。",
        "",
        "|版本|误判|中高复核|建议误删|命中广告|两侧正确|开发集误判 / 命中|开发集误删|手写集误判 / 命中|",
        "|---|---:|---:|---:|---:|---:|---:|---:|---:|",
        *comparisons,
        "",
        "### 各场景误判数 / 广告命中数",
        "",
        "最后一行另写 8 对不同格式的通知，在前四组实验之后编写，未参与任何补训或上表汇总。",
        "",
        "|场景|内置|普通|定向|普通和广告|定向和广告|只换构建|只换其余|",
        "|---|" + "---:|" * len(paths),
    ]
    for scene, values in by_scene.items():
        if scene != "合计":
            lines.append("|" + "|".join([scene, *values]) + "|")
    return lines


def run() -> list[str]:
    OUT.mkdir(parents=True, exist_ok=True)
    cases = load_cases(
        DATA / "dataset.jsonl", ROOT / "internal/guard/testdata/holdout.tsv"
    )
    with (DATA / "dataset.jsonl").open(encoding="utf-8") as stream:
        training = [r for r in map(json.loads, stream) if r["split"] == "train"]
    if any(r["source"] == "extra" for r in training):
        raise ValueError("rebuild the default dataset before running this study")
    samples = list(pairs())
    events = [e for pair in samples for e in pair[1:]]
    reserved = exclude_overlap(events, {key(r["text"]) for r in training + cases})
    reserved = exclude_overlap(
        [e for pair in release_checks() for e in pair[1:]], reserved
    )
    with (OUT / "events.jsonl").open("w", encoding="utf-8") as stream:
        for i, p in enumerate(samples + list(release_checks())):
            for label, e in enumerate(p[1:]):
                record = {"pair": i, "scene": p.scene, "label": label, "event": e}
                print(json.dumps(record, ensure_ascii=False), file=stream)
    neutral = OUT / "neutral.json"
    dump(neutral, {"version": 1, "bias": -100, "weights": {"0": 0}})
    rules = judge(events, BOT, neutral)
    base = MODEL_DIR / "model.json"
    paths = [("base", "当前内置", base)]
    for slug, title, scope, decoys in VARIANTS:
        path = OUT / (slug + ".json")
        fit(training, reserved, scope, decoys, path)
        paths.append((slug, title, path))
    return (
        coverage_report(training, samples, judge(events, BOT, base), rules)
        + rule_checks(samples, neutral)
        + compare_trials(cases, samples, paths)
    )


if __name__ == "__main__":
    report = "\n".join(run()) + "\n"
    (OUT / "report.md").write_text(report, encoding="utf-8")
    print(report, end="")
