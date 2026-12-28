package bot

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"adguardbot/internal/telegram"
)

type notice struct {
	id, chat, thread, actor int64
	text                    string
	buttons                 [][]telegram.InlineButton
}

type fake struct {
	notices     []notice
	noticeFails bool
	API
	updates                                               []telegram.Update
	offsets                                               []int64
	actions                                               []string
	admin, lookupFails, noDelete, noRestrict, deleteFails bool
	bio                                                   string
	chats                                                 int
	downloads                                             []string
}

func (f *fake) SendNotice(_ context.Context, chat, thread, actor int64, text string, buttons [][]telegram.InlineButton) (int64, error) {
	if f.noticeFails {
		return 0, errors.New("notice failed")
	}
	id := int64(1000 + len(f.notices))
	f.notices = append(f.notices, notice{id, chat, thread, actor, text, buttons})
	return id, nil
}

func (f *fake) EditReview(_ context.Context, chat, id int64, text string, buttons [][]telegram.InlineButton) error {
	for i, n := range f.notices {
		if chat == n.chat && id == n.id {
			f.notices[i].text, f.notices[i].buttons = text, buttons
			return nil
		}
	}
	return errors.New("unknown notice")
}

func (f *fake) Me(context.Context) (telegram.User, error) {
	return telegram.User{ID: 90, Username: "guardbot", IsBot: true}, nil
}
func (f *fake) Updates(_ context.Context, offset int64) ([]telegram.Update, error) {
	f.offsets = append(f.offsets, offset)
	if len(f.offsets) > 1 {
		return nil, &telegram.APIError{Code: 409}
	}
	return f.updates, nil
}
func (f *fake) Member(_ context.Context, _, id int64) (telegram.Member, error) {
	m := telegram.Member{User: telegram.User{ID: id}, Status: "member"}
	if id == 90 || id == 1 || f.admin {
		m.Status = "administrator"
		m.CanDeleteMessages = !f.noDelete
		m.CanRestrictMembers = !f.noRestrict
	} else if f.lookupFails {
		return m, errors.New("unavailable")
	}
	return m, nil
}
func (f *fake) Chat(_ context.Context, id int64) (telegram.Chat, error) {
	f.chats++
	return telegram.Chat{ID: id, Bio: f.bio}, nil
}
func (f *fake) Download(_ context.Context, id string) ([]byte, error) {
	f.downloads = append(f.downloads, id)
	return nil, errors.New("offline")
}
func (f *fake) Delete(context.Context, int64, int64) error {
	f.actions = append(f.actions, "delete")
	if f.deleteFails {
		return errors.New("unavailable")
	}
	return nil
}
func (f *fake) Mute(_ context.Context, _, _, until int64) error {
	if left := until - time.Now().Unix(); left < 1795 || left > 1800 {
		return errors.New("unsafe mute")
	}
	f.actions = append(f.actions, "mute")
	return nil
}
func (f *fake) Ban(context.Context, int64, int64) error {
	f.actions = append(f.actions, "ban")
	return nil
}
func (f *fake) Send(_ context.Context, _ int64, text string) error {
	f.actions = append(f.actions, text)
	return nil
}

