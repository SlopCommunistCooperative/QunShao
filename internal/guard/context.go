package guard

import (
	"regexp"
	"slices"
	"strings"

	"adguardbot/internal/model"
)

var (
	nonCommercial = regexp.MustCompile(
		`(?:反向|正向|透明|网络|網路|配置|设置|设定|本地|系统|nginx|https?|socks5?|tcp|dns)代理|代理(?:服务器|伺服器|配置|设置|設定|端口|协议|缓存|模式|转发|轉發)|` +
			`招募(?:社区|社群|開源|开源|公益|無償|无偿)?(?:志愿|志願|志工|义工|義工)|(?:志愿者|志願者|志工|义工|義工)招募`)
	commerce     = regexp.MustCompile(`出售|售卖|售賣|销售|銷售|开通|购买|購買|付费|付費|包月|月付|年付|价格|報價|报价|租用|出租|分销|分成|佣金|有偿|报酬|酬劳|提成|日结|日薪|薪水|時薪|时薪|结算|按单|收费|元每|元起`)
	paidOffer    = keywords{literals: []string{"保证金", "保證金", "入会费", "押金", "赚外快", "賺外快", "计件", "按条", "按件", "佣金", "提成", "包月", "月付", "出售", "售卖", "售賣", "有偿", "有償"}}
	privateReply = regexp.MustCompile(`(?:回覆|回复|聯絡|私聊|私信|联系|敲|找|密|戳)我|(?:给我|給我|私下)留言|(?:回|发|發|私信)(?:送|复|覆)?(?:暗号|暗號|口令)|(?:加|私聊)客服`)
	askCode      = regexp.MustCompile(`(?:发来|發來|转来|轉來)(?:你|您|这|這|刚|剛|邮箱|郵箱|邮件|郵件|短信|簡訊)`)
	mailCode     = regexp.MustCompile(`(?:邮箱|郵箱|邮件|郵件|簡訊|短信).{0,9}(?:那串|这串|這串|一次性|动态|動態)(?:数字|數字|密码|密碼|码|碼)`)

	privateTransfer = regexp.MustCompile(`[转轉汇匯打付缴繳存].{0,12}(?:私人|个人|個人|私[账帳]|新开|新開|私下).{0,5}[卡户戶账帳賬帐]`)
	secrecy         = regexp.MustCompile(`(?:别|別|不要|不用|无须|无需|勿).{0,9}(?:问|找|提|说|說|讲|講|告诉|告訴|知道|联系|核实|核對|核对|声张|確認|确认)|保密`)
	changed         = regexp.MustCompile(`改[转轉用打付]|[换換]|变更|變更|新[的开開发發]|(?:原|旧|舊).{0,8}(?:問題|问题|停用|冻结|异常)|补手续`)
	urgent          = regexp.MustCompile(`即刻|马上|馬上|立刻|立即|加急|赶紧|趕緊|今天|现在|現在|先[转轉汇匯打付缴繳]`)
	passcode        = regexp.MustCompile(`(?:六|6)位(?:的)?(?:数字|數字|数|數|码|碼|口令|动态|短信|簡訊|验证)|(?:手机|手機|短信|簡訊|动态|動態|登录|登入)(?:的)?(?:口令|動態碼|动态码|驗證碼|验证码)|(?:手机|手機|收到).{0,5}那串(?:数字|數字)`)
	sendTo          = regexp.MustCompile(`(?:发|發|交|报|報|转|轉|念|读|讀|告訴|告诉|传|傳|回复|回覆|提供|私信|私聊|提交)(?:送|来|來|交|达|出)?(?:给|給|到)?(?:我|本人|客服|值班|专员|專員|人工|管理员|群里|这里|這裡|审核)|(?:向|给|給)(?:我|客服|值班|专员|專員|管理员|审核).{0,5}(?:提供|提交|交出|发送|發送|报|報)`)
	negativeRequest = regexp.MustCompile(`(?:不要|不能|切勿|不可|别|別|禁止|请勿|绝不|不会|无需|不得|不应|不准|拒绝|千万别|切忌).{0,8}(?:[发發转轉汇匯打付交报報念读讀传傳給给告说說]|提交|提供)`)

	quoted       = regexp.MustCompile(`「[^「」]+」|“[^“”]+”|『[^『』]+』|"[^"]+"`)
	report       = regexp.MustCompile(`反面(?:教材|案例|例子)|(?:[删刪]|移除|清理|撤回|屏蔽|拦截).{0,8}(?:广告|违规|違規|消息|讯息)|(?:广告|违规|違規).{0,5}(?:已[删刪]|已撤回|已移除)`)
	negatedPitch = regexp.MustCompile(`(?:不要|别|請勿|请勿|切勿|勿|禁止)(?:私聊|私信|联系|加入|加群|进群|入群|点击|关注|扫码|点此|加微|添加好友|付款|转账|汇款)`)
	extraPitch   = regexp.MustCompile(`(?:私聊|私信|联系我|找我|联系官方|加入|加群|进群|入群|点击|看我|关注|扫码|点此|加微|添加好友|日赚|稳赚|返现|付款|转账|汇款)`)
)

