# 群哨的中文群广告治理设计

## 使用方式和边界

同一份 Go 二进制离线回放和长轮询。运营者先看理由，按群允许列表开启，逐级开放删除、禁言和封禁。评估目标是区分误判、误删与误封。重启清空短期行为证据，降低陈旧状态导致的误罚。

```go
decision := engine.Judge(event)
if decision.Action != Allow { audit(decision) }
if enabled { enforce(decision) }
```

这是调用草图。接入层把消息转换为群、消息号、发送身份、文本、实体目标、资料与图片结果。以群和发送者为键，限时保存消息片段。更新覆盖同一消息。策略返回动作和可读原因，执行层限制最高权限并复核身份。模型通过单个评分函数隔离训练细节。图片识别只提取信息，不能调用处罚接口。

## 方案选择

|候选|误封保护|低资源|API 可行性|验证成本|
|---|---|---|---|---|
|A 顺序处理|编辑替换，独立复犯|无外部队列，慢图会阻塞|处理已收到的更新|可顺序重放|
|B 异步补充图片|依赖版本检查|队列、过期管理|迟到结果可能对应已编辑消息|需额外模拟乱序|

选 A。采纳 B 按事件号记录纠错的方式。两者都将单独的模型高分与强制处罚分开。图片限时处理，适用于小群。Telegram 已送达本机但尚未处理的编辑，或检查后才发生的变更，无法与删除组成事务。两个独立草图由同一模型生成，无异族模型交叉裁决，由主会话核对。验证从真实模型分数、离线重放和模拟 HTTP 开始。

## 攻击场景与依据

