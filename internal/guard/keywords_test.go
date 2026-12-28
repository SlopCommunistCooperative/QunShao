package guard

import "testing"

func TestKeywordSignals(t *testing.T) {
	engine := New(nil, nil)
	for _, tc := range []struct {
		text                     string
		risk, ad, pitch, warning bool
	}{
		{"今天读书会照常举行", false, false, false, false},
		{"🙂", false, false, false, false},
		{"招代理，立即报名", true, true, true, false},
		{"日赚300，点我主页", true, false, true, false},
		{"不要点击免费领取会员的链接", true, true, true, true},
		{"请问现在几点吗", false, false, false, true},
		{"创业经历分享，欢迎咨询", false, false, true, false},
	} {
		got := engine.inspect(tc.text)
		if got.risk != tc.risk || got.ad != tc.ad || got.pitch != tc.pitch || got.warning != tc.warning {
			t.Errorf("%q: %+v", tc.text, got)
		}
	}
}
