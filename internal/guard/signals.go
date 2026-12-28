package guard

import (
	"regexp"
	"strings"
	"unicode"

	"adguardbot/internal/model"
	"golang.org/x/text/unicode/norm"
)

var (
	targetPattern  = regexp.MustCompile(`(?i)(?:https?://|tg://|(?:t|telegram)\.me/|www\.)[a-z0-9_/?.%+:=&-]+|@[a-z0-9_]{4,32}|[a-z0-9-]+\.(?:com|net|cn|xyz|top|vip|org|cc|io|app|link|shop|club|pro|live|win|info|me|us|test|invalid)\b(?:/[a-z0-9_/?.%+:=&-]*)?`)
	contactPattern = regexp.MustCompile(`(?:微信号?|加微|加我|扣扣|企鹅号|电话|qq|vx|v信|wx|加v|联系我|客服号)[a-z0-9_]{4,24}|1[3-9][0-9]{9}`)
	dangerous      = keywords{
		literals: []string{
			"刷单", "刷量返", "兼职日结", "日结兼职", "兼职代", "包赚", "无风险收益", "保本高收益", "保本理财",
			"翻倍收益", "投资翻倍", "高额返利", "返利任务", "点赞返现", "点赞做任务", "低价代充", "跑分", "洗钱",
			"代办证", "无抵押贷款", "秒下款", "网赚", "博彩", "棋牌代理", "赌场", "包赢", "百家乐",
			"六合彩", "外围模特", "成人视频", "裸聊", "成人资源", "约炮", "usdt套利", "搬砖套利", "解冻资金",
			"解除风控", "领取补贴", "红包返现", "加群领红包", "赠送福利", "刷粉", "买粉", "出售帐号", "引流推广",
			"接广告", "广告招商", "招代理", "代购优惠", "批发价", "全网最低", "限时抢购", "特价促销", "加群福利",
			"币圈内幕", "高薪招聘", "私密视频", "高价回收", "币圈暴富", "赚钱项目", "轻松赚钱", "稳定盈利", "回收银行卡",
			"大量收卡", "开奖必中", "跟我下注", "保证收益", "casino", "betting", "airdropbonus", "freeusdt", "adultvideo",
			"earnmoney",
		},
		pattern: regexp.MustCompile(`日[赚入薪][0-9一二三四五六七八九十百千万萬两]|[躺稳]赚|代充[折优]|低价出[售u]|` +
			`收[银銀]行卡|代开[发發]票|带[单單]|同城[约約]|空投领[取币]|` +
			`免费领取?(?:usdt|会员|空投)|账[号户](出现)?异常|赌[博場]|出售账?号`),
	}
	persuade = keywords{
		literals: []string{
			"私密联系", "扫码", "扫头像", "戳这里", "详情联系", "立即报名", "滴滴我", "进群", "入群",
			"马上申请", "欢迎咨询", "详情请", "有意者", "咨询客服", "代理招募", "下单", "认准", "找我",
			"免费试用", "拉你进", "赶快来", "速来", "戳我", "看置顶", "进频道", "关注频道", "添加好友",
			"求职联系", "立刻验证",
		},
		pattern: regexp.MustCompile(`私[聊信我]|联系(?:我|客服|方式)|加(?:我|入|群|微|v|微信|qq)|` +
			`[看进点](?:我)?(?:主页|简介|签名|资料|头像)|点(?:击|我|此|开)|立即(?:下单|咨询|购买|注册|验证)`),
	}
	medium = keywords{
		literals: []string{
			"兼职", "赚钱", "返利", "福利", "提现", "返现", "投资", "收益", "理财",
			"代充", "拉新", "折扣", "优惠", "空投", "限时", "招聘", "推广", "代购",
			"招募", "资源群", "福利群", "贷款", "接单", "vip会员", "邀请码", "返佣", "拼团",
			"低价", "领钱", "红包", "代理", "发卡", "出u", "收u", "加密货币", "担保交易",
			"内部消息", "币安", "会员免费", "免费领取", "扫码验证", "安全验证", "官方客服", "客服中心", "官方通知",
			"解除限制", "促销", "副业", "体验金", "首单免费", "免押", "不收押金", "秒到账", "风险验证",
			"premium", "usdt",
		},
	}
	caution = keywords{
		literals: []string{
			"反诈", "防骗", "防诈", "诈骗", "骗局", "骗子", "谨防", "警惕", "切勿",
			"勿信", "不要上当", "上当了", "有人冒充", "假的", "举报", "垃圾广告", "钓鱼", "求证",
			"鉴别", "辨别", "求助", "真假", "有人收到过", "注意安全", "避免封禁", "是广告吗", "可信吗",
			"靠谱吗", "是不是骗人的", "风险提示", "远离", "测试样例", "骗钱", "不是我发的", "不要泄露", "不要提供",
			"不要发送", "不要告诉", "请勿", "禁止",
		},
		pattern: regexp.MustCompile(`不要[加点信扫私相转]|别[加点信扫]|研究.{0,12}吗|请问.{0,16}吗`),
	}
	steal = regexp.MustCompile(
		`(?:提供|发给我|发送|提交|填写|输入|告诉我|索要|交出).{0,7}(?:验证码|助记词|登录密码|私钥|动态口令)|` +
			`(?:验证码|助记词|私钥).{0,5}(?:发给我|发我|发来|给客服)|(?:扫描|扫码).{0,6}(?:解除限制|解冻|验证身份|解除风控)`)
	aliases = strings.NewReplacer(
		"伽微", "加微", "佳微", "加微", "加威", "加微", "迦微", "加微", "加胃", "加微", "私撩", "私聊", "私liao", "私聊", "兼zhi", "兼职",
		"日結", "日结", "賺", "赚", "联络", "联系", "主頁", "主页", "網", "网", "騙", "骗", "牜寺", "特", "亻尤", "优", "禾厶", "私",
		"日挣", "日赚", "曰赚", "日赚", "ヵ口", "加", "力口", "加", "貝兼", "赚", "亻弋", "代", "赚米", "赚钱", "加薇", "加微",
	)
)

