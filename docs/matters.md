# 可选评估 · Matters 整篇文章

[Matters Spam Research Subset, Matters Lab](https://huggingface.co/datasets/thematters/matters-spam-research/tree/422ce11485dbd0f8f8512dd3392bcfbc4f44848b) 仅收录原作者以 CC0 发布的文章。整理、标注与去标识成果采用 [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)。群哨仅读取研究子集，按整篇文章打分，汇总结果，不回显原文，不将文章拆成短句或用于训练。

在仓库根目录按[训练指南](training.md)生成 `data/dataset.jsonl` 后执行以下命令。DuckDB 仅用于读取 Parquet，训练和生产不需要它。

```sh
uv run --frozen --with duckdb==1.4.3 python training/matters_eval.py \
  --dataset data/dataset.jsonl
```

脚本默认读取 `internal/model/model.json`，可用 `--model` 指定其他权重。首次运行下载三个固定文件到 `data/matters-research`，也可用 `--cache` 更换目录。每次读取均核对 SHA-256。传入 `--dataset` 时，排除与本地语料特征集相同的文章，排除数见 `overlap_excluded`。省略该参数时该值为 `null`，表示未检查重合。

三个原始分区合计 211 篇文章，包含 138 篇垃圾内容和 73 篇普通内容。全部作为外域评估。脚本按 `label_source`、`label_weight` 汇总篇数。该版本均经人工复标，权重同为 2.0，每篇计一次。模型分数达到 0.90 记为命中。文章体裁、长度与群聊差异很大，指标只用于检查跨场景表现，不纳入群消息评估，也不反映群内误删率。

|模型|命中垃圾文章|漏掉垃圾文章|普通文章误报|召回率|误报率|
|---|---:|---:|---:|---:|---:|
|扩充前 `5afbb2a`|23|115|3|16.67%|4.11%|
|扩充后 `6410d33`|17|121|4|12.32%|5.48%|
|消息特征 v2 `1db9a6a`|14|124|3|10.14%|4.11%|

三次按原始特征键核对均未发现重合。相较上版，v2 少误报 1 篇，也少命中 3 篇垃圾文章。不要据此模型自动审核整篇文章。开发中用这组汇总结果比较过候选，详见[模型选择](design.md#扩训取舍)。复测原版时按[策略评估](validation.md#重现)导出基线，给上面的命令追加 `--model data/baseline.json`。
