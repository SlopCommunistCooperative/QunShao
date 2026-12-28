# 群哨 · QunShao

**中文 Telegram 群的反广告机器人。** 在自己的服务器上识别广告，直接在群里复核。

![群哨离线判定示例。“刷单返利，日赚五百，加我”建议删除，“警惕刷单返利，别转钱”放行。](docs/qunshao.svg)

[离线试跑](#离线试跑) · [Docker 部署](#docker-部署) · [管理指南](docs/operations.md) · [实测效果](#实测效果)

## 只发了一个 😸，广告在哪？

点开头像就看见了。昵称是「兼职日结」，简介写着「加薇 example123」。群哨会一起检查消息和能读到的个人资料，省得管理员挨个点开头像。

在[这段模拟群聊](examples/replay.jsonl)里，群哨给这条消息标了「资料引流」，还识别出另外两种广告。

- **发完再改。** 先发「晚上好呀」，等消息放行再换成带链接的「刷单返利」。群哨收到编辑通知后会重新判断。
- **拆成两条。** 先发「兼 职 日 结」，两秒后补上联系方式。群哨建议复核第一条，删除第二条。

管理员用 `/adwhy` 回复原消息就能查到原因。开启复核卡后，群哨会在原话题里列出疑点，管理员可以当场放行或确认广告。

## 离线试跑

在仓库根目录构建镜像，试试图里的两句话，再回放整段群聊。无需 Telegram 令牌。

```sh
docker build -t qunshao:local .
docker run --rm --network none qunshao:local \
  -check '刷单返利，日赚五百，加我'
docker run --rm --network none qunshao:local \
  -check '警惕刷单返利，别转钱'
docker run --rm -i --network none qunshao:local \
  -replay - < examples/replay.jsonl
```

两次 `-check` 分别返回 `delete` 和 `allow`。换成「兼职日结」，结果是 `review`（交给管理员复核）。回放模拟每次删除成功，输出 8 行 JSON。

**一台普通 VPS 就能跑。** 群哨把模型打包进 Go 程序，用 CPU 在本机评分，无需 GPU、数据库或第三方 AI 服务。支持[直接运行](docs/operations.md#直接运行)和 [systemd 部署](docs/operations.md#使用-systemd)。

## Docker 部署

1. 在 [@BotFather](https://t.me/BotFather) 创建机器人，拉进群并设为管理员，授予发言和删帖权限。
2. 复制 [`.env.example`](.env.example) 为 `.env`，将权限设为 `0600`。填好令牌 `BOT_TOKEN` 和[群号](docs/operations.md#获取群号) `CHAT_IDS`。
3. 用上面构建的镜像启动。每个令牌只运行一个实例，无需开放入站端口。

```sh
docker run -d --name qunshao --restart unless-stopped \
  --env-file .env \
  --mount type=volume,src=qunshao-state,dst=/var/lib/adbot/var \
  qunshao:local
docker logs -f qunshao
```

**默认只观察，不删消息。** 管理员在群里发 `/adstatus` 查看当前模式。确认日志里的判断符合群规后，设置 `MODE=delete` 并[重建容器](docs/operations.md#使用-docker)即可自动删帖。沿用原卷可以保留纠错和复核禁言记录。

> **复核禁言默认 30 天。** 在超级群开启 `mute` 或 `ban` 并授予限制成员权限后，默认的 `REVIEW_MODE=hold` 会先禁言待复核的普通成员。若希望管理员手动决定，选 [`REVIEW_MODE=buttons`](docs/operations.md#处置与复核)。

离线示例使用内置模型。群聊默认使用规则和近期行为判断，也能识别二维码。启用模型或 OCR 前，请先查看[许可与配置](docs/operations.md#模型与内容许可)。

## 实测效果

规则和模型联合判断时，**32 条广告中有 27 条被标出**。另有 5 条正常消息进入复核。这是 [64 条手写样例](docs/validation.md)的离线结果，不能据此推算线上误删率。

| 消息 | 建议删除 | 建议复核 | 放行 |
| --- | ---: | ---: | ---: |
| 广告 | 23 | 4 | 5 |
| 正常聊天 | 0 | 5 | 27 |

[单核离线回放](docs/performance.md)中，处理 8,000 条短消息的耗时中位数为 **120 毫秒**（i5-12600K，7 轮）。计时包含程序启动和文件读写，未计入 Telegram 网络、图片和 OCR。

[管理员命令](docs/operations.md#管理员纠错) · [图片识别](docs/media.md) · [模型训练](docs/training.md) · [模型评估](docs/evaluation.md) · [开发与验收](docs/operations.md#开发与验收)

## 许可

群哨采用 [MITNC 1.0（No Claude）](LICENSE)。第 2 条排除 Anthropic 及条款列明的关联方。再分发时请保留完整许可、版权声明和[语料署名](training/NOTICE.md)。