type keywords struct {
	literals []string
	pattern  *regexp.Regexp
}

func (k keywords) MatchString(text string) bool {
	for _, literal := range k.literals {
		if strings.Contains(text, literal) {
			return true
		}
	}
	return k.pattern != nil && k.pattern.MatchString(text)
}

func visible(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '·' || r == '✦' || unicode.Is(unicode.Cf, r) || unicode.IsMark(r) {
			return -1
		}
		switch r {
		case '。', '｡':
			return '.'
		case 'а':
			return 'a'
		case 'е':
			return 'e'
		case 'о':
			return 'o'
		case 'х':
			return 'x'
		case 'і':
			return 'i'
		case 'с':
			return 'c'
		}
		return r
	}, strings.ToLower(norm.NFKC.String(s)))
}

const (
	reviewScore = 0.90
	strongScore = 0.93
)

type signals struct {
	paidReply                        bool
	risk, ad, pitch, secret, warning bool
	disguised                        bool
	payment, otp, quoteRisk          bool
	target                           string
	score                            float64
}

func (e *Engine) inspect(text string) signals {
	s := inspectRules(text)
	if e.score != nil && text != "" {
		s.score = e.score(text)
	}
	return s
}

func inspectRules(text string) signals {
	if text == "" {
		return signals{}
	}
	plain := visible(text)
	normalized := aliases.Replace(aliases.Replace(model.Normalize(plain)))
	s := signals{
		risk: dangerous.MatchString(normalized), ad: promotional(normalized),
		pitch: persuade.MatchString(normalized), secret: steal.MatchString(normalized) || strings.Contains(plain, "tg://login?token="),
		warning: caution.MatchString(normalized), target: targetPattern.FindString(plain),
	}
	if s.target == "" {
		s.target = contactPattern.FindString(normalized)
	}
	s.payment, s.otp = reviewRequests(normalized)
	s.paidReply = solicitsPayment(normalized)
	s.checkQuote(plain)
	return s
}

func (s signals) strong() bool {
	if s.warning {
		return false
	}
	return s.risk && (s.target != "" || s.pitch) ||
		s.secret && (s.target != "" || s.pitch || s.ad) ||
		s.ad && s.pitch && s.target != "" && s.score >= strongScore
}

func (s signals) suspicious() bool {
	return s.paidReply || s.payment || s.otp || s.quoteRisk || s.risk || s.secret || s.score >= reviewScore || (s.ad || s.pitch) && s.target != ""
}

// Only corroborating signals from the message itself can justify an automatic hold.
func (s signals) reviewConfidence() ReviewConfidence {
	contactAd := s.ad && s.target != ""
	strongCue := s.risk || s.secret || contactAd || (s.ad && s.pitch)
	switch {
	case contactAd && s.pitch, s.score >= strongScore && strongCue:
		return ReviewHigh
	case contactAd, s.score >= reviewScore && (s.risk || s.secret || s.ad):
		return ReviewMedium
	default:
		return ReviewLow
	}
}
