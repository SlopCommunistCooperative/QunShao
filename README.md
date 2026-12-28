# 群哨 · QunShao

[![MITNC 1.0 · No Claude](https://img.shields.io/badge/MITNC_1.0-No_Claude-b91c1c)](LICENSE)

群哨是面向中文 Telegram 群组的反广告机器人。它以 Go 单进程运行，内置中文广告分类器，通过 Bot API 长轮询群消息。普通 VPS 可用 CPU 推理，运行时无需 Python、GPU、外部 AI 服务或数据库。二维码解析内置，图片文字识别可选用本机 Tesseract。

**默认只观察，不删消息。** 线上默认使用规则与行为检测。按下文核实许可后，才能对选定的群启用模型和 OCR。离线样例直接使用内置模型。

## 先在本机试跑

源码需要 Go 1.23 或更高版本。已有 Linux 发布包时，解压并进入 `adbot` 目录，跳过编译。

```sh
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o adbot ./cmd/adbot
./adbot -check '刷单返利，日赚五百，联系 @example_test'
./adbot -check '警惕刷单返利骗局，别把验证码发给陌生人'
./adbot -replay examples/replay.jsonl
```

前两条判定分别为 `delete` 和 `allow`。回放输出 8 行 JSON，按输入顺序模拟每次删除成功，包含编辑、资料引流、分段和复犯。没有令牌也能运行，不向 Telegram 发请求。`-image poster.png` 可与 `-check '图片说明'` 一起使用。

## 接入群组

1. 在 [@BotFather](https://t.me/BotFather) 创建机器人，显示名称可用「群哨」。将它加入目标群，设为管理员，授予删除消息权限。启用禁言或封禁时另授予限制成员权限。参见 [Bot FAQ](https://core.telegram.org/bots/faq#what-messages-will-my-bot-get)。
2. 只运行一个轮询实例。已有 webhook 的机器人先确认原服务已停用，再按 [deleteWebhook](https://core.telegram.org/bots/api#deletewebhook) 切换。程序不会自动清除 webhook 或丢弃待处理更新。
3. 执行以下命令，编辑 `.env` 填入令牌。文件只放可信的配置行，不要把真实令牌发给他人或提交到 Git。

```sh
umask 077
cp .env.example .env
vi .env
set -a
. ./.env
set +a
./adbot -groups
```

4. 在目标群发一条测试消息。`-groups` 只读取首批最多 30 条待处理更新，输出群号，最多等待约 25 秒。它不会确认更新，也不列出没有新消息的群。确定群号后，编辑 `.env`，例如 `CHAT_IDS=-1001234567890`。
5. 重新载入环境并启动。观察日志中的 `chat`、`message`、`action` 和 `reasons`。群管理员用 `/adstatus` 验证配置。

```sh
set -a
. ./.env
set +a
./adbot
```

6. 先由普通测试账号发送自造样例，确认管理员免罚和正常消息不受影响。确认可接受误删风险后，改为 `MODE=delete` 并重新载入环境、重启。要停止处置，恢复 `observe`。每次更改配置都需重启。

### 模型与内容许可

[Telegram 内容许可条款](https://telegram.org/tos/content-licensing)对平台数据用于机器学习的训练、验证及部署都有严格限制。请先核实适用的许可或例外，涉及用户同意时需满足逐人、知情、明确、持续和限定范围等要求。勾选配置本身不能取得授权。另见[机器人开发者条款](https://telegram.org/tos/bot-developers)。

有相应权限时，把适用群号同时写入 `CHAT_IDS` 和 `ML_CHAT_IDS`。无法确认时保持后者为空。需要 OCR 时另按[图片识别说明](docs/media.md)安装语言包并设置 `OCR_LANG=chi_sim`。撤回授权时移除对应群号并重启，清理不再需要的资料。不要把聊天记录用于复训或基准测试。

## 配置参考

程序读取环境变量，前台示例用 shell 载入文件。systemd 直接读取配置文件。

|变量|默认值|含义|
|---|---|---|
|BOT_TOKEN|必填|BotFather 令牌|
|CHAT_IDS|必填|允许处理的负群号，英文逗号分隔|
|MODE|observe|所有已配置群的最高处罚级别|
|REVIEW_MODE|hold|可疑消息默认先禁言再复核，可选 `buttons` 或 `off`。受 MODE 和群权限限制|
|REVIEW_MUTE_DAYS|30|新复核禁言天数，整数 1 至 365。调整后不改变已有期限|
|ML_CHAT_IDS|空|获准使用模型的群号，必须属于 CHAT_IDS|
|SCAN_BIO|true|尝试读取简介和频道描述，失败按未知处理|
|SCAN_IMAGES|true|下载合规大小的 JPEG 或 PNG，读取二维码及可选文字|
|OCR_LANG|空|启用 OCR 的语言，仅用于 ML_CHAT_IDS 内的群|
|MODEL_PATH|空|留空使用内置权重，外部文件无效时拒绝启动|
|LABELS_PATH|var/labels.json|本地管理员纠错指纹文件，目录需可写|

|MODE|执行上限|
|---|---|
|observe|只记录建议，仍响应有权限的管理命令|
|delete|仅删除命中的当前消息|
|mute|复核时可暂禁。明确违规先删除，超级群第二次及以后符合升级条件时禁言 5 分钟|
|ban|复核时可暂禁。明确违规先删除，超级群第二次禁言，第三次及以后符合条件时永久封禁|

**慎用 ban。** [Telegram 的 banChatMember](https://core.telegram.org/bots/api#banchatmember) 在超级群会清除被封禁用户的全部消息。解除封禁不能恢复消息。机器人只在明确高风险正文或凭证诱导含联系方式，且先前已成功删除独立违规消息时升级。统计窗口为本群最近 30 分钟内最多 512 条处理记录。重启清空计数。资料、图片、协同、管理员匹配或单独模型高分均不能独立触发升级。

## 群内复核按钮

**可疑但证据不足的消息进入 `review`。在允许禁言的超级群中，群哨默认自动禁言发送者 30 天，保留原消息，等待管理员复核。** 管理员可以立即放行。正常消息直接通过，明确广告按 `MODE` 处理。复核依据来自综合判定，单纯的低广告分不会触发禁言。

给机器人和负责复核的管理员授予删除消息、限制成员权限，按下例配置并重启。若沿用旧版 `.env`，请把 `REVIEW_MODE=buttons` 改成 `hold` 或删除该行。未配置 `MODE` 时仍只观察。

```dotenv
MODE=mute
REVIEW_MODE=hold
REVIEW_MUTE_DAYS=30
```

群哨先在原群或话题里回复卡片，确认发卡成功、权限有效且能保存挂起记录后自动禁言，无需管理员先点按钮。卡片显示理由、原消息编号和禁言截止时间，全群可见。群主或有删除权限的管理员可以复核，操作禁言和提前解禁还需限制成员权限。

|按钮|执行结果|
|---|---|
|✅ 放行|保留原消息，记录正常样本的指纹。若本次禁言仍匹配，提前解除|
|确认广告并尝试删除|删除原消息并记录广告指纹。消息已满 [48 小时](https://core.telegram.org/bots/api#deletemessage)时只记录并提示手动删除。原禁言到期解除，不累计复犯次数|
|禁言 30 天|仅手动模式提供。按配置天数暂禁，保留前两个按钮，不能重复续期|

- `hold` 默认自动挂起。限 `MODE=mute` 或 `ban` 下的超级群普通成员。普通群、频道身份、`MODE=delete` 或缺少限制权限时只提供放行和确认广告。
- `buttons` 由管理员决定是否暂禁。`off` 只记录复核建议。`MODE=observe` 始终不发卡、不处罚。
- **正常的兼职讨论、个人资料或二维码也可能触发复核。** 上线前先在测试群用普通账号发送「兼职日结」，检查自动挂起期限，再点「放行」确认恢复发言。建议安排管理员及时处理误报。

有禁言的复核卡有效至禁言结束。无人处理会保留原消息，由 Telegram 到期解禁。重启后使用同一机器人、群号、状态目录及允许禁言的复核配置即可继续操作。卡片丢失可用 `/adham 原消息编号` 放行。编辑不会解除或延长禁言，旧判断失效，必要时保留单独解禁入口。其他管理员改变了限制或机器人权限不足时，请在 Telegram 管理界面处理。

每群最多 512 条挂起记录。未禁言的卡片最多 16 张，有效 10 分钟，重启或近期记录淘汰后失效。同一发送者同时只保留一张。挂起记录已满或无法写入时，不发起新禁言。

## 管理员纠错

群主或有删除权限的具名管理员可以回复目标消息发送命令，也可以填写日志里的消息编号。命令结果发回本群，所有成员可见。匿名身份无法验证。

|命令|作用|
|---|---|
|`/adstatus`|查看本群运行模式与开关|
|`/adwhy 123`|查看近期消息的建议、分数和理由|
|`/adham 123`|把误报改为放行，清除相同指纹的近期计分|
|`/adspam 123`|把漏报标为广告，下次相同指纹建议删除|

按钮与命令共用本地纠错，仅匹配本群、同一发送者、相同内容与资料等证据。复核期间，对原消息用 `/adham` 等同点放行，`/adspam` 只标记广告并关闭卡片，保留原消息。命令不会补删、恢复消息或解除其他处罚。未挂起的消息可凭日志编号操作，记录过期或重启后无法按原编号纠错。长期改进请按 [uv 训练指南](docs/training.md) 补充独立且有权使用的样本，复测后替换模型。

## 使用 Docker 部署

在仓库根目录构建镜像并离线回放。预期输出 8 行 JSON，无需令牌。

```sh
docker build -t qunshao:local .
docker run --rm -i --network none qunshao:local -replay - < examples/replay.jsonl
```

按[接入群组](#接入群组)创建机器人。首次配置时复制 `.env.example` 为 `.env`，限制文件权限为 `0600`，填入 `BOT_TOKEN`。停止同一令牌的其他轮询实例后，可用 `docker run --rm --env-file .env qunshao:local -groups` 获取群号。将群号写入 `CHAT_IDS`，先保持 `MODE=observe`。

```sh
docker run -d --name qunshao --restart unless-stopped \
  --env-file .env \
  --mount type=volume,src=qunshao-state,dst=/var/lib/adbot/var \
  qunshao:local
docker logs -f qunshao
```

机器人通过长轮询连接 Telegram，无需映射端口。容器以 UID/GID `10001:10001` 运行。保留 `LABELS_PATH=var/labels.json` 时，纠错和复核挂起记录都保存在 `qunshao-state` 卷中。修改 `.env` 或更新镜像后，执行 `docker stop qunshao && docker rm qunshao`，再用原卷重新创建容器。

镜像已包含简体中文和英文 OCR 语言包，默认关闭 OCR。按[模型与内容许可](#模型与内容许可)配置 `ML_CHAT_IDS` 后，可设置 `OCR_LANG=chi_sim` 或 `chi_sim+eng`。

## 在 Linux 上常驻

先停止前台实例。以下命令适用于使用 systemd 的 Linux。服务以动态用户运行，默认状态文件位于 `/var/lib/adbot/var/labels.json`。外部模型放在服务可读、非家目录的绝对路径。

```sh
sudo install -m 0755 adbot /usr/local/bin/adbot
sudo install -m 0600 .env /etc/adbot.env
sudo install -m 0644 deploy/adbot.service /etc/systemd/system/adbot.service
sudo systemctl daemon-reload
sudo systemctl enable --now adbot
sudo journalctl -u adbot -f
```

编辑 `/etc/adbot.env` 后执行 `sudo systemctl restart adbot`。如需恢复内置模型，清空 `MODEL_PATH` 后重启。出现 401 检查令牌，409 检查重复轮询或 webhook，403 检查成员与管理权限。收到限流或网络错误时查看日志。为避免重复处罚，单次操作失败不自动补发。请保持主机时钟同步，过旧的更新会跳过。

## 检测范围与数据处理

- 处理正文、媒体说明、隐藏超链接、按钮、可见转发来源、昵称、用户名、可读取的简介，以及贴纸发送者资料。对全角字符、零宽符号、部分拆字、谐音和繁体做归一化。不会访问用户发来的链接。
- 同批消息只处理最终版本，后续编辑重新判定。识别同账号分段和多账号推广相同目标，命中时最多删除当前片段。频道身份最多删帖，跳过关联频道自动转发和匿名管理员。可见性、缓存、OCR 和上下文都有局限，详见[设计与调研](docs/design.md)。
- 日志有群号、消息号、建议和处置结果，不记录正文、简介、令牌和原始图片。内存临时保留资料、短消息片段和目标。纠错文件最多 2,048 个 SHA-256 指纹和标签，哈希仍可能被猜测。请限制文件与日志访问，按需轮转或删除。删除纠错库前停机，重启后所有本地纠错失效。
- 挂起文件与 `LABELS_PATH` 同目录，以 `.holds.json` 结尾。文件名含机器人和群编号，内容含发送者、消息和卡片编号、时间及纠错指纹。请妥善保管。处理结束或到期后清理，停用群组前请先处理挂起记录，删文件不会解除 Telegram 限制。
- 上线前告知成员用途、处理范围、保留期限和申诉途径。项目不包含托管服务，不自动上报或收集群聊数据。

## 开发与验收

[训练及复现](docs/training.md) · [语料来源与许可](training/NOTICE.md) · [模型报告](docs/evaluation.md) · [策略评估](docs/validation.md) · [性能报告](docs/performance.md) · [决策日志](decisions.tsv)

运行 `./scripts/verify.sh` 重建默认数据、检查类型与格式、复训并核对模型、执行竞态测试和回放。会覆盖 `data/` 下同名生成物。运行 `./scripts/benchmark.sh` 测单核性能。运行 `./scripts/package.sh` 生成 Linux amd64 和 arm64 包与校验和。

## 许可

**MITNC 1.0 中的 NC 代表 No Claude。**

项目原创代码、文档、合成样本和模型权重采用 [MITNC 1.0](LICENSE)。[上游协议](https://github.com/the-shop/mitnc/blob/v1.0/LICENSE)第 2 条将 Anthropic 及条款列明的关联方等排除在授权范围外。未被排除的使用者可依协议商用。项目属于源码可用软件，不符合 [OSI 开源定义](https://opensource.org/osd)。

再分发时请保留完整许可和版权声明，衍生作品仍须遵守第 2 条。第三方依赖和外部语料仍按各自的许可使用，详见[数据说明](training/NOTICE.md)及 [Tatoeba 署名清单](training/tatoeba.tsv)。