|场景与资料|本项目的处理|
|---|---|
|[北京警方的兼职刷单预警](https://www.bj148.org/ztk/2025nzt/fazxd/sqfzjn/202507/t20250729_1676138.html)描述小额返佣、同伙晒收益和后续转账引导|把高收益、任务、拉群话术与目标组合。两分钟内不同账号推同一目标会增加复核证据。无法判断转账记录真实性。|
|[Bitdefender 对 Telegram 假验证二维码的分析](https://www.bitdefender.com/en-us/blog/hotforsecurity/telegram-qr-code-scam-account-takeover)提示伪装成验证操作的授权诱导|提取二维码文本、登录深链、按钮和隐藏 URL，结合凭证请求、风险通知等判断。普通二维码只复核，不打开目标。|
|[Sliverkiss/telegram-antispam](https://github.com/Sliverkiss/telegram-antispam) 将简介、签名和复核结合；[Telegram-No-Linking-Bot](https://github.com/yesanqian/Telegram-No-Linking-Bot) 重点处理链接与频道|昵称带广告但只发贴纸也查资料。资料缺失不推定违规。普通文档链接、个人博客或转发来源单独出现时不能作为封禁依据。|
|伪客服索取验证码、钱包助记词，转发推广频道，先发正常消息再编辑|识别凭证诱导，从更新里提取可见转发者、按钮文字及链接，重判编辑。识别的是可疑话术，无法核实账号所有权或还原外部页面。|

这些来源用于梳理风险场景，不提供发生频率或实群准确率。未抓取群历史或导入其他机器人的用户黑名单。

## Telegram 边界

- [Update](https://core.telegram.org/bots/api#update) 订阅 `message`、`edited_message` 和 `callback_query`。同批相同群号与消息号取最后一版。只处理时间不早于本机 120 秒、也不超前 30 秒的消息或编辑。无通用群历史回读，未见的编辑、私聊和离线积压可能遗漏。
- [Message](https://core.telegram.org/bots/api#message) 中的 `sender_chat` 优先于兼容用的 `from`。不处罚匿名群管理身份，不对频道所有者调用封禁接口。跳过关联频道自动转发、普通机器人账号和非群聊。检查文本、说明、贴纸、照片和文件，未做视频逐帧、语音转写、头像识别或成员入群扫描。
- [MessageEntity](https://core.telegram.org/bots/api#messageentity) 的偏移以 UTF-16 单元计。`text_link` 直接取目标，提取 [InlineKeyboardButton](https://core.telegram.org/bots/api#inlinekeyboardbutton) 的 URL、登录或 Web App 地址。可见昵称取自当前消息，不支持历史昵称追溯。
- [getChat](https://core.telegram.org/bots/api#getchat) 可能无法访问用户私聊资料。[ChatFullInfo](https://core.telegram.org/bots/api#chatfullinfo) 的简介为可选值。按群和发送者缓存，成功 10 分钟，失败 1 分钟，最多 1,024 项。缓存期间资料变化有延迟。没有跨群用户画像。
- 执行前用 [getChatMember](https://core.telegram.org/bots/api#getchatmember) 检查机器人的删除权限，用户必须明确是普通成员。查询失败、群主、管理员、已退出者均跳过。已限制者仅允许处理同一条消息的复核禁言，见下节。频道只核验机器人权限。普通群只尝试删除，升级动作限超级群。Telegram 还会限制[删除时效](https://core.telegram.org/bots/api#deletemessage)和[禁言期限](https://core.telegram.org/bots/api#restrictchatmember)。
- 更新按序处理，下一轮以偏移量确认。只在删除成功后计分。接口调用没有跨请求事务，权限或消息在请求之间仍可能变化。进程异常退出后末批可能重放，先前已删除的消息再次删除失败不会记分。程序不恢复被删内容。

## 人工复核

选择群内回复卡，管理员能直接查看原消息。代价是全群可见，且机器人需要发言权限。[sendMessage](https://core.telegram.org/bots/api#sendmessage) 指定原消息、同一话题和严格回复，不重复发布用户内容。原文已删除导致发卡失败时，不启动临时禁言。每群最多 16 张短期卡片、512 条挂起记录，同一发送者限一条。

1. 仅 `review` 进入[复核流程](../internal/bot/review.go)。默认 `hold`。观察模式或关闭复核时只记日志。发卡后重新核验普通成员身份与权限，允许禁言时自动挂起 30 天。期限可选 1 至 365 天，避免触发 [restrictChatMember](https://core.telegram.org/bots/api#restrictchatmember) 的永久限制语义。
2. [CallbackQuery](https://core.telegram.org/bots/api#callbackquery) 携带的动作可被伪造。只接受本机器人发送且可访问的本群卡片，用群号和卡片号找服务端记录。按钮只传动作名。检查有效期、同批更新、可见原消息版本、操作者、机器人和目标当前身份。短期卡片还要求近期记录仍为复核。对拒绝、成功和失败均尝试 [answerCallbackQuery](https://core.telegram.org/bots/api#answercallbackquery)。
3. 提前解除要求有本次禁言记录，目标仍在群、仍受限、不能发送消息且 `until_date` 与本地未到期时间一致。还要求管理员与机器人有相应权限。Bot API 的 [ChatMemberRestricted](https://core.telegram.org/bots/api#chatmemberrestricted) 没有执行者字段，不能区分另一个管理员恰好设置相同期限和状态的情况。权限查询和实际操作之间也存在时间差。
4. 确认广告只尝试删除这一条，不计复犯。按首次发送时间判断，达到 [48 小时](https://core.telegram.org/bots/api#deletemessage) 时仅保存标签并提示手动删除。其他删帖失败可以重试。处罚已完成但纠错保存失败时提示人工补标。移除复核记录后用 [editMessageText](https://core.telegram.org/bots/api#editmessagetext) 去掉按钮。
5. 编辑使旧判断失效。仍需复核时换卡，沿用仍匹配的期限。其他情况只保留本次解禁入口，放行不写旧标签。若编辑后明确违规可删除，不再叠加处罚。到期不默认定性，由 Telegram 按原期限解除禁言。

### 挂起恢复

[挂起索引](../internal/bot/holds.go)按机器人和群号拆分，包含原消息、卡片、发送者编号、时间及纠错指纹。每次变更写入私有临时文件后原子替换。写入失败不发起禁言。Telegram 明确拒绝时撤销挂起记录，响应丢失时保留放行入口，实际解禁仍须核对当前限制。网络调用和本地文件之间没有事务保证，磁盘故障或停机跨过编辑通知时应人工核实。

恢复只对仍启用复核和禁言的群生效。挂起期限与禁言一致，不依赖短期行为记录。未禁言的卡片只驻内存，最长十分钟。每轮清理过期卡片的网络调用合计最多等待三秒，界面可能残留失效按钮。

## 判定过程

[guard](../internal/guard/guard.go) 按群维护短期记录。每个账号最多拼接 60 秒内最近 3 个短片段，比较第一个可识别的联系目标。跨账号判断只覆盖 120 秒内的相同目标。识别不了分散到不同落地页或私聊完成的协作。反诈警告、讨论和求证有保护规则，攻击者也可能利用这类短语绕过检测。

单独模型得分达到 0.90 可进入复核。推广主题、诱导动作、目标同时出现且模型达到 0.93 才能走该组合的删帖分支。两个账号推同一目标且有相关推广证据时，模型 0.85 可作为辅助条件。明确风险话术与目标或诱导动作组合也可独立命中。日志分数是正文、资料及命中分段的最高分，未启用模型时为 0，不表示判定置信度。

## 模型选择

[中文垃圾过滤的多级片段研究](https://cips-cl.org/static/anthology/CCL-2014/CCL-14-098.pdf)提供了字符片段与线性模型的比较思路。本项目选择二值字符 1 至 3 元特征和逻辑回归，便于直接导出稀疏权重，避免分词依赖。朴素贝叶斯适合作为简单基线，相邻片段重叠会重复贡献证据。线性 SVM 需另行解释决策距离。Transformer 需要更多运行时和模型资源。本仓库只实测所交付模型，没有算法间性能排名。

[UCI](https://archive.ics.uci.edu/dataset/228/sms+spam+collection) 有带标签的英文短信，[Tatoeba](https://tatoeba.org/en/downloads) 有可署名使用的普通话例句。中文推广正例以合成为主。检索到的 [Matters 中文语料](https://huggingface.co/datasets/thematters/matters-spam) 标注了非商业与禁止演绎条款，未纳入。来源与处理见[数据清单](../training/NOTICE.md)。
