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

首次运行时 uv 安装锁定的开发工具。构建脚本从 UCI、Hugging Face 和 Amazon 下载约 40 MB 的固定文件，不执行上游代码。缓存为 `data/sms.zip` 和 `data/community/`。每次读取都检查大小和 SHA-256。校验失败时先核对来源，再移走损坏的缓存文件重试。缓存和 uv 环境齐备后可以断网重建。训练只用标准库。

在各来源初筛后，脚本从 31,538 条候选中过滤 10 条空文本和 3,663 条重复记录。再按实际进入 v2 分类器的特征去掉 764 条空白、重复或与评估集重合的训练记录。没有相反标签的冲突组。得到 23,335 条训练样本和 3,766 条开发评估样本。三个 `cmp` 都应静默退出。查看[评估报告](evaluation.md)了解各来源的误报和漏报。

## 社区数据的用途

保留上版的开发集和分区。三个新增公开短文本来源经两次去重后合计 6,693 条。[许可、署名及版本](../training/NOTICE.md)随模型分发。

|来源|训练|开发评估|处理方式|
|---|---:|---:|---|
|Elder Safety|170|22|筛出含汉字且明确标注为诈骗或安全的情景。使用原始训练与留出文件，排除含糊标签、多语解答和推理文本|
|YouTube Spam|1,248|300|第五个视频整组留出，从其余四个视频排除同名评论者。评论主要为英文|
|MASSIVE 1.1|3,969|984|取社交、邮件、推荐、出行、新闻、问答与外卖七类请求。按编号哈希选简体或繁体一种译文，沿用原 train 和 test。只作普通文本弱负例|
|本项目中文群聊样例|1,536|60|12 类场景共 96 对不同结尾，每对搭配 8 种相同开场白。另写 30 条广告和 30 条正常讨论，不从训练模板生成|
|本项目语境对照|1,056|0|[22 类场景](../training/context_samples.py)，每类 8 对结尾和 3 种开场，各 528 条正常消息与广告|

中文群聊样例覆盖伪验证、冒充查询结果、图文引流、收款变更、推广任务等。模型只学习文本，真实按钮目标仍由 Go 规则检查。组合数不能代表独立事件数量。另有 [211 篇 Matters 文章](matters.md)只用于检查跨场景表现。

## 验证训练和 Go 加载

```sh
uv run --frozen ruff check training
uv run --frozen ruff format --check training
uv run --frozen mypy training
uv run --frozen python -m unittest discover -s training
uv run --frozen python training/train.py --all-probes
MODEL_PARITY_DIR="$PWD/data" go test -count=1 -v ./internal/model
```

最后一项检查会将 Python 导出的归一化结果及分数与 Go 逐条比对。默认语料有 27,101 条，加上 14 条固定样例，应看到 `27115 Python and Go vectors matched`。允许分数绝对误差不超过 1e-12。全量 `data/probes.json` 含本地语料，只留在本机。

## 合成误报诊断

先按上文重建默认语料。用当前程序分别回放 200 对开发样例和 110 条另写的验收事件，每条都使用独立的群号。[逐场景结果](acceptance.md)由以下命令复现。实验不连接 Telegram，也不会访问样例链接。

```sh
go build -trimpath -o bin/adbot ./cmd/adbot
uv run --offline --frozen python training/acceptance.py > data/acceptance.md
cmp data/acceptance.md docs/acceptance.md
```

如果要复现[早期补训对照](stress.md)，请在 `4ee18eb` 的独立工作区按该版本说明重建语料和模型，再执行以下命令。当前评分与特征已变化。

```sh
go build -trimpath -o bin/adbot ./cmd/adbot
uv run --offline --frozen python training/stress_eval.py
cmp data/stress/report.md docs/stress.md
```

脚本在 `data/stress/` 生成 400 条虚构事件、6 套实验权重、极低分对照权重和逐条判定。默认训练脚本不读取这个目录。不要把试验权重设为 `MODEL_PATH`。实验依赖对应版本的判定逻辑和默认语料，有额外训练样本时会停止。

- [评估样例](../training/stress_cases.py)将正常消息和广告按对排列。`events.jsonl` 每行包含 `pair`、`scene`、`label` 和 `event`，先正常后广告。前 384 条为主测试，末尾 16 条是补充观察。每轮判定文件分别为 `<版本>-decisions.json` 和 `<版本>-followup-decisions.json`，各自从第一个样本开始编号。
- [实验训练样本](../training/stress_fit.py)另用一组主题、标识和模板。实验检查正文和拼接链接后的特征集与训练、开发及手写集无重合。同一测试对可以共享正文，例如只替换隐藏目标、简介或按钮。模板近似仍会高估泛化能力。
- [诊断程序](../training/stress_eval.py)输出[逐场景结果](stress.md)。新增样本每条按 1 倍计，使用 `--extra` 会按 2 倍计，不能直接复现实验。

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

- `training/build.py` 将 UCI 短信中的数字置零。仅 UCI 短信和 Tatoeba 按特征集哈希取模留出约 20%。三个新增公开来源清理 HTML、网址、@ 账号等并将数字置零。全局合并相同的二值特征集，标签冲突时不保留该组。近义改写仍可能跨集合。
- `training/synthetic.py` 组合推广品类、利益诱饵和引导动作，加入全角、特殊符号、零宽字符和谐音变体。留出模板独立，但共享部分短语。手写压力样本单列。
- v2 先去掉 HTTP(S) 或 www 开头的网址中的 ASCII 部分、至少 12 位的连续十进制编号、符合边界且至少 16 位的十六进制串、多段数字版本号和时分秒。链接旁的中文会保留。二次去重使用经过这些处理的片段集合，开发集原样保留，训练集让出重合项。额外样本若变为空或重合则拒绝构建。
- Python 和 Go 都执行 NFKC、小写、保留字母和数字，以及 [folds.json](../internal/model/folds.json) 中的短语替换。分类器再将数字置零，每种连续 1 至 3 字符片段每条消息只计一次。训练不为 `00` 和 `000` 分配权重，保留相邻文字与数字组合。空输入得 0 分。
- 分类器用随机梯度下降拟合逻辑回归，固定随机种子 803，训练 16 轮。特征至少累计出现 6 次才保留。中文群聊组合样本在计数和梯度中都按开场白数量的倒数计，即每条 1/8。其余样本每条计一次。UCI 短信和 YouTube 评论梯度按 0.5 倍计，语境对照样本按 0.4 倍，MASSIVE 按 0.25 倍，额外样本按 2 倍，其他按 1 倍。
- 为减轻长消息中无关单字累加造成的误报，每个入选的单字符权重减 0.04，双字和三字权重保持原值。然后去掉绝对值低于 0.003 的权重。评估重新读取导出文件，Go 直接加载同一份 JSON。权衡结果见[策略评估](validation.md)。
- 新模型标记为 `version=2` 和 `features=message`。归一化后长度 n 超过 128 个字符时，将特征权重和乘以 `sqrt(128 / min(n, 256))`，偏置不变。Go 仍支持 v1 权重，沿用原评分公式。更换旧程序前需配套旧权重。详细设计见[评分与规则](design.md#消息特征与语境复核)。