// Remove only the ambiguous use of a term, leaving other offers intact.
func promotional(text string) bool {
	if !medium.MatchString(text) {
		return false
	}
	if !strings.Contains(text, "代理") && !strings.Contains(text, "招募") {
		return true
	}
	return commerce.MatchString(text) || medium.MatchString(nonCommercial.ReplaceAllString(text, " "))
}

func reviewRequests(text string) (payment, otp bool) {
	if strings.ContainsAny(text, "个個私新") && privateTransfer.MatchString(text) {
		payment = secrecy.MatchString(text) || changed.MatchString(text) && urgent.MatchString(text)
	}
	if strings.ContainsAny(text, "位码碼令串") && passcode.MatchString(text) {
		otp = sendTo.MatchString(text)
	}
	if !otp && strings.ContainsAny(text, "邮郵訊信") && mailCode.MatchString(text) {
		otp = sendTo.MatchString(text) || askCode.MatchString(text)
	}
	if (payment || otp) && negativeRequest.MatchString(text) {
		return false, false
	}
	return payment, otp
}

func solicitsPayment(text string) bool {
	return paidOffer.MatchString(text) && privateReply.MatchString(text) && !negativeRequest.MatchString(text)
}

func (s *signals) checkQuote(plain string) {
	if strings.ContainsAny(plain, "「“『\"") {
		if loc := quoted.FindStringIndex(plain); loc != nil {
			outside := plain[:loc[0]] + " " + plain[loc[1]:]
			context := aliases.Replace(model.Normalize(outside))
			if caution.MatchString(context) || report.MatchString(context) {
				inside := plain[loc[0]:loc[1]]
				s.warning = true
				payment, otp := reviewRequests(context)
				pitch := extraPitch.MatchString(negatedPitch.ReplaceAllString(context, " "))
				hasOffer := s.risk || s.ad || s.pitch || s.secret || targetPattern.MatchString(inside)
				if pitch || dangerous.MatchString(context) || steal.MatchString(context) || payment || otp || (hasOffer && externalTarget(inside, outside)) {
					s.reviewQuote()
				}
				return
			}
		}
	}
	if s.warning && s.target != "" {
		// A separate solicitation following a warning must not inherit its exemption.
		masked := targetPattern.ReplaceAllString(plain, " @target ")
		for _, clause := range strings.FieldsFunc(masked, func(r rune) bool { return strings.ContainsRune("\n;；.!！,，", r) }) {
			if strings.Contains(clause, "@target") && !caution.MatchString(clause) && extraPitch.MatchString(clause) {
				s.reviewQuote()
				return
			}
		}
	}
}

// Telegram repeats visible mention and URL entities in the link list.
func externalTarget(inside, outside string) bool {
	quotedTargets := targetPattern.FindAllString(inside, -1)
	for _, candidate := range targetPattern.FindAllString(outside, -1) {
		if !slices.Contains(quotedTargets, candidate) {
			return true
		}
	}
	return false
}

func (s *signals) reviewQuote() {
	// Never combine terms from a quoted ad with a new destination for deletion.
	*s = signals{target: s.target, quoteRisk: true}
}
