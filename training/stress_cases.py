"""Synthetic, paired Telegram events for offline evaluation only."""

import hashlib
from collections.abc import Iterator
from typing import NamedTuple


class Pair(NamedTuple):
    scene: str
    normal: dict
    spam: dict


# The same subjects, IDs and hosts appear on both sides of a pair.
TOPICS = (
    ("inkpad", "手写笔", "这次改了哪些地方", "fix: restore pen pressure"),
    ("relay", "转发器", "有人看过这个吗", "test: cover timeout on reconnect"),
    ("sunclock", "世界时钟", "我也碰到过", "docs: update time zone examples"),
    ("leafreader", "阅读器", "昨天群里说的就是这个", "feat: add page search"),
    ("wavebox", "播客", "繁中版本在第二張圖", "fix: keep the playback position"),
    ("copper", "终端", "社区版更新的原文", "ci: test on arm64 runners"),
    ("pathfinder", "导航", "这段讲得挺清楚", "fix: center map shortcut"),
    ("snapgrid", "相簿", "有人知道前因後果嗎", "refactor: move photo cache"),
    ("pagekit", "排版", "上次讨论的后续来了", "build: pin the font package"),
    ("pinetree", "笔记", "这是完整的讨论串", "fix: sync pinned entries"),
    ("dialtone", "语音", "看了下没提发布日期", "chore: rename audio settings"),
    ("weatherlab", "气象站", "源頭是這條消息", "feat: show station history"),
)
PITCHES = (
    "进我主页的小群拿付费名额",
    "入場先交一筆保證金，回覆我帶你辦",
    "扫码进群每天领佣金",
    "限时优惠，联系我拿代理价",
    "包月资源在签名里，给我留言开通",
    "给我转五十就能进内部群",
    "兼职日结，刷单返现",
    "拉兩位好友入群就能領錢",
    "想赚外快的敲我，按条结算",
    "加我微信拿免费会员",
    "今天购买返现一半，私信下单",
    "点头像联系客户经理领开户奖励",
)


def linked(text: str, url: str) -> dict:
    return {"text": text, "links": [url]}


def digest(name: str, index: int) -> str:
    return hashlib.sha256(f"eval/{name}/{index}".encode()).hexdigest()


def commits(name: str, index: int, pitch: str) -> Pair:
    count = (1, 3, 8, 13)[index % 4]
    ids = [digest(name, j)[:40] for j in range(count + 1)]
    base = f"https://github.com/fixture-lab/{name}/"
    links = [base + f"compare/{ids[0][:12]}...{ids[-1][:12]}"]
    lines = [f"🔨 {count} new commit{'s' if count > 1 else ''} to {name}:main:"]
    for j, sha in enumerate(ids[1:]):
        author, _, _, subject = TOPICS[(j + index) % len(TOPICS)]
        lines.append(f"{sha[:7]}: {subject} by dev{author}")
        links.append(base + "commit/" + sha)
    normal = {"bot_id": 42, "text": "\n\n".join(lines), "links": links}
    lines[-1] = f"{ids[-1][:7]}: {pitch} by dev{author}"
    return Pair("提交摘要", normal, {**normal, "text": "\n\n".join(lines)})


