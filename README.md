# 群哨 · QunShao

**面向中文 Telegram 群组的反广告机器人。** 群哨在本地识别广告，管理员可直接在群内查看判定依据、复核可疑消息。

![群哨离线判定示例。“刷单返利，日赚五百，加我”建议删除，“警惕刷单返利，别转钱”放行。](docs/qunshao.svg)

[离线试跑](#离线试跑) · [Docker 部署](#docker-部署) · [管理指南](docs/operations.md) · [实测效果](#实测效果)

## 一条只有表情的广告

在[模拟群聊](examples/replay.jsonl)中，一名成员只发送了一个 😸。引流信息藏在昵称「兼职日结」和个人简介「加薇 example123」中。群哨结合这两处线索，以「资料引流」为由建议删除该消息。

同一段群聊还展示了两种常见的推广方式。

- **事后编辑。** 发送者将已放行的「晚上好呀」改为附带链接的「刷单返利」。群哨收到编辑通知后重新判断，建议删除。
- **分段发布。** 群哨将「兼 职 日 结」标记为待复核。两秒后，同一账号发来联系方式，群哨结合前文建议删除第二条消息。

管理员可用 `/adwhy` 回复原消息，查看判定依据。启用复核卡后，群哨会在原话题中列出疑点，供管理员选择放行或确认广告。

**成员没发言，也可能通过入群提示打广告。** 群哨收到入群事件就检查新成员的昵称、用户名和能读取的简介，关联 [30 秒内主动退出和多账号集中入群](docs/operations.md#入群广告与秒退)。仅凭秒退或人数增加不会处罚成员。

**「查询成功」下的「查看详情」也可能是私群邀请。** 群哨逐个检查按钮文案和实际链接，也检查 Telegram 送达的其他机器人消息。详见[机器人互通与数字 ID 白名单](docs/operations.md#按钮引流与机器人白名单)。

启用 [`MODE=ban`](docs/operations.md#违规处理与申诉) 后，群哨对同一成员首次违规发出警告，第二次禁言 30 分钟，第三次封禁。当事人可直接在警告或禁言提醒下申诉，由管理员复核。

## 离线试跑

在仓库根目录执行以下命令，即可验证图中的两条判定并回放整段模拟群聊。离线测试无需 Telegram 令牌。

```sh
docker build -t qunshao:local .
docker run --rm --network none qunshao:local \
  -check '刷单返利，日赚五百，加我'
docker run --rm --network none qunshao:local \
  -check '警惕刷单返利，别转钱'
docker run --rm -i --network none qunshao:local \
  -replay - < examples/replay.jsonl
```

两次 `-check` 分别返回 `delete`（删除建议）和 `allow`（放行）。输入「兼职日结」时，结果为 `review`（待复核）。回放程序假定每次删除均成功，按顺序输出 8 行 JSON。

**普通 VPS 即可运行群哨。** Go 程序内置分类模型，使用 CPU 在本地评分，无需 GPU、数据库或第三方 AI 服务。除 Docker 外，也支持[直接运行](docs/operations.md#直接运行)和 [systemd 部署](docs/operations.md#使用-systemd)。

## Docker 部署

1. 通过 [@BotFather](https://t.me/BotFather) 创建机器人，将其加入目标群并设为管理员，授予发言和删除消息的权限。
2. 将 [`.env.example`](.env.example) 复制为 `.env`，设置文件权限为 `0600`，填写令牌 `BOT_TOKEN` 和[群号](docs/operations.md#获取群号) `CHAT_IDS`。
3. 在项目根目录使用 [Docker Compose](compose.yaml) 构建并启动容器。每个令牌仅运行一个轮询实例，无需开放入站端口。

```sh
docker compose up -d --build
docker compose logs -f bot
```

群哨默认以观察模式运行，**仅记录处置建议，不自动删除消息**。管理员可在群内发送 `/adstatus` 查看当前模式。确认判定结果符合群规后，将 `MODE` 设为 `delete` 并[重建容器](docs/operations.md#使用-docker)，即可启用自动删除。沿用原数据卷可保留纠错、禁言和申诉记录。

使用 [`MODE=debug`](docs/operations.md#调试模式) 可在群内预览处置效果。群哨会在原话题回复模拟结果，放行的消息可用 `/adwhy` 查询。调试期间不会实际删帖、禁言或封禁。

> **复核期间保留原消息。** 在允许禁言的超级群中，群哨默认按广告置信度[分级处理](docs/operations.md#群内复核按钮)。低置信度仅发送复核卡，中等置信度禁言 5 分钟，高置信度禁言 30 分钟。管理员可随时提前放行。

离线示例使用内置模型。群聊默认依据规则和近期行为进行判断，支持二维码识别。启用模型或 OCR 前，请查看[许可与配置](docs/operations.md#模型与内容许可)。

## 实测效果

在 [64 条手写样例](docs/validation.md)的离线测试中，**群哨建议删除的 23 条消息均为广告**。另有 4 条广告进入复核。

| 消息 | 建议删除 | 建议复核 | 放行 |
| --- | ---: | ---: | ---: |
| 广告 | 23 | 4 | 5 |
| 正常聊天 | 0 | 5 | 27 |

以跟单广告为例，群哨识别出「零基础教学，一对一带单 `@vipgroup_demo`」，但未识别出措辞更隐晦的「上车！明天开盘跟着老师布局，懂的私」。

当前[训练和评估语料](docs/training.md)共 27,101 条。30 条中文广告难例中识别出 12 条。[合成事件回放](docs/acceptance.md)另测了提交摘要、社交链接、伪装通知和反诈转述。[分来源对照](docs/validation.md)列出了复核和删除建议的变化。

在 Apple M1 单核环境下，[离线回放 8,000 条短消息](docs/performance.md)的耗时中位数为 **0.20 秒**，共测试 5 轮。

[管理员命令](docs/operations.md#管理员纠错) · [图片识别](docs/media.md) · [模型训练](docs/training.md) · [模型评估](docs/evaluation.md) · [开发与验收](docs/operations.md#开发与验收)

## 许可

群哨采用 [MITNC 1.0（No Claude）](LICENSE)。第 2 条排除 Anthropic 及条款列明的关联方。再分发时请保留完整许可、版权声明和[语料署名](training/NOTICE.md)。
