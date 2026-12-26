package guard

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var (
	targetPattern  = regexp.MustCompile(`(?i)(?:https?://|tg://|(?:t|telegram)\.me/|www\.)[a-z0-9_/?.%+:=&-]+|@[a-z0-9_]{4,32}|[a-z0-9-]+\.(?:com|net|cn|xyz|top|vip|org|cc|io|app|link|shop|club|pro|live|win|info|me|us|test|invalid)\b(?:/[a-z0-9_/?.%+:=&-]*)?`)
	contactPattern = regexp.MustCompile(`(?:微信|加微|加我|扣扣|企鹅号|电话|qq|vx|v信|wx|加v|联系我|客服号)[a-z0-9_]{4,24}|1[3-9][0-9]{9}`)
	dangerous      = regexp.MustCompile(`刷单|刷單|刷量返|兼职日结|日结兼职|兼职代|日[赚賺入][0-9百千万萬]|[躺稳]赚|穩賺|包赚|无风险收益|保本高收益|保本理财|翻倍收益|投资翻倍|高额返利|返利任务|点赞返现|点赞做任务|代充[折优]|低价代充|低价出[售u]|跑分|洗钱|收[银銀]行卡|代开[发發]票|代办证|无抵押贷款|秒下款|网[赚賺]|带[单單]|博彩|棋牌代理|赌场|包赢|百家乐|六合彩|外围模特|同城[约約]|成人视频|裸聊|成人资源|约炮|空投领[取币]|免费领[取]?(?:usdt|会员|空投)|usdt套利|搬砖套利|解冻资金|账号异常|账户异常|解除风控|领取补贴|红包返现|加群领红包|赠送福利|刷粉|买粉|赌[博場]|出售账号|出售帐号|引流推广|接广告|广告招商|招代理|代购优惠|批发价|全网最低|限时抢购|特价促销|加群福利|代开发票|币圈内幕|高薪招聘|私密视频|高价回收|币圈暴富|赚钱项目|轻松赚钱|日薪[0-9]|casino|betting|airdropbonus|freeusdt|adultvideo|earnmoney`)
	persuade       = regexp.MustCompile(`私[聊信我]|私密联系|联系(?:我|客服|方式)|加(?:我|入|群|微|v|微信|qq)|扫码|掃碼|看(?:我)?(?:主页|简介|签名|资料)|点(?:击|我|此|开)|进群|入群|马上申请|立即(?:下单|咨询|购买|注册|验证)|欢迎咨询|详情请|有意者|咨询客服|代理招募|下单|认准|找我|免费试用|拉你进|赶快来|速来|戳我|看置顶|进频道|关注频道|添加好友|求职联系|立刻验证`)
	medium         = regexp.MustCompile(`兼职|赚钱|返利|福利|提现|返现|投资|收益|理财|代充|拉新|折扣|优惠|空投|限时|招聘|推广|代购|招募|资源群|福利群|贷款|接单|vip会员|邀请码|返佣|拼团|低价|领钱|红包|代理|发卡|出u|收u|加密货币|担保交易|内部消息|币安|优惠券|会员免费|免费领取|扫码验证|安全验证|官方客服|客服中心|官方通知|解除限制|风险验证|premium|usdt`)
	caution        = regexp.MustCompile(`反诈|防骗|防诈|诈骗|骗局|骗子|谨防|警惕|不要[加点信扫]|不要[私相转]|别[加点信扫]|切勿|勿信|不要上当|上当了|有人冒充|假的|举报|垃圾广告|钓鱼|注意安全|封禁|是广告吗|可信吗|靠谱吗|是不是骗人的|风险提示|远离|测试样例|骗钱|诈骗预警|不是我发的`)
	steal          = regexp.MustCompile(`(?:提供|发给我|发送|提交|填写|输入|告诉我|索要|交出).{0,7}(?:验证码|助记词|登录密码|私钥|动态口令)|(?:验证码|助记词|私钥).{0,5}(?:发给我|发我|发来|给客服)|(?:扫描|扫码).{0,6}(?:解除限制|解冻|验证身份|解除风控)`)
	aliases        = strings.NewReplacer("微亻言", "微信", "微訫", "微信", "薇信", "微信", "威信", "微信", "微芯", "微信", "徽信", "微信", "薇芯", "微信", "徵信", "微信", "加薇", "加微", "伽微", "加微", "佳微", "加微", "加威", "加微", "迦微", "加微", "加胃", "加微", "私撩", "私聊", "私聊我", "私聊", "私liao", "私聊", "艹榴", "草榴", "兼zhi", "兼职", "兼職", "兼职", "日結", "日结", "賺", "赚", "聯繫", "联系", "聯絡", "联系", "點擊", "点击", "領取", "领取", "廣告", "广告", "主頁", "主页", "簡介", "简介", "頭像", "头像", "網", "网", "詐騙", "诈骗", "騙", "骗", "掃碼", "扫码", "誘導", "诱导", "牜寺", "特", "亻尤", "优", "禾厶", "私", "女兼职", "兼职", "日挣", "日赚", "曰赚", "日赚", "徵", "微", "ヵ口", "加", "力口", "加", "貝兼", "赚", "亻弋", "代", "赚米", "赚钱")
)

func visible(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) || unicode.IsMark(r) {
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

func compact(s string) string {
	return aliases.Replace(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return r
		}
		return -1
	}, s))
}

type signals struct {
	risk, ad, pitch, secret, warning bool
	target                           string
	score                            float64
}

func (e *Engine) inspect(text string) signals {
	if text == "" {
		return signals{}
	}
	plain := visible(text)
	normalized := aliases.Replace(compact(plain))
	s := signals{
		risk: dangerous.MatchString(normalized), ad: medium.MatchString(normalized),
		pitch: persuade.MatchString(normalized), secret: steal.MatchString(normalized),
		warning: caution.MatchString(normalized), target: targetPattern.FindString(plain),
	}
	if s.target == "" {
		s.target = contactPattern.FindString(normalized)
	}
	if e.score != nil {
		s.score = e.score(text)
	}
	return s
}

func (s signals) strong() bool {
	if s.warning {
		return false
	}
	return s.risk && (s.target != "" || s.pitch) ||
		s.secret && (s.target != "" || s.pitch || s.ad) ||
		s.ad && s.pitch && s.target != "" && s.score >= 0.93
}

func (s signals) suspicious() bool {
	return s.risk || s.secret || s.score >= 0.90 || (s.ad || s.pitch) && s.target != ""
}
