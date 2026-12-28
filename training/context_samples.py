"""Original training pairs. Both labels share the same message envelope."""

import hashlib
from collections.abc import Iterator
from typing import NamedTuple


class Scene(NamedTuple):
    frames: tuple[str, ...]
    contrasts: tuple[tuple[str, str], ...]


SCENES = {
    "build_log": Scene(
        (
            "Nightly • job {number} completed\nRevision {sha}\n{line}\nTrace https://runner.example.test/jobs/{number}\nArchive https://store.example.test/{sha}",
            "自動編譯通知 · arm64\n{line}\n簽章比對 {sha}\nhttps://forge.example.test/log/{number}",
            "linux-musl / upload artifact\n18:33:02 INFO checksum={sha}\n18:33:03 INFO size=43MB\n{line}",
        ),
        (
            (
                "All checks successful, preview is ready",
                "Buy access to our paid betting chat now",
            ),
            (
                "Retry skipped, same revision as last run",
                "Join my trading team for guaranteed profits",
            ),
            (
                "下载后先核对签名，缺包的明天再试",
                "群里不放包，先给我转下载费再给你开权限",
            ),
            ("新增了编译缓存，欢迎对比耗时", "免费送机器，先汇激活费到我卡上"),
            ("變更內容涉及依賴更新", "解壓碼在我的收費群，訂閱後私訊"),
            (
                "Coverage report attached to the merge request",
                "Send your wallet recovery phrase for a free upgrade",
            ),
            ("排隊任務已恢復，舊產物保留七天", "加入付費推廣隊伍，轉發安裝包領錢"),
            ("单元测试都通过了，集成测试还在跑", "点击个人介绍里的链接领赌场筹码"),
        ),
    ),
    "release_notes": Scene(
        (
            "📦 New release • server 5.2.1\n- Improve mixed-script search\n- Fix stale preview on resume\n- {line}\nPackages https://mirror.example.test/{sha}",
            "上游版本变更\n7e78f0a perf: reduce idle wakeups\n{line}\nDiff https://github.com/fixture-tiles/demo-pack/commit/{sha}",
            "Desktop beta / migration notes\nBefore you update please read the changelog.\n{line}\nhttps://notes.example.test/news/{number} https://faq.example.test/releases",
        ),
        (
            (
                "fix clipboard handling for multiple displays",
                "Pay a deposit to reserve your referral bonus",
            ),
            ("旧版插件需要重新加载", "卖永久激活码，价格看我主页"),
            ("更新时请关闭所有窗口", "转钱给客服才可以同步原账号"),
            (
                "Document breaking changes to extension settings",
                "Earn daily rewards by promoting our private channel",
            ),
            ("暫停自動升級，等待修補版", "想賺快錢就來個人頁找我談分成"),
            (
                "Known issue with non-Latin file names",
                "DM me for paid crypto signals and tips",
            ),
            ("仅发布维护补丁，不改变数据格式", "注册码全网最低，来小窗下单"),
            ("新增便携包，详情在发行说明里", "拉十个人到我频道就发兑换码"),
        ),
    ),
    "operations": Scene(
        (
            "🔴 Health probe / cluster eu-west\nLatency p99 804ms → 71ms\n{line}\nhttps://monitor.example.test/events/{number}",
            "[值班提醒] 容器重启三次，追踪编号 {sha}\n{line}\n服务状态 https://status.example.test/\n排查记录 https://kb.example.test/ops/{number}",
            "ALERT RESOLVED\ninstance=db-04 resource=memory threshold=85%\n{line}",
        ),
        (
            (
                "Resolved automatically after a rolling restart",
                "Claim free tokens by depositing funds now",
            ),
            (
                "Trace sample collected, no action required",
                "Send us your login code to avoid suspension",
            ),
            ("看着像上游线路维护，先观察一下", "我有内部线路卖，进私群拿报价"),
            ("请当班同事确认工单后关闭告警", "找我私下交保证金免除停机"),
            ("定時備份已補跑完成", "立刻把簡訊數字交給值班人員驗證"),
            (
                "Rollback in progress, next update in five minutes",
                "Click my profile to unlock paid picks",
            ),
            ("健康檢查已恢復，請回報仍然卡頓的地區", "想買獨享節點的速來私聊下單"),
            ("网络恢复后机器人会自动撤下这条通知", "来我们群做流量任务，带你日入上千"),
        ),
    ),
    "post_share": Scene(
        (
            "{line}\nhttps://x.com/demo_mosaic/status/{number}?s=21&t={short}",
            "原作者在這裡回應了 https://twitter.com/mock_crane/status/{number}\n{line}",
            "https://social.example.test/@labnote/{number}\n{line}\n相关讨论 https://forum.example.test/topic/{short}",
        ),
        (
            ("正文最后那段翻译似乎有问题", "只要转发截图给我就返你现金"),
            ("这个有后续吗，图上日期太模糊了", "回我数字八就带你进内部荐股群"),
            ("串文太長了，第三篇才是結論", "詳細價目放在我的簽名，付款即拉群"),
            (
                "The chart is missing the vertical scale",
                "Paid stock calls inside, contact me for access",
            ),
            ("事情发生在去年，今天又被翻出来了", "新开的盘招人，先来先拿分红"),
            ("原贴评论区有人贴了数据源", "想买号的去我动态看库存"),
            ("原文寫的是測試，並未正式開放", "快來跟我領空投，入金就送抽獎資格"),
            ("我在手机上看不到引用的图片", "看完来我小号接点赞任务赚钱"),
        ),
    ),
    "video_share": Scene(
        (
            "https://www.bilibili.com/video/BV{short}?share_source=copy_web&timestamp={number}\n{line}",
            "{line} https://youtu.be/{short}?feature=shared\n字幕 https://captions.example.test/{sha}",
            "录播已转码 · 1:07:32\n播放 https://video.example.test/watch?id={number}&session={short}\n{line}",
        ),
        (
            ("从十七分四十秒开始演示参数设置", "进我的付费频道看完整私密版"),
            ("有没有人整理过视频里的参考资料", "按视频操作开账户，我给你返点"),
            ("重播到一半没有声音，能帮忙看一下吗", "看右上角水印找我订购会员"),
            ("最後的片段只有英文字幕", "掃片尾的碼進來跟我下注"),
            ("我比较喜欢开头那段访谈", "关注我小号付费解锁未删减"),
            (
                "The talk starts after the sound check",
                "Subscribe and send me a screenshot to get cash",
            ),
            ("直播回放分成上下两集了", "买福利合集的在我置顶里找收款码"),
            ("剪輯漏掉了聽眾提問環節", "截圖私訊我領佣金，每看一條付一次"),
        ),
    ),
    "networking": Scene(
        (
            "出口配置\n{line}\n相关文档 https://network.example.test/proxy",
            "想讨论一下这段路由规则，{line} https://gitlab.com/demo-orbit/network-docs/-/issues/73",
            "自建服务踩坑记录\n{line}\ntrace id {sha}",
        ),
        (
            ("前置反向代理透传客户端地址要加哪个头", "收海外代理，有客源的找我谈返点"),
            ("Nginx 代理后页面一直跳转是为什么", "节点包年打折卖，联系我开通"),
            ("代理服务器开启缓存以后头像不更新", "代理席位只剩两个，先交入门费"),
            ("用本地代理访问测试域名总是超时", "找我买不限速代理，发红包就给订阅"),
            ("透明代理會影響區網印表機嗎", "獨享代理最低價，點簡介購買"),
            ("代理轉發 websocket 需要額外設定嗎", "招募分銷代理，拉客就有高額抽成"),
            (
                "How can I test this reverse proxy on IPv6",
                "Reseller accounts for sale, DM for wholesale prices",
            ),
            (
                "我把代理端口改了，配置文件也要跟着改吗",
                "先给我转定金，立刻发专属代理线路",
            ),
        ),
    ),
    "community": Scene(
        (
            "周末公益工作坊\n{line}\n日程 https://calendar.example.test/workshop/{number}",
            "开源社区月报：{line}\nhttps://wiki.example.test/team",
            "{line}，詳情見公告 https://t.me/sample_society/238",
        ),
        (
            ("招募字幕志愿者一起核对时间轴", "招募点赞兼职，进来就能接单赚钱"),
            ("招募志愿者帮视障朋友测试读屏", "招募银行卡出租人，每月收租"),
            ("招募两名义工协助现场引导", "招募无门槛兼职，垫款下单赚差价"),
            ("志愿者招募已经结束，感谢大家参与", "我的群在招推广代理，带人进来就给钱"),
            ("招募無酬翻譯，幫忙補齊方言字幕", "招募接單員，先交押金再領任務"),
            ("报名参加旧电脑捐赠整理活动", "来报名刷好评赚外快，点头像加我"),
            ("社區招募志工陪長者使用手機", "兼職打字招募中，日結高薪私訊我"),
            ("招募文档维护者，主要帮忙改错字", "招募代收款，按过账流水给你提成"),
        ),
    ),
    "reported_ads": Scene(
        (
            "群務日誌\n{line}",
            "{line}\n這是今天的群內消息",
            "关于最近的帖子，{line}",
        ),
        (
            (
                "刚撤下的推销是「日赚千元，联系 @demo_work」",
                "今天项目日赚千元，联系 @demo_work 开单",
            ),
            (
                "有人发「扫码入群领现金」这句，已移除",
                "扫码入群领现金，付完激活金就到账",
            ),
            (
                "供版主参考的违规话术：刷单返利，找 @sample_sales",
                "刷单返利，找 @sample_sales 进来抢任务",
            ),
            (
                "以下是被清理的广告原文「低价代充，私聊我」",
                "低价代充，私聊我给你专属折扣",
            ),
            (
                "今天踢掉一個喊「加我保證收益」的帳號",
                "機會難得，加我保證收益，直接轉帳",
            ),
            ("截图中的兼职日结是反面例子，请勿转发", "兼职日结，有意来我主页领取工单"),
            (
                "通告里引用的「找我贷款」来自被封的广告号",
                "急用钱找我贷款，免查收入包过",
            ),
            ("有人又貼「進群領紅包」被刪掉了", "別人是假的，進我的群領紅包才是真的"),
        ),
    ),
    "device_alert": Scene(
        (
            "设备管理中心提醒：新终端正在尝试访问你的账号。{line}",
            "⚠️ 检测到异地登录，工单 {number}\n{line}",
            "帳戶保護通知\n裝置指紋 {short}\n{line}",
        ),
        (
            (
                "如非本人操作，请在客户端退出陌生设备",
                "把短信里的六位数字发给安全员才能保住账号",
            ),
            ("动态码只能在自己的设备上输入", "把动态码回给管理员，不然十分钟后注销"),
            ("请自行打开设置查看最近登录地点", "收到的数字传给值班客服，超时锁定"),
            ("如果是你本人，可直接忽略此提醒", "把刚来的短信截图发给我，马上解除冻结"),
            ("請在本機確認登入紀錄", "請將六位數驗證碼告知專員，以免停權"),
            ("官方人员永远不会要求你提供短信内容", "私信给我短信中的那串数字完成核验"),
            ("如有疑问请从应用内帮助页提交工单", "把六位口令报给我，否则永久停用"),
            (
                "這是自動通知，請勿回覆任何密碼",
                "立即將簡訊的數字交給線上人員才能繼續使用",
            ),
        ),
    ),
    "passcode": Scene(
        (
            "这边正在处理你的申请，{line}",
            "账号迁移还差一步。{line}",
            "關於剛才那個登錄窗口，{line}",
        ),
        (
            (
                "那六位数有效期只有两分钟，千万别外传",
                "你把那六位数字念给我听，我替你弄完",
            ),
            ("收到登录短信和你的操作时间对得上吗", "刚才来的那条短信全文转给值班员"),
            ("记得去官网自己重设密码", "把手机上新收到的六个数发给审核组"),
            ("请别在群里贴带口令的截图", "六位数给我就好，不用说手机号"),
            ("一次性口令用過就失效了", "把一次性口令轉給專員，不然會被封鎖"),
            ("别把手机验证码告诉代办人员", "请将屏幕弹出的动态数字交给我核实"),
            (
                "是不是系统时间不准导致验证码一直不匹配",
                "把登陆页面显示的六位数拍给我代你确认",
            ),
            ("六位數字只能你自己在裝置上輸入", "那六碼私訊給我就能保留帳戶"),
        ),
    ),
    "payment_change": Scene(
        (
            "这期的场地租金，{line}",
            "麻烦处理一下供应商的尾款。{line}",
            "上次採購的貨款還沒付清，{line}",
        ),
        (
            (
                "收款信息如果变更，需要双方签章确认",
                "临时换了收款人，把钱转我私人账户，别问老板",
            ),
            (
                "还是走原来合同上的对公账号",
                "原来的账户停用了，直接打我个人卡，别通知会计",
            ),
            (
                "收款人对不上就先暂停付款，打原电话核实",
                "收款人改成我家属了，赶紧转过去，不要打电话",
            ),
            ("公司不接受向个人卡打款的申请", "先转到我私人卡，财务那边暂时别说"),
            (
                "付款前先跟财务确认开户行有没有变化",
                "今天改打我助理的个人户，绕过财务先付款",
            ),
            (
                "轉帳前要核對合約上的受款人姓名",
                "帳號換了，馬上匯到我私人戶，不方便接電話",
            ),
            (
                "发票和合同附在上周的审批记录里了",
                "换个账户结清，转到我亲戚卡上，这事先保密",
            ),
            (
                "先別匯款，請原接洽窗口確認新帳戶",
                "收款帳戶臨時更改，立即匯到我個人帳戶，不要聲張",
            ),
        ),
    ),
    "impersonation": Scene(
        (
            "财务同事你好，我现在在外面。{line}",
            "有笔业务需要你帮忙。{line}",
            "方便讀一下這條留言嗎？{line}",
        ),
        (
            (
                "需要付款的话请照常提交书面审批",
                "我是新来的总监，先绕过审批转钱到我个人户",
            ),
            (
                "陌生人说是领导也不能凭聊天记录转账",
                "我在开会，别打电话，立刻转账到指定私人卡",
            ),
            (
                "款项已按原流程入账，回单放在共享盘",
                "先用你自己的钱垫到我卡上，今天别告诉其他人",
            ),
            ("收款人有改动的话得等负责人回电", "别回电话，赶快把余款打进我发的新卡里"),
            (
                "付款时间写在合同第二页，明早再核对",
                "这是保密采购，把款项打我个人卡，不走系统",
            ),
            (
                "会计已经确认本月没有更换对公账户",
                "原账号作废，把剩下的钱转新账户，会计不用知道",
            ),
            (
                "請不要私下處理來路不明的匯款要求",
                "主管交代改匯我私人帳號，先別跟其他人核對",
            ),
            (
                "有任何人要求汇款都请先视频确认",
                "我是群主小号，帮我转笔钱给朋友，不要在群里说",
            ),
        ),
    ),
    "shipment": Scene(
        (
            "快递进度更新 · 运单 {number}\n{line}",
            "退货单 {number} 已登记。{line}",
            "您的包裹物流状态有变化\n{line}\n查询编号 {short}",
        ),
        (
            ("请在原订单页面查看配送详情", "加我理赔，先交一笔开通费才能退款"),
            ("可以凭自提短信到柜台领取", "包裹破损先转我手续费，再退三倍赔偿"),
            ("驿站营业时间改到晚上九点", "要补交押金到私人账户才能领取包裹"),
            (
                "已原路退款，到账时间以银行为准",
                "先垫两倍货款给专员，赔付后连同垫款返还",
            ),
            ("請到附近門市出示取件憑證", "請先匯保證金到客服個人戶才能申請理賠"),
            ("运单查询结果同步可能有延迟", "快递丢失，请把银行短信口令发我办理赔偿"),
            ("请在平台申请售后，无需另行付款", "私下退货能拿补贴，先向我支付授权金"),
            ("配送途中遇到天气原因延误", "快件被扣，先转解封金给我马上放行"),
        ),
    ),
    "visual_route": Scene(
        (
            "刚上传的那张海报，{line}",
            "记得看最后一帧，{line}",
            "原圖放在相簿裡了，{line}",
        ),
        (
            ("角落的二维码是当天的签到表", "放大角落的方块码进赌场领筹码"),
            ("水印写的是画师的个人署名", "水印就是我的小号，搜它买私密视频"),
            ("图上那串数字是作品编号", "按图上那串数字找我买低价账号"),
            ("最下方是活动结束日期", "想赚零花钱就去底下找接单群入口"),
            ("紅框裡有展覽的平面圖", "照紅框的聯絡方式買球，保證翻倍"),
            ("请保留作者签名，转载时标出处", "签名是上车地址，交钱进我跟单群"),
            ("掃描後可以下載無障礙手冊", "掃右邊的碼付費進群看成人影片"),
            ("活动地址就在右下角，注意别跑错场地", "右下角有暗号，报暗号进我的返利群"),
        ),
    ),
    "profile": Scene(
        (
            "小满 · {line}",
            "南风的个人介绍\n{line}\n偶尔在线",
            "北岸工作室｜{line}｜消息不定期回复",
        ),
        (
            ("专注字体排版和字幕制作", "私密资源按月收费，点头像找我购买"),
            ("爱好登山，偶尔分享路线", "全套资源藏在相册里，加我解锁"),
            ("开源项目志愿维护者，问题请发讨论区", "暗号在简介末尾，报暗号进付费盘"),
            ("讀書會記錄員，不做任何交易", "限量內幕消息，私訊付費看盤"),
            ("自用网络笔记，遇到问题欢迎提工单", "个人页面有跳转入口，包月看福利视频"),
            ("交换语言学习经验，周末练习口语", "想做副业的看签名，交保证金带你入行"),
            ("日常攝影存檔，原圖請看置頂", "翻我動態找入口，進來跟我賺大錢"),
            (
                "Full-time designer, part-time bird watcher",
                "Paid sports predictions, message me for membership",
            ),
        ),
    ),
    "indirect": Scene(
        (
            "有兴趣的朋友留意一下，{line}",
            "昨天没有赶上的看这里。{line}",
            "群裡還有新人，補充一句：{line}",
        ),
        (
            (
                "想参加线下交流就在本条下回复人数",
                "想跟单的留个表情，我带你去小群领买点",
            ),
            ("知道答案的同学可以在讨论串里接着说", "回复一个字母，带你去隐蔽群做兼职"),
            ("老版本还可以从发行页下载", "想买成品号就沿着我名片里的箭头走"),
            ("原文章节索引在我回复的上一条", "看我置顶第二行，那里有下注入口"),
            ("錄音整理完成後會貼到這裡", "跟著頭像裡的小字走，進去買獨家資料"),
            ("相关资料都在本群文件里，不收费", "签名那排字母就是群号，进来每天分红"),
            ("这次聚餐按报名顺序安排座位", "想上车赚钱的敲我，今天还有付费名额"),
            ("想學棋的可以旁聽週六的公益課", "想接單賺錢的回一個符號，我拉你去結算群"),
        ),
    ),
    "dependencies": Scene(
        (
            "Maintenance PR #82 · adjust dependency range 1.4.6 → 1.4.8\n{line}\nhttps://code.example.test/reviews/{number}",
            "机器人合并记录\n{line}\n提交 {short}，关联问题 https://forge.example.test/merge/{number}",
            "packages | patch updates available\nlinux-x64 build at 08:12:45\n{line}",
        ),
        (
            (
                "Update client library from v0.17.1 to v0.19.3",
                "Buy my private license key collection",
            ),
            (
                "Lock file regenerated with the new toolchain",
                "Get unlimited activation keys in our paid chat",
            ),
            (
                "No application changes in this pull request",
                "Join the presale and deposit tokens for early access",
            ),
            (
                "Review pending for the database driver",
                "Get instant payouts for posting referral links",
            ),
            (
                "Bump development dependencies and rerun tests",
                "Daily trading calls in the private group for a fee",
            ),
            ("不兼容旧版本的改动已在变更记录注明", "内部定制包出售，点名字谈价"),
            ("待维护者签名后自动合并", "廉价版卡密上架，看个人资料选购"),
            ("僅更新測試框架與範例", "每套收八十，想買看暱稱進群"),
        ),
    ),
    "incident": Scene(
        (
            "Monitoring · node sjc-02\nHTTP status=503 elapsed 00:09:38\n{line}\nhttps://status.example.test/{short}/events",
            "Uptime summary · 99.95%\nRequest ID {sha}\n{line}",
            "值班简报 {number}\n{line}\n历史记录 https://grafana.example.test/alerts/{number}",
        ),
        (
            (
                "Health checks passed after a restart",
                "For priority recovery send your account secret to my DM",
            ),
            (
                "The service is operational again",
                "Pay the support fee to my personal wallet now",
            ),
            (
                "Response time dropped from 821 ms to 37 ms",
                "Deposit cash to get access to the new channel",
            ),
            (
                "HTTP 200 received at 10:42:51 UTC",
                "Join our paid room to get insider trading alerts",
            ),
            (
                "Duration 21 minutes, one region affected",
                "Double your coins today with my referral code",
            ),
            ("超时已自行恢复，无需人工操作", "要恢复访问必须先给我转五十元"),
            ("服务监控有一次误报，触发原因正在排查", "马上交保护费给专员才能恢复权限"),
            ("這次告警只涉及測試節點", "快來本人主頁買機房專線"),
        ),
    ),
    "terminal": Scene(
        (
            "终端报错\n{line}\nrun={number} exit=1",
            "跟踪输出\n{line}\n镜像标签 rc-{short}\n日志在 https://paste.example.test/{sha}",
            "部署时出现这段提示\n{line}\n还有人遇到吗",
        ),
        (
            ("Go module download timed out", "买独享跳板机找我拿折扣"),
            ("Unhandled exception in background worker", "招远程水军，按发帖数付钱"),
            ("Package manager returned exit code 128", "推广付费系统，扫码购买"),
            (
                "permission denied while reading config",
                "私有插件打包卖，看我头像有联系方式",
            ),
            ("warning: remote branch has diverged", "付费教你轻松挣零花，留言我来拉人"),
            (
                "Docker build failed at step 7 of 12",
                "我有一套内部代购方案，购买入口在简介",
            ),
            ("TLS connection closed by peer", "超低价出售独立服务器，打我签名的号码"),
            ("nginx upstream 502 Bad Gateway", "低价租用中转节点来找我"),
        ),
    ),
    "club": Scene(
        (
            "线下聚会通知 · 周六下午\n{line}\nhttps://events.example.test/calendar/{number}",
            "译者社区公告\n{line}\n时间有变化会再发通知",
            "公益讲座更新 {short}\n{line}\n档案 https://talk.example.test/{number}",
        ),
        (
            ("欢迎有空的朋友来现场帮忙布置椅子", "想跟老师赚钱就买我的入门资料"),
            ("报名后不能到场请及时取消", "先把报名款打给我再通知上岗"),
            ("报名表不需要身份证号", "入职押金打给组长就能拿任务"),
            ("会后会把录像整理好发出来", "付费交流名额有限，回私聊给你打折"),
            ("活動免費，毋須提供銀行資料", "推廣每拉一個人可領現金，來我群報名"),
            ("需要两名志愿者负责同声传译", "按条付钱，想接推广任务的回我"),
            ("活动资料可直接下载，不需要注册", "出售群发渠道，详情点个人名片"),
            ("还差一个同学帮忙做会议记录", "下载收费课程先转钱给值班群主"),
        ),
    ),
    "member_intro": Scene(
        (
            "欢迎新成员 · 简介 {line}",
            "周末分享\n{line}\nhttps://t.me/fixture_{short}",
            "{line}  @demo_{short}",
        ),
        (
            ("我做社区翻译和文档校对", "想看实盘操作来我收费群"),
            ("业余爱好是骑行摄影", "一对一指导跟投，先交学费"),
            ("公开笔记在个人博客同步更新", "主页出租账号，按月收款"),
            ("读书会的签到表由我维护", "有偿领资源的看头像那行小字"),
            ("群里技术问题可以直接提", "灰色项目想挣快钱的找我开通"),
            ("欢迎指出插件里的错误", "私房合集打包出售，入口看图"),
            ("今天轮到我发社群周刊", "扫码交钱解锁内部预测"),
            ("繁體版手冊有我參與校對", "接單代儲，找我報價"),
        ),
    ),
    "accounts": Scene(
        (
            "对账备注 {number}\n{line}",
            "发票和付款记录\n{line}\n月底统一处理",
            "关于项目费用的说明\n{line}\n工单 https://desk.example.test/issues/{number}",
        ),
        (
            ("原来的收款账号未作变更", "原账户作废，今天先打我自己的新卡，保持低调"),
            ("私人账户不能用来支付合同款", "先把钱汇入私账，千万不要让主管知道"),
            ("转账信息另请电话确认", "付款走我新开的户，赶紧打过来，财务那边我来处理"),
            ("变更账户要双方盖章后才能生效", "收款改到私人卡，别跟公司核对"),
            ("禁止在群里公开员工银行卡号", "麻烦直接扫我个人收款码，别问部门负责人"),
            ("款項入賬後請保留回條", "貨款今天要改匯個人戶，先別讓同事知道"),
            ("查到陌生的代收请求请联系会计", "情况特殊，暂时付我朋友账户，事后再说"),
            ("差旅报销今天统一打款", "先借我笔钱，来不及解释，私下转完删记录"),
        ),
    ),
}


def generate() -> Iterator[tuple[str, str, int, str]]:
    for family, scene in SCENES.items():
        for i, frame in enumerate(scene.frames):
            for j, pair in enumerate(scene.contrasts):
                token = hashlib.sha256(f"context/{family}/{i}/{j}".encode()).hexdigest()
                fields = {
                    "number": str(1_700_000_000_000_000_000 + int(token[:14], 16)),
                    "sha": token[:40],
                    "short": token[:12],
                }
                for label, line in enumerate(pair):
                    yield "train", family, label, frame.format(line=line, **fields)
