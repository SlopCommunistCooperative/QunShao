package telegram

import (
	"encoding/json"
	"math"
	"slices"
	"testing"
)

func TestLinks(t *testing.T) {
	var m Message
	err := json.Unmarshal([]byte(`{
		"text":"📍 @alice 入口 abc.test。",
		"entities":[
			{"type":"mention","offset":3,"length":6},
			{"type":"bold","offset":10,"length":2},
			{"type":"text_link","offset":10,"length":2,"url":"https://example.org/hidden"},
			{"type":"url","offset":13,"length":8}
		],
		"caption":"看🎨@admin",
		"caption_entities":[{"type":"mention","offset":3,"length":6}],
		"reply_markup":{"inline_keyboard":[[{"url":"tg://resolve?domain=a"}],
			[{"login_url":{"url":"https://example.org/login"}},{"web_app":{"url":"https://example.org/app"}}]]}
	}`), &m)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"@alice", "https://example.org/hidden", "abc.test", "@admin", "tg://resolve?domain=a", "https://example.org/login", "https://example.org/app"}
	if got := m.Links(); !slices.Equal(got, want) {
		t.Fatalf("links = %q, want %q", got, want)
	}
}

func TestEntityBounds(t *testing.T) {
	for _, tt := range []struct {
		offset, length int
		want           string
	}{
		{0, 2, "📌"}, {1, 1, ""}, {0, 1, ""}, {2, 1, "字"}, {2, 3, ""},
		{-1, 1, ""}, {1, -1, ""}, {2, 0, ""}, {math.MaxInt, 2, ""}, {2, math.MaxInt, ""},
	} {
		e := Entity{Offset: tt.offset, Length: tt.length}
		if got := e.Value("📌字"); got != tt.want {
			t.Fatalf("%+v returned %q, want %q", e, got, tt.want)
		}
	}
}