func example(id int64) *telegram.Message {
	return &telegram.Message{MessageID: id, Date: time.Now().Unix(), Text: "刷单返利 加我 @example_test", From: &telegram.User{ID: 5}, Chat: telegram.Chat{ID: -100, Type: "supergroup"}}
}
func run(t *testing.T, f *fake, mode string) {
	t.Helper()
	cfg := Settings{Mode: mode, LabelsPath: filepath.Join(t.TempDir(), "labels.json"), Chats: map[int64]bool{-100: false}, ScanBio: true, ScanImages: true}
	b, err := New(f, cfg, func(string) float64 { t.Fatal("unauthorized scoring"); return 0 })
	if err != nil {
		t.Fatal(err)
	}
	err = b.Run(context.Background())
	var apiErr *telegram.APIError
	if !errors.As(err, &apiErr) || apiErr.Code != 409 {
		t.Fatalf("end poll: %v", err)
	}
	if !slices.Equal(f.offsets, []int64{0, f.updates[len(f.updates)-1].UpdateID + 1}) {
		t.Fatal(f.offsets)
	}
}
func TestExecutionLimits(t *testing.T) {
	for _, tc := range []struct {
		name, mode string
		f          *fake
		want       string
	}{
		{"observe", "observe", &fake{}, ""},
		{"delete", "delete", &fake{}, "delete delete delete"},
		{"mute", "mute", &fake{}, "delete delete mute delete mute"},
		{"ban", "ban", &fake{}, "delete delete mute delete ban"},
		{"admin", "ban", &fake{admin: true}, ""},
		{"unknown", "ban", &fake{lookupFails: true}, ""},
		{"missing delete", "ban", &fake{noDelete: true}, ""},
		{"missing restrict", "ban", &fake{noRestrict: true}, "delete delete delete"},
		{"failure", "ban", &fake{deleteFails: true}, "delete delete delete"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for i := int64(1); i <= 3; i++ {
				tc.f.updates = append(tc.f.updates, telegram.Update{UpdateID: i, Message: example(i)})
			}
			run(t, tc.f, tc.mode)
			if got := strings.Join(tc.f.actions, " "); got != tc.want || tc.f.chats != 1 {
				t.Fatalf("%s (bio calls %d)", got, tc.f.chats)
			}
		})
	}
}

func TestSkipUntrustedAndAutomaticSources(t *testing.T) {
	f := &fake{}
	for i, setup := range []func(*telegram.Message){
		func(m *telegram.Message) { m.Chat.ID = -20 },
		func(m *telegram.Message) { m.Chat.Type = "private" },
		func(m *telegram.Message) { m.From = nil },
		func(m *telegram.Message) { m.From = &telegram.User{IsBot: true, ID: 90} },
		func(m *telegram.Message) { m.Date -= 500 },
		func(m *telegram.Message) { m.SenderChat = &m.Chat },
		func(m *telegram.Message) {
			m.IsAutomaticForward = true
			m.SenderChat = &telegram.Chat{ID: -42, Type: "channel"}
		},
	} {
		m := example(int64(i + 1))
		setup(m)
		f.updates = append(f.updates, telegram.Update{UpdateID: m.MessageID, Message: m})
	}
	run(t, f, "ban")
	if len(f.actions) != 0 || f.chats != 0 {
		t.Fatal(f)
	}
}

func TestEditedAndLatestOnly(t *testing.T) {
	a, b := example(1), example(2)
	b.Text = "晚安"
	aa, bb := *a, *b
	aa.Text = "下午好"
	bb.Text = "兼职日结"
	bb.Entities = []telegram.Entity{{Type: "text_link", URL: "https://example.test/job"}}
	aa.EditDate, bb.EditDate = a.Date, b.Date
	f := &fake{updates: []telegram.Update{{UpdateID: 1, Message: a}, {UpdateID: 2, EditedMessage: &aa}, {UpdateID: 3, Message: b}, {UpdateID: 4, EditedMessage: &bb}}}
	run(t, f, "ban")
	if !slices.Equal(f.actions, []string{"delete"}) {
		t.Fatal(f.actions)
	}
}

func TestChannelAndBioNeverEscalate(t *testing.T) {
	f := &fake{bio: "兼职日结 详询 @userexample"}
	for i := int64(1); i <= 6; i++ {
		m := example(i)
		if i <= 3 {
			m.Text = ""
			m.Sticker = &telegram.Sticker{}
		} else {
			m.From.IsBot = true
			m.SenderChat = &telegram.Chat{ID: -41, Type: "channel"}
		}
		f.updates = append(f.updates, telegram.Update{UpdateID: i, Message: m})
	}
	run(t, f, "ban")
	if strings.Join(f.actions, " ") != strings.TrimSpace(strings.Repeat("delete ", 6)) {
		t.Fatal(f.actions)
	}
}

