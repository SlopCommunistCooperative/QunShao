package guard

import (
	"strings"
	"testing"
)

func TestInspectJoin(t *testing.T) {
	for _, tc := range []struct {
		label, name, user, bio string
		want                   Action
		visibleAd              bool
	}{
		{"nickname ad", "🔥日赚千元 私聊 @xxx", "normal123", "", Delete, true},
		{"split name", "兼\u200b職·日 結 聯繫 @private_seller", "", "", Delete, true},
		{"credential", "官方客服 请把验证码发给我 @private_seller", "", "", Delete, true},
		{"zero width", "刷·单返利 伽微 ＡＢＣ\u200b１２３", "", "", Delete, true},
		{"implicit redirect", "点我头像", "", "", Review, true},
		{"possible offer", "折扣 @private_seller", "", "", Review, true},
		{"no explicit contact", "兼职日结", "ordinary_name", "", Review, true},
		{"ad handle", "开心", "Free_USDT_42", "", Review, true},
		{"bio ad", "开心", "ordinary_name", "刷单返利 @private_seller", Review, false},
		{"profile fields stay separate", "兼职日结", "bob", "博客 https://example.test", Review, true},
		{"anti-fraud", "警惕刷单返利 @private_seller", "", "防骗提示 别联系 @private_seller", Allow, false},
		{"ordinary contact", "小明", "@ordinary_name", "博客 https://example.test", Allow, false},
		{"same school", "北京大学 2026", "user0123", "", Allow, false},
		{"empty", "", "", "", Allow, false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			got := New(nil, nil).InspectJoin(tc.name, tc.user, tc.bio)
			if got.Decision.Action != tc.want || got.Decision.CanEscalate || got.VisibleAd != tc.visibleAd {
				t.Fatal(got)
			}
			if tc.want == Review && got.Decision.Confidence != ReviewLow {
				t.Fatal(got)
			}
			if tc.want != Allow && len(got.Decision.Reasons) == 0 {
				t.Fatal("missing reason")
			}
			if !tc.visibleAd && got.Pattern != "" {
				t.Fatal("non-promotional template", got)
			}
			if strings.Contains(strings.Join(got.Decision.Reasons, " "), "private_seller") {
				t.Fatal("raw profile in reasons")
			}
		})
	}
}

func TestInspectJoinPatternAndTarget(t *testing.T) {
	e := New(nil, nil)
	a := e.InspectJoin("兼職日結 私聊 @promo0123", "", "")
	b := e.InspectJoin("兼\u200b职日结 私撩 @OTHER9", "", "")
	if a.Pattern == "" || a.Pattern != b.Pattern || a.Target == "" || b.Target == "" || a.Target == b.Target {
		t.Fatal(a, b)
	}
	for _, pair := range [][2]string{{"free_usdt", "free_usdt_728"}, {"日赚1000私聊", "日赚１２０私撩"}, {"兼职日结A1", "兼职日结B27"}} {
		first := e.InspectJoin(pair[0], "", "")
		second := e.InspectJoin(pair[1], "", "")
		if first.Pattern == "" || first.Pattern != second.Pattern {
			t.Fatal(pair, first, second)
		}
	}
	for _, name := range []string{"＠ＰＲＯＭＯ０１２３", "t.me/Promo0123", "https://telegram.me/Promo0123"} {
		got := e.InspectJoin(name, "", "")
		if got.Target != a.Target || got.VisibleAd || got.Decision.Action != Allow || got.Pattern != "" {
			t.Fatal(name, got)
		}
	}
	for _, name := range []string{"@my_handle", "反诈案例 刷单 @promo0123", "小明", "Deleted Account", "12345"} {
		got := e.InspectJoin(name, "my_handle", "")
		if got.Target != "" || got.Pattern != "" || got.Decision.Action != Allow {
			t.Fatal(name, got)
		}
	}
}

func TestInspectJoinModelAloneAndWarning(t *testing.T) {
	e := New(func(string) float64 { return .99 }, nil)
	got := e.InspectJoin("普通名称", "ordinary_name", "")
	if got.Decision.Action != Review || got.VisibleAd || got.Pattern != "" || got.Decision.Score != .99 {
		t.Fatal(got)
	}
	warning := e.InspectJoin("防骗 刷单 @seller", "", "")
	if warning.Decision.Action != Allow || warning.VisibleAd || warning.Target != "" {
		t.Fatal(warning)
	}
}
