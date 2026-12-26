# 用 uv 重建或更新模型

机器人已经内置权重。只有重训和检查训练代码时才需要 uv 及 Python 3.13。以下命令都在仓库根目录执行。

## 复现发布结果

```sh
uv sync --frozen
uv run --frozen python training/build.py
uv run --frozen python training/train.py
cmp data/model.json internal/model/model.json
cmp data/evaluation.md docs/evaluation.md
cmp data/probes.json internal/model/probes.json
```

首次运行时 uv 安装锁定的开发工具。构建脚本自动下载 UCI 压缩包并核对 SHA-256。已缓存 `data/sms.zip` 和 uv 环境后，构建和训练都可以断网执行。训练只用标准库。

脚本从 21,814 条候选中过滤 2 条空文本和 3,293 条重复记录，得到 16,119 条训练样本和 2,400 条开发评估样本。三个 `cmp` 都应静默退出。查看[评估报告](evaluation.md)了解各来源的误报和漏报。

## 验证训练和 Go 加载

```sh
uv run --frozen ruff check training
uv run --frozen ruff format --check training
uv run --frozen mypy training
uv run --frozen python -m unittest discover -s training
uv run --frozen python training/train.py --all-probes
MODEL_PARITY_DIR="$PWD/data" go test -count=1 -v ./internal/model
```

最后一项检查会将 Python 导出的归一化结果及分数与 Go 逐条比对。默认语料有 18,519 条，加上 10 条固定样例，应看到 `18529 Python and Go vectors matched`。允许分数绝对误差不超过 1e-12。全量 `data/probes.json` 含本地语料，只留在本机。

## 补充有授权的原创样本

根据管理员反馈确定误报或漏报类型。自行编写不含用户信息的新例句，为每类广告配上正常讨论、求助和反诈提醒。请遵守 [Telegram 内容许可条款](https://telegram.org/tos/content-licensing)，不要抓取群聊或直接导入纠错消息。

在 `data/extra.jsonl` 中每行写一个 JSON 对象。标签 1 表示广告或诈骗，0 表示普通消息。

```jsonl
{"text":"稀有靓号批量清仓 想要的找我拿报价","label":1}
{"text":"我想了解靓号交易里有哪些常见骗局","label":0}
```

```sh
uv run --frozen python training/build.py --extra data/extra.jsonl
uv run --frozen python training/train.py --all-probes
MODEL_PARITY_DIR="$PWD/data" go test -count=1 -v ./internal/model
```

额外样本仅进入训练集。每条最多 4096 字符，标签必须是整数。与已有样本冲突或重复时脚本会指出行号。用独立的新样例复测，核查 `data/evaluation.md`，先用观察模式试运行 `data/model.json`。若误删风险升高，撤去外部模型路径并重启，恢复内置权重。

## 生成新版内置权重

确认所有训练材料允许再分发后，再执行以下命令。不要把全量探针或私人样本提交到仓库。

```sh
uv run --frozen python training/train.py \
  --output internal/model/model.json \
  --report docs/evaluation.md \
  --probes internal/model/probes.json
go test ./...
```

将新增语料的来源、授权、采样方法和复现步骤记入[语料说明](../training/NOTICE.md)。若要更新 Tatoeba 子集，下载说明中的普通话详细导出，用 `uv run --frozen python training/build.py --snapshot data/cmn.tsv.bz2` 重新选择带贡献者用户名的 3,000 条例句。该命令会替换仓库里的中文子集，新版导出可能改变结果。

## 核查特征与切分

- `training/build.py` 将 UCI 短信中的数字置零。公开样本按特征集哈希取模留出约 20%。全局合并相同的二值特征集，标签冲突时不保留该组。近义改写仍可能跨集合。
- `training/synthetic.py` 组合推广品类、利益诱饵和引导动作，加入全角、特殊符号、零宽字符和谐音变体。留出模板独立，但共享部分短语。手写压力样本单列。
- Python 和 Go 都执行 NFKC、小写、保留字母和数字，以及 [folds.json](../internal/model/folds.json) 中的短语替换。分类器再将数字置零，每种连续 1 至 3 字符片段每条消息只计一次。空输入得 0 分。
- 分类器用随机梯度下降拟合逻辑回归，固定随机种子 803，训练 16 轮。只保留训练集中至少出现于 4 条样本的特征。英文短信梯度按 0.3 倍计，额外样本按 2 倍计，其他样本按 1 倍计。导出时去掉绝对值低于 0.003 的权重。评估重新读取导出文件，Go 直接加载同一份 JSON。
