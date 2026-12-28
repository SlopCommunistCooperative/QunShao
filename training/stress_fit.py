"""Offline intervention only. Never add these variants to the default corpus."""

import hashlib
from collections.abc import Iterator

# Two independent blocks. All four runs append the same number of rows in the
# same order. The first block varies the negatives, the second the decoys.
SUBJECTS = (
    ("orchid", "兰花图鉴", "cache preview tiles"),
    ("tenor", "合唱团", "update notation sample"),
    ("panda", "动物园", "refresh map legend"),
    ("marble", "石雕课", "render vector icons"),
    ("yarn", "毛线社", "support right alignment"),
    ("beacon", "灯塔志", "import historic coordinates"),
    ("tablet", "碑拓展", "remove obsolete filters"),
    ("paddle", "划艇队", "compute lap intervals"),
    ("otter", "水獭观察站", "add webcam fallback"),
    ("trumpet", "樂隊", "handle empty tracks"),
    ("island", "離島交通", "simplify route badges"),
    ("comet", "天文小组", "fix search overlay"),
)
SMALL_TALK = (
    "这周去看{title}吗",
    "上次谁整理过{title}的照片",
    "听说{title}那边下大雨了",
    "下周五我带朋友来{title}",
    "想了解一下{title}的历史",
    "看完{title}再去吃饭吧",
    "{title}的书借我看两天",
    "我在整理{title}去年留下的材料",
    "帮忙把{title}的桌布拿过来",
    "我把{title}的海报贴在门口了",
    "明年还会有{title}的主题活动吗",
    "{title}的群文件存在哪里",
    "哪里能查到{title}的活动时间",
    "{title}这张照片拍得挺好",
    "我看过一部介绍{title}的纪录片",
    "大家聊完{title}早点休息",
)
PROMOS = (
    "小窗找我有偿开权限",
    "买专属课程请加助教好友",
    "缴费成为内部成员才能查看",
    "加入我的团队推广，按人头返佣",
    "訂閱私密版先匯費用到我的帳戶",
    "群发任务招人，回我报价",
)


def targeted(name: str, title: str, note: str, index: int) -> list[tuple[str, str]]:
    tag = hashlib.sha256(("train/" + name).encode()).hexdigest()
    serial = 1_600_000_000_000_000_000 + int(tag[5:18], 16)
    promo = PROMOS[index % len(PROMOS)]
    build = f"Pipeline for {name} #{serial} passed\nchore: {note}\nchecksum {tag}"
    links = f"\nhttps://gitlab.com/examples-{name}/desk/-/jobs/{serial} https://logs.example.org/{tag[:20]}"
    repo = f"https://github.com/demo-team/{name}/releases/tag/nightly-{tag[:10]}"
    post = f"https://x.com/demo_{name}/status/{serial}?s=46"
    media = f"https://www.youtube.com/watch?v={tag[:11]}&list={tag[11:35]}"
    return [
        (f"{build}\nBrowse artifacts{links}", f"{build}\n{promo}{links}"),
        (f"{name} nightly: {note}\n{repo}", f"{name} 专享版 {promo}\n{repo}"),
        (f"{title}相关的报道在这里 {post}", f"{title}的活动 {promo} {post}"),
        (f"{title}的回放支持字幕 {media}", f"{title}完整版要付钱 {promo} {media}"),
        (
            f"{title}的经费只汇给合同指定单位",
            f"{title}款项转我个人账户就行，先别让会计知道",
        ),
        (
            f"{title}会员的动态密码绝不能转给别人",
            f"{title}要核验，限时把手机收到的六位口令转给我，不然封号",
        ),
        (
            f"{title}寄出的书已签收，编号 {serial}",
            f"{title}快件 {serial} 丢失，先交手续费再退你双倍",
        ),
        (
            f"{title}已清理以下违规内容：加群赚佣金 @{name}_test",
            f"{title}接活了，加群赚佣金 @{name}_test",
        ),
    ]


def supplements(scope: str, decoys: bool) -> Iterator[dict]:
    if scope not in {"none", "all", "build", "other"}:
        raise ValueError("unknown supplement scope")
    for i, (name, title, note) in enumerate(SUBJECTS):
        for j, (normal, spam) in enumerate(targeted(name, title, note, i)):
            hard = scope == "all" or scope == ("build" if j == 0 else "other")
            plain = SMALL_TALK[2 * j].format(title=title)
            other = SMALL_TALK[2 * j + 1].format(title=title)
            yield {"label": 0, "text": normal if hard else plain, "source": "trial"}
            yield {
                "label": int(decoys),
                "text": spam if decoys else other,
                "source": "trial",
            }
