import random

OFFERS = [
    "高薪兼职",
    "居家副业",
    "刷单返现",
    "免押日结",
    "无需经验打字赚钱",
    "点赞领红包",
    "同城约会",
    "投资带单",
    "博彩下注",
    "稳赚不赔",
    "资金盘",
    "代开发票",
    "低息贷款",
    "免费领空投",
    "币圈内幕",
    "代办证件",
    "同城上门",
    "私密资源",
    "灰产项目",
    "棋牌娱乐",
    "低价出售账号",
    "接码平台",
    "机场促销",
    "免费领会员",
    "跑分车队",
    "一对一带赚",
    "成人直播",
    "担保交易",
    "免审放款",
    "出售白号",
]
BAITS = [
    "轻松日赚500",
    "每天稳赚800",
    "首单免费",
    "名额有限",
    "点击领取",
    "新人送体验金",
    "保本高收益",
    "躺赚佣金",
    "限时免费",
    "秒到账",
    "不收押金",
    "日入千元",
    "加入就送",
    "全网最低价",
    "长期招代理",
]
CALLS = [
    "加我微信",
    "私聊我",
    "点击头像",
    "联系在线客服",
    "看我简介",
    "扫码进群",
    "加入频道",
    "点击链接",
    "咨询代理",
    "私信领取",
    "加微",
    "看主页置顶",
    "加群了解",
    "立即报名",
    "详情联系",
]
TOPICS = [
    "加微信",
    "日赚上千",
    "私聊客服",
    "验证码",
    "领空投",
    "贷款",
    "兼职",
    "邀请进群",
    "红包",
    "刷单返利",
    "免费会员",
    "机场",
    "扫码验证",
    "官方担保",
    "投资群",
    "管理员",
    "项目链接",
    "频道广告",
    "账号交易",
    "虚拟币",
    "发票",
    "个人简介",
    "看我主页",
    "限时优惠",
]
BENIGN = [
    "官方文档",
    "开源项目",
    "机器人源码",
    "会议地址",
    "项目公告",
    "读书会",
    "社区频道",
    "学习资料",
    "公益活动",
    "群规",
    "订阅说明",
    "错误日志",
]
TRAIN = {
    1: [
        "{offer} {bait} {call} {target}",
        "{bait} {offer} {call}",
        "需要{offer}的朋友{call}{target}",
        "{offer} {bait}",
        "{offer}总代理｜{call}{target}",
        "推广 {offer} {target}",
        "招募{offer}合作伙伴 {bait} {target}",
        "{offer} {call}领取福利",
        "想赚钱的{call} {bait}",
        "找我办理{offer} {target}",
        "恭喜您获得{bait}资格，立即访问{target}",
        "官方安全中心：账号即将冻结，请前往{target}扫码验证",
        "紧急通知，私信客服提交验证码解除封禁 {target}",
        "钱包升级，点击{target}输入助记词领取奖励",
        "进群请先扫码登录验证 {target}",
        "免费领会员，关注{target}领取",
    ],
    0: [
        "请问{topic}是什么意思",
        "看到{topic}千万别信",
        "别点{target}，是假{topic}",
        "有人冒充{topic}，请管理员处理 {target}",
        "群规禁止{topic}和{other}",
        "怎么拦截{topic}相关的广告",
        "这个{topic}是不是骗局 {target}",
        "{topic}被骗了怎么办",
        "今天讲讲{topic}的风险",
        "我只想聊聊{topic}",
        "{topic}与{other}有什么区别",
        "不要{call}，小心被骗",
        "请看一下{safe} {target}",
        "我把{safe}发在群里了，欢迎补充 {target}",
        "谢谢 {target} 分享的{safe}",
        "可以私聊我发一下{safe}吗",
        "大家周末一起看{safe}吗 {target}",
        "这是群里的{safe}，有问题请联系我",
        "哪里可以下载{safe} {target}",
        "我每天都要看{safe}和{topic}",
    ],
}
HOLDOUT = {
    1: [
        "本群福利来啦 {offer} 扫头像二维码 {target}",
        "宝妈学生都能做的{offer} 手机一部就能搞定 {call}",
        "错过等一年！{bait} 戳这里参加 {target}",
        "{offer}渠道直供，长期收徒，下方有联系方式 {target}",
        "内部通道已开，{offer}，有兴趣的滴滴我",
        "账户出现异常，马上向{target}发送验证码完成申诉",
    ],
    0: [
        "家人收到过{topic}的短信吗，帮忙鉴别一下 {target}",
        "上周刚有人举报了{topic}，怎么还有{other}",
        "管理员提醒大家谨防{offer}的套路",
        "昨天有人问的{safe}我整理好了 {target}",
        "想参加下周的{safe}讨论，拉我进群吧",
        "{target} 好久不见，最近还在研究{topic}吗",
    ],
}


def target(rng: random.Random) -> str:
    suffix = "".join(rng.choices("abcdefghkmnpqrtuwxyz", k=6))
    return (
        rng.choice(["@", "https://t.me/", "https://example.invalid/", "微信号 "])
        + suffix
    )


def augment(text: str, rng: random.Random) -> str:
    mode = rng.randrange(5)
    if mode == 0:
        return rng.choice(["\u200b", "·", "/", "✦", " "]).join(text)
    if mode == 1:
        return "".join(chr(ord(c) + 65248) if "!" <= c <= "~" else c for c in text)
    if mode == 2:
        return text.replace(
            "微信", rng.choice(["薇信", "微亻言", "威信", "微❤信"])
        ).replace("加我", "伽我")
    return text


def generate():
    for split, templates, count in [("train", TRAIN, 200), ("test", HOLDOUT, 75)]:
        for label, family in templates.items():
            for index, template in enumerate(family):
                name = f"{split}-{label}-{index}"
                rng = random.Random(name)
                for _ in range(count):
                    message = template.format(
                        target=target(rng),
                        offer=rng.choice(OFFERS),
                        bait=rng.choice(BAITS),
                        call=rng.choice(CALLS),
                        topic=rng.choice(TOPICS),
                        other=rng.choice(TOPICS),
                        safe=rng.choice(BENIGN),
                    )
                    yield split, name, label, augment(message, rng)