func TestCaptionSurvivesDownloadFailure(t *testing.T) {
	m := example(1)
	m.Caption = "兼职日结"
	m.CaptionEntities = []telegram.Entity{{Type: "text_link", URL: "https://example.test"}}
	m.Text = ""
	m.Photo = []telegram.PhotoSize{{Width: 480, Height: 640, FileID: "small"}, {Width: 960, Height: 1280, FileID: "medium"}, {Width: 1600, Height: 1800, FileID: "large"}}
	f := &fake{updates: []telegram.Update{{UpdateID: 1, Message: m}}}
	run(t, f, "delete")
	if !slices.Equal(f.downloads, []string{"medium"}) || !slices.Equal(f.actions, []string{"delete"}) {
		t.Fatal(f)
	}
}

func TestCorrectionsRequireAdmin(t *testing.T) {
	for _, admin := range []bool{false, true} {
		cmd := example(2)
		if admin {
			cmd.From.ID = 1
		}
		cmd.Text = "/adham@guardbot 1"
		f := &fake{updates: []telegram.Update{{UpdateID: 1, Message: example(1)}, {UpdateID: 2, Message: cmd}, {UpdateID: 3, Message: example(3)}}}
		run(t, f, "ban")
		if admin {
			if len(f.actions) != 2 || !strings.Contains(f.actions[1], "撤销") {
				t.Fatal(f.actions)
			}
		} else if !slices.Equal(f.actions, []string{"delete", "delete", "mute"}) {
			t.Fatal(f.actions)
		}
	}
}

func TestSettings(t *testing.T) {
	env := map[string]string{"CHAT_IDS": "-15, -16", "ML_CHAT_IDS": "-16"}
	get := func(k string) string { return env[k] }
	cfg, err := ParseSettings(get)
	if err != nil || cfg.Mode != "observe" || !cfg.Chats[-16] || cfg.Chats[-15] || !cfg.ScanBio || !cfg.ScanImages {
		t.Fatal(cfg, err)
	}
	for k, v := range map[string]string{"ML_CHAT_IDS": "-17", "MODE": "enforce", "CHAT_IDS": "1", "SCAN_BIO": "off", "OCR_LANG": "-file"} {
		original := env[k]
		env[k] = v
		if _, err = ParseSettings(get); err == nil {
			t.Fatalf("accepted invalid %s", k)
		}
		env[k] = original
	}
}

func TestFeedbackDistinguishesBlankMedia(t *testing.T) {
	sticker := func(id int64, key string) *telegram.Message {
		m := example(id)
		m.Text = ""
		m.Sticker = &telegram.Sticker{FileID: key}
		return m
	}
	cmd := example(2)
	cmd.From.ID = 1
	cmd.Text = "/adspam"
	cmd.ReplyToMessage = sticker(1, "first")
	f := &fake{updates: []telegram.Update{
		{UpdateID: 1, Message: cmd.ReplyToMessage},
		{UpdateID: 2, Message: cmd},
		{UpdateID: 3, Message: sticker(3, "second")},
		{UpdateID: 4, Message: sticker(4, "first")},
	}}
	run(t, f, "delete")
	if len(f.actions) != 2 || f.actions[1] != "delete" {
		t.Fatal(f.actions)
	}
}

func TestGroupIsolation(t *testing.T) {
	f := &fake{}
	cfg := Settings{Mode: "observe", ScanBio: true, Chats: map[int64]bool{-100: false, -200: true}, LabelsPath: filepath.Join(t.TempDir(), "labels.json")}
	scores := 0
	b, err := New(f, cfg, func(string) float64 { scores++; return 0 })
	if err != nil {
		t.Fatal(err)
	}
	m := example(1)
	if err = b.handle(context.Background(), m, false); err != nil || scores != 0 {
		t.Fatal(err, scores)
	}
	m.Chat.ID = -200
	if err = b.handle(context.Background(), m, false); err != nil || scores == 0 || f.chats != 2 {
		t.Fatal(err, scores, f.chats)
	}
}
