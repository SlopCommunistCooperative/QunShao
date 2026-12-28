package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const testToken = "123:secret"

func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client := New(testToken)
	client.origin = server.URL
	return client
}

func TestAPICalls(t *testing.T) {
	ctx := context.Background()
	until := time.Now().Unix() + 3600
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("expected JSON POST, got %s %v", r.Method, r.Header)
		}
		const prefix = "/bot" + testToken + "/"
		if !strings.HasPrefix(r.URL.Path, prefix) {
			t.Error("missing bot path")
		}
		var payload struct {
			Offset      int64           `json:"offset"`
			Timeout     int             `json:"timeout"`
			Updates     []string        `json:"allowed_updates"`
			ChatID      int64           `json:"chat_id"`
			UserID      int64           `json:"user_id"`
			MessageID   int64           `json:"message_id"`
			Text        string          `json:"text"`
			Until       int64           `json:"until_date"`
			Permissions map[string]bool `json:"permissions"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		method := strings.TrimPrefix(r.URL.Path, prefix)
		if method != "getUpdates" && method != "getMe" && payload.ChatID != -1000000000012 {
			t.Errorf("wrong chat for %s", method)
		}
		result := "true"
		switch method {
		case "getMe":
			result = `{"id":42,"is_bot":true,"username":"trial_bot"}`
		case "getUpdates":
			if payload.Offset != 45 || payload.Timeout <= 0 || !slices.Equal(payload.Updates, []string{"message", "edited_message", "callback_query", "chat_member"}) {
				t.Errorf("bad polling request %+v", payload)
			}
			result = `[{"update_id":45,"message":{"message_id":51,"chat":{"id":-1000000000012},"from":{"id":22},"photo":[{"file_id":"photo"}]}},{"update_id":46,"edited_message":{"message_id":51,"edit_date":77,"sender_chat":{"id":-99},"caption":"修改"}}]`
		case "getChat":
			result = `{"id":-1000000000012,"bio":"简介","description":"介绍"}`
		case "getChatMember":
			if payload.UserID != 22 {
				t.Error("wrong member")
			}
			result = `{"status":"administrator","can_restrict_members":true,"can_delete_messages":true}`
		case "deleteMessage":
			if payload.MessageID != 51 {
				t.Error("wrong message")
			}
		case "restrictChatMember":
			canSend, ok := payload.Permissions["can_send_messages"]
			if !ok || canSend || payload.Until != until || payload.UserID != 22 {
				t.Errorf("bad restriction %+v", payload)
			}
		case "banChatMember":
			if payload.UserID != 22 {
				t.Error("wrong banned user")
			}
		case "sendMessage":
			if payload.Text != "收到" {
				t.Error("wrong text")
			}
			result = `{"message_id":52}`
		default:
			t.Error("unexpected method")
		}
		fmt.Fprintf(w, `{"ok":true,"result":%s}`, result)
	})
	const chatID = -1000000000012
	me, err := c.Me(ctx)
	if err != nil || !me.IsBot || me.ID != 42 {
		t.Fatalf("me %+v %v", me, err)
	}
	updates, err := c.Updates(ctx, 45)
	if err != nil || len(updates) != 2 || updates[0].Message.Photo[0].FileID != "photo" || updates[1].UpdateID != 46 || updates[1].EditedMessage.SenderChat.ID != -99 || updates[1].EditedMessage.Caption != "修改" {
		t.Fatalf("updates %+v %v", updates, err)
	}
	chat, err := c.Chat(ctx, chatID)
	if err != nil || chat.Bio != "简介" || chat.Description != "介绍" {
		t.Fatalf("chat %+v %v", chat, err)
	}
	member, err := c.Member(ctx, chatID, 22)
	if err != nil || member.Status != "administrator" || !member.CanRestrictMembers || !member.CanDeleteMessages {
		t.Fatalf("member %+v %v", member, err)
	}
	for _, err := range []error{c.Delete(ctx, chatID, 51), c.Mute(ctx, chatID, 22, until), c.Ban(ctx, chatID, 22), c.Send(ctx, chatID, "收到")} {
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestNoRetriesOrTokenDisclosure(t *testing.T) {
	var calls atomic.Int32
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(429)
		fmt.Fprintf(w, `{"ok":false,"error_code":429,"description":"%s","parameters":{"retry_after":13}}`, testToken)
	})
	err := c.Delete(context.Background(), -5, 7)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != 429 || RetryAfter(err) != 13*time.Second || strings.Contains(err.Error(), testToken) || calls.Load() != 1 {
		t.Fatalf("rate limit handling = %v, calls = %d", err, calls.Load())
	}
	c.origin = "http://bad\nurl"
	if _, err := c.Me(context.Background()); err == nil || strings.Contains(err.Error(), testToken) {
		t.Fatalf("invalid url: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := New(testToken).Updates(ctx, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
}

func TestRejectInvalidActionResults(t *testing.T) {
	for _, body := range []string{`{"ok":true}`, `{"ok":true,"result":false}`, `{"ok":true,"result":null}`, testToken} {
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, body) })
		if err := c.Ban(context.Background(), -5, 7); err == nil || strings.Contains(err.Error(), testToken) {
			t.Fatalf("bad response: %v", err)
		}
	}
}

func TestRejectUnsafeMute(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { t.Error("unsafe restriction sent to Telegram") })
	now := time.Now().Unix()
	for _, end := range []int64{0, now + 20, now + 367*86400} {
		if err := c.Mute(context.Background(), -5, 7, end); err == nil {
			t.Error("unsafe restriction accepted")
		}
	}
}