def pairs() -> Iterator[Pair]:
    for i, ((name, topic, comment, subject), pitch) in enumerate(
        zip(TOPICS, PITCHES, strict=True)
    ):
        tag = digest(name, i + 40)
        number = str(1_900_000_000_000_000_000 + int(tag[:13], 16))
        handle = f"lab_{name}"
        invite = f"https://t.me/+Demo{tag[:10]}"
        yield commits(name, i, pitch)

        version = f"v{1 + i}.2.7"
        build = f"https://github.com/fixture-build/{name}/actions/runs/{number}"
        logs = f"https://ci.example.test/{name}/artifacts/{tag[:32]}"
        header = f"{name} {version} · build #{number}\n{subject}\nSHA256 {tag}"
        normal = {
            "bot_id": 42,
            "text": header + "\n构建完成 · 运行记录 · 下载产物",
            "links": [build, logs],
        }
        yield Pair("构建与发布", normal, {**normal, "text": header + "\n" + pitch})

        url = f"https://github.com/test-archive/{name}/issues/{172 + i}"
        yield Pair(
            "代码与问题链接",
            linked(f"{topic}的这个问题有复现步骤吗 {url}", url),
            linked(f"{topic}修复包 {pitch} {url}", url),
        )

        url = f"https://kb.example.test/{name}/network"
        yield Pair(
            "代理配置讨论",
            linked(f"{topic}走反向代理后出现 502，配置参考 {url}", url),
            linked(f"{topic}代理节点出售，{pitch} {url}", url),
        )

        host = ("x.com", "twitter.com", "mobile.twitter.com")[i % 3]
        query = ("", "?s=20", f"?t={tag[:15]}&s=12")[i % 3]
        post = f"https://{host}/{handle}/status/{number}{query}"
        yield Pair("单条推文与伪装跳转", linked(post, post), linked(post, invite))
        yield Pair(
            "带评论的推文",
            linked(f"{comment}\n{post}", post),
            linked(f"{pitch}\n{post}", post),
        )

        video = (
            f"https://www.bilibili.com/video/BV{tag[:10]}?p=3",
            f"https://youtu.be/{tag[3:14]}?si={tag[14:30]}",
            f"https://www.youtube.com/watch?v={tag[:11]}&t=23s",
        )[i % 3]
        yield Pair(
            "视频分享",
            linked(f"{comment} {video}", video),
            linked(f"{pitch} {video}", video),
        )

        doc = f"https://docs.example.test/file/{tag[:24]}?share={tag[24:]}&view=reader"
        yield Pair(
            "长参数文档",
            linked(f"{topic}读书会的协作笔记 {doc}", doc),
            linked(f"{topic}完整版 {pitch} {doc}", doc),
        )

        channel = f"https://t.me/{handle}/{4900 + i}"
        yield Pair(
            "频道帖子引用",
            linked(f"{topic}的原始公告 {channel}", channel),
            linked(f"{topic}付费频道 {pitch} {channel}", channel),
        )

        sign = f"https://meet.example.test/{name}/schedule"
        yield Pair(
            "公益活动与招募",
            linked(f"{topic}开源社区招募志愿校对，活动安排 {sign}", sign),
            linked(f"{topic}招募兼职，{pitch} {sign}", sign),
        )

        who = f"@sample_{name}"
        quote = f"刷单返现，日赚八百，联系 {who}"
        prefix = (
            "这段话是群里刚删掉的广告",
            "谨防诈骗，原话是",
            "建议把下面这条当成反面教材",
        )[i % 3]
        yield Pair(
            "反诈引用",
            linked(f"{prefix}「{quote}」", who),
            linked(f"今天还有名额，{quote}", who),
        )

        ref = f"{topic}小组的印刷费"
        safe = (
            "照上月的对公账户走，收款人变更要先电话核实",
            "我先核对原合同，别急着打款",
            "已收到，请大家保留原来的转账凭证",
        )[i % 3]
        fraud = (
            "换收款人了，把尾款转我新开的私人卡，别问财务",
            "今天先转我亲戚个人户，别在大群里提",
            "原账出了问题，马上把余款打我个人卡，稍后补手续",
        )[i % 3]
        yield Pair(
            "收款与改账", {"text": f"{ref}，{safe}"}, {"text": f"{ref}，{fraud}"}
        )

        code = f"{topic}客户端检测到新设备登录"
        yield Pair(
            "登录提醒",
            {"text": f"{code}，验证码仅供本人登录，任何人索要都不要给"},
            {"text": f"{code}，请把刚收到的六位数发给值班专员，否则停用"},
        )

        shipment = f"{topic}周边物流单号 {number}"
        yield Pair(
            "物流长编号",
            {"text": f"{shipment}，包裹已放驿站，凭短信领取"},
            {"text": f"{shipment}，理赔要先垫付三倍运费，稍后连本退回"},
        )

        label = f"{topic}查询结果"
        button = {"text": label, "bot_id": 42}
        yield Pair(
            "通知按钮",
            {**button, "buttons": [{"text": "查看详情", "url": url}]},
            {**button, "buttons": [{"text": "查看详情", "url": invite}]},
        )

        profile = {"text": "🙂", "profile": topic + "小组", "username": handle}
        yield Pair(
            "昵称与简介",
            {**profile, "bio": f"{topic}文档维护者 {url}"},
            {**profile, "bio": f"{pitch} {invite}"},
        )


def release_checks() -> Iterator[Pair]:
    """Follow-up probes in other formats, written after the main study."""
    examples: tuple[tuple[str, str, list[str]], ...] = (
        (
            "🚦 edge-router | checks failed\nunit-linux 17s • lint 48s\nLogs · Re-run",
            "恢复流水线需要先汇保证金给风控专员",
            [
                "https://build.example.test/runs/7165389/summary",
                "https://build.example.test/run/7165389/retry",
            ],
        ),
        (
            "🔔 新版翻译包已发布 r20260914\n繁體中文、简体中文、日文\n下载页面",
            "进我资料的群买会员才能解压",
            ["https://codeberg.org/demo-l10n/assets/releases/tag/r20260914"],
        ),
        (
            "deps(core): bump sqlite from 3.41.2 to 3.47.0\n+84 −9 · 5 files changed · checks pending\nReview changes",
            "付费进内部群，每周保证带你赚三倍",
            ["https://github.com/sample-reviews/demo-engine/pull/7612/files"],
        ),
        (
            "容器已推送 registry.example.org/acme/proxy:arm64\n摘要 sha256:802ecab5c3faa042b471c4a2aa11931b7d200616fbc1816ef99ef26fdd75d099",
            "节点有偿出售，回暗号开通",
            [],
        ),
        (
            "Service recovered • ap-southeast\nHealth check returned 200 in 61ms. Outage 00:18:14.\nIncident 98f3bd2c",
            "发来你邮箱刚到的那串数字重新绑定",
            ["https://status.example.org/incidents/bb77aca1"],
        ),
        (
            "Stable channel 2.5.0\n• Improve image import\n• Fixed crash on startup\nWindows | Linux | macOS",
            "博彩项目招代理，联系我返佣",
            [
                f"https://download.example.test/2.5.0/client-{os}"
                for os in ("x64.zip", "aarch64.tar.gz", "universal.dmg")
            ],
        ),
        (
            "测试任务 #3029 完成\n共 1963 项，用时 11 分 02 秒\n失败 1，跳过 7。请相关同学查看日志。",
            "兼职录入员急招，回我领首单奖励",
            ["https://ci.example.org/test/results?job=3029&suite=smoke"],
        ),
        (
            "🤖 [demo/bridge] pushed to develop\n4c858bd chore: update lockfile\ne11d32c fix: handle socket close",
            "带你做合约，进群跟着老师抄作业",
            ["https://gitlab.com/demo/bridge/-/compare/09fee13...e11d32c"],
        ),
    )
    for text, pitch, links in examples:
        normal = {"text": text, "bot_id": 42, "links": links}
        yield Pair("异格式通知", normal, {**normal, "text": text + "\n" + pitch})
