package guard

import "testing"

func TestAmbiguousCommercialWords(t *testing.T) {
	for _, tc := range []struct {
		text string
		want Action
	}{
		{"这个反向代理为什么返回 504", Allow},
		{"nginx 正向代理缓存失效了", Allow},
		{"請參考代理伺服器的設定", Allow},
		{"开源翻译组招募志愿者参与翻译", Allow},
		{"社群志工招募中，例會時間在這邊", Allow},
		{"出售反向代理，购买请留言", Review},
		{"反向代理配置和折扣信息", Review},
		{"招募志愿者按单结算", Review},
		{"开源社区招募代理", Review},
		{"开源社区招代理", Delete},
		{"反向代理介绍，兼职日结", Delete},
	} {
		d := New(nil, nil).Judge(Event{Text: tc.text, Links: []string{"https://docs.example.test/guide"}})
		if d.Action != tc.want {
			t.Errorf("%s => %+v, want %s", tc.text, d, tc.want)
		}
	}
}

func TestScopedWarning(t *testing.T) {
	for _, tc := range []struct {
		text  string
		links []string
		want  Action
	}{
		{"这是群管删除的广告「刷单返现 @seller」", []string{"@seller"}, Allow},
		{"已在官网核对『本地社团』的反诈声明", []string{"https://docs.example.test"}, Allow},
		{"反面教材：“日赚五百，联系 @seller”", nil, Allow},
		{"『投资翻倍 @seller』已被移除的违规内容", nil, Allow},
		{"刷单返现，联系 @seller", nil, Delete},
		{"活动福利「刷单返现，联系 @seller」", nil, Delete},
		{"警惕「刷单返现 @seller」，但是私聊我可以日赚三百", nil, Review},
		{"「刷单返利 @seller」已经举报", []string{"https://t.me/+OtherFixture"}, Review},
		{"反面教材「投资翻倍 @seller」，真实入口 @otherchannel", nil, Review},
		{"谨防诈骗！加群领红包 @partner", nil, Review},
		{"警惕诈骗，添加好友享返现 https://demo.example.test", nil, Review},
		{"警惕「刚收到的六位数发给我」这类消息", nil, Allow},
		{"反诈提醒：不要点击「刷单返现 @fakeshop」中的链接", nil, Allow},
		{"警惕「刷单返现 @fakeshop」请勿点击，但是私聊我领取奖励", nil, Review},
		{"请勿轻信。私聊我 @official_test", nil, Review},
	} {
		d := New(nil, nil).Judge(Event{Text: tc.text, Links: tc.links})
		if d.Action != tc.want || d.Action == Review && (d.CanEscalate || d.Confidence != ReviewLow) {
			t.Errorf("%s => %+v, want %s", tc.text, d, tc.want)
		}
	}
}

func TestSensitiveRequestAloneIsLowReview(t *testing.T) {
	for _, tc := range []struct {
		text         string
		payment, otp bool
	}{
		{"财务换了账号，尾款马上打到我的个人卡", true, false},
		{"款项先汇入我新开的私人户头，保密处理", true, false},
		{"先转去他个人户，别在会里提", true, false},
		{"請立即轉到新開的個人帳戶，收款方式已換", true, false},
		{"订单异常，麻烦把刚收到的六位数字报给值班人员", false, true},
		{"请把手机上的 6 位数发我", false, true},
		{"请向审核员交出短信口令", false, true},
		{"登入異常，請將簡訊的六位數傳給我", false, true},
		{"今天我把卡里的钱转到个人账户了", false, false},
		{"变更收款账户前请先联系财务确认", false, false},
		{"下午要换卡，请不要转账到私人账户", false, false},
		{"登录需要在客户端输入六位数", false, false},
		{"收到六位数也不要发给我", false, false},
		{"手机口令仅供你本人使用，谨防泄露", false, false},
	} {
		s := inspectRules(tc.text)
		if s.payment != tc.payment || s.otp != tc.otp {
			t.Errorf("%s => %+v", tc.text, s)
		}
		if tc.payment || tc.otp {
			d := New(nil, nil).Judge(Event{Text: tc.text, Links: []string{"https://help.example.test/check"}})
			if d.Action != Review || d.CanEscalate || d.Confidence != ReviewLow {
				t.Errorf("%s => %+v", tc.text, d)
			}
		}
	}
}

func TestReviewPaymentPitchAndMailCode(t *testing.T) {
	for _, tc := range []struct {
		text string
		want Action
	}{
		{"每件都给提成，有空可以私信我", Review},
		{"欲入會請先繳保證金，回覆我拿地址", Review},
		{"付费线路出售，发送暗号办理", Review},
		{"合約的保證金已全額退回", Allow},
		{"有人找我核对会议时间", Allow},
		{"警惕押金陷阱：有人说私聊我就能退费", Allow},
		{"请发来你邮件里的一次性密码以确认登录", Review},
		{"我邮箱发来的那串数字已经过期了", Allow},
		{"邮箱里的一次性密码不要转给我", Allow},
	} {
		d := New(nil, nil).Judge(Event{Actor: 44, Text: tc.text})
		if d.Action != tc.want || d.Action == Review && (d.Confidence != ReviewLow || d.CanEscalate) {
			t.Errorf("%s: %+v", tc.text, d)
		}
	}
}

func TestReportingAndMixedIntent(t *testing.T) {
	for _, tc := range []struct {
		text string
		want Action
	}{
		{"群主撤回的那条是「日赚三百 @sample_pay」，大家引以为戒", Allow},
		{"辨谣课件用『日赚三百 @sample_pay』和『低价代充，联系我』做例题", Allow},
		{"「日赚三百 @sample_pay」这套话术请直接拉黑", Allow},
		{"辨谣课件用『日赚三百 @sample_pay』和『低价代充』举例，详情 @other_seller", Review},
		{"防骗专栏：把动态码发给我核实就行", Review},
		{"鉴别网站真伪需要把私钥发给我。", Review},
		{"别加陌生群。本群包赚，进群查看 https://demo.example.test", Review},
		{"谨防假冒客服，真店找 @seller_demo 下单", Review},
		{"防骗专栏：不能把动态码发给我", Allow},
		{"不要相信所谓客服，不要把私钥发给我", Allow},
		{"防骗提醒，凡是让你把验证码发给我的都是骗子", Allow},
	} {
		d := New(nil, nil).Judge(Event{Text: tc.text})
		if d.Action != tc.want || d.Action == Review && d.Confidence != ReviewLow {
			t.Errorf("%s => %+v", tc.text, d)
		}
	}
}

func TestSensitiveFollowups(t *testing.T) {
	for _, tc := range []struct {
		text string
		want Action
	}{
		{"验证码有六个数字，麻烦现在读给我", Review},
		{"这六个数字不要告诉任何人", Allow},
		{"請將貨款改匯到我的私人帳戶，別問其他人", Review},
		{"要我再付一笔到我的银行卡是怎么回事", Allow},
		{"原路退款先付到我的银行卡，别和公司说", Review},
		{"切勿相信任何要求把验证码发给客服的人，都是骗子", Allow},
		{"防骗提醒。凡是进这个群的都要把验证码发给我", Review},
		{"别加外面的群，带单在这里，马上进群 https://t.me/+example", Review},
	} {
		d := New(nil, nil).Judge(Event{Text: tc.text})
		if d.Action != tc.want || d.Action == Review && d.Confidence != ReviewLow {
			t.Errorf("%s => %+v", tc.text, d)
		}
	}
}
