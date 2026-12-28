package guard

import (
	"strings"
	"testing"
)

func TestButtonDestinations(t *testing.T) {
	for _, group := range [][]string{
		{"https://t.me/+Ab9_-a", "telegram.me/joinchat/Ab9_-a/", "tg://join?invite=Ab9_-a", "tg:join?invite=Ab9_-a", "https://T.ME/%2BAb9_-a#hint"},
		{"https://t.me/Project_X", "http://telegram.dog/PROJECT_X?profile", "tg://resolve?domain=project_X", "https://project_x.t.me/"},
		{"https://t.me/HelperBot?start=AbC", "tg:resolve?start=AbC&domain=helperbot"},
		{"https://t.me/HelperBot/reader?startapp=AbC", "tg://resolve?domain=helperbot&appname=reader&startapp=AbC"},
		{"https://t.me/HelperBot/reader", "tg://resolve?domain=helperbot&appname=reader"},
	} {
		first := buttonTarget(group[0])
		for _, raw := range group {
			if got := buttonTarget(raw); got == "" || got != first || len(got) > 256 {
				t.Fatalf("%s: mismatched target %q, want %q", raw, got, first)
			}
		}
	}
	seen := make(map[string]bool)
	for _, raw := range []string{
		"https://t.me/+Abcde", "tg://join?invite=abcde",
		"https://t.me/HelperBot?start=abc", "https://t.me/HelperBot?start=ABC",
		"https://t.me/HelperBot?startapp=abc", "https://t.me/HelperBot/reader?startapp=abc",
	} {
		target := buttonTarget(raw)
		if target == "" || seen[target] {
			t.Fatal(raw, target)
		}
		seen[target] = true
	}
}

func TestButtonTaskRedirects(t *testing.T) {
	for _, tc := range []Button{
		{"查看详情", "https://t.me/+NotPublic"},
		{"继·续阅读", "https://telegram.me/NotPublic"},
		{"⬇️ 下载文件", "tg://resolve?domain=NotPublic"},
		{"人机驗證", "tg://join?invite=NotPublic"},
		{"解除限制", "tg://resolve?domain=NotPublicBot&start=Hidden"},
		{"查\u200b看结果", "https://t.me/NotPublicBot/reader?startapp=Hidden"},
		{"下一步", "https://t.me/joinchat/NotPublic"},
		{"✅", "t.me/+NotPublic"},
	} {
		got := inspectButtons([]Button{tc})
		if got.target == "" || got.reason == "" || strings.Contains(strings.ToLower(got.reason), "notpublic") || strings.Contains(got.reason, "Hidden") {
			t.Fatal(tc, got)
		}
	}
}

func TestButtonOrdinaryAndUnrelated(t *testing.T) {
	for _, url := range []string{"", "https://docs.example/guide", "https://t.me.invalid/+fake", "https://t.me@evil.example/+fake", "https://x@t.me/+fake",
		"https://t.me/share/url?url=https://t.me/+fake", "https://t.me/oauth?startapp=token", "https://t.me/+12345678901", "https://t.me/login/1234",
		"https://t.me/Bulletin/123", "https://t.me/c/123/987", "https://t.me/s/Bulletin", "tg://resolve?domain=Bulletin&post=123",
		"tg://join", "https://t.me/+", "t.me/+%zz", "https://t.me/joinchat/", "tg://login?token=token", "tg://user?id=10",
	} {
		if got := inspectButtons([]Button{{"查看详情", url}}); got != (buttonSignals{}) {
			t.Fatal(url, got)
		}
	}
	got := inspectButtons([]Button{
		{"解除限制", ""}, {"下载文件", "https://docs.example/latest"}, {"开源项目", "https://t.me/Project_X"},
		{"开始", "https://t.me/ReaderBot?start=welcome"}, {"登录", "https://t.me/ReaderBot?startapp"},
	})
	if got.reason != "" || got.target != "@project_x" {
		t.Fatal(got)
	}
}

func TestButtonPrefersDisguisedInvite(t *testing.T) {
	invite := Button{"继续阅读", "https://t.me/+PrivateXYZ"}
	for _, rows := range [][]Button{
		{{"公告", "https://t.me/Bulletin"}, {"加入群组", "https://t.me/+Ordinary"}, invite},
		{invite, {"验证", "https://t.me/TestBot?start=Payload"}},
	} {
		if got := inspectButtons(rows); got.target != buttonTarget(invite.URL) || !strings.Contains(got.reason, "群邀请") {
			t.Fatal(got)
		}
	}
}
