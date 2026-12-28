package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"adguardbot/internal/telegram"
)

func TestReviewDefaultHoldAndRelease(t *testing.T) {
	for key, value := range map[string]string{
		"BOT_TOKEN": "42:offline", "CHAT_IDS": "-9", "ML_CHAT_IDS": "", "MODE": "mute",
		"REVIEW_MODE": "", "REVIEW_MUTE_DAYS": "", "LABELS_PATH": filepath.Join(t.TempDir(), "labels.json"),
		"OCR_LANG": "", "SCAN_BIO": "false", "SCAN_IMAGES": "false",
	} {
		t.Setenv(key, value)
	}
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	var operations []string
	var until int64
	var allow string
	http.DefaultTransport = transport(func(r *http.Request) (*http.Response, error) {
		var p struct {
			Chat   int64 `json:"chat_id"`
			Offset int64
			User   int64 `json:"user_id"`
			Reply  struct {
				Message int64 `json:"message_id"`
			} `json:"reply_parameters"`
			Message int64 `json:"message_id"`
			Markup  struct {
				Keys [][]telegram.InlineButton `json:"inline_keyboard"`
			} `json:"reply_markup"`
			Until       int64 `json:"until_date"`
			Permissions map[string]bool
			Query       string `json:"callback_query_id"`
			Text        string
		}
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			t.Fatal(err)
		}
		result := "true"
		status := 200
		method := strings.TrimPrefix(r.URL.Path, "/bot42:offline/")
		switch method {
		case "getMe":
			result = `{"id":42,"is_bot":true}`
		case "getUpdates":
			switch p.Offset {
			case 0:
				result = fmt.Sprintf(`[{"update_id":11,"message":{"message_id":55,"date":%d,"chat":{"id":-9,"type":"supergroup"},"from":{"id":7},"text":"折扣 @seller"}}]`, time.Now().Unix())
			case 12:
				if allow == "" || until == 0 {
					t.Fatal("missing review card or restriction")
				}
				result = fmt.Sprintf(`[{"update_id":12,"callback_query":{"id":"click","from":{"id":8},"data":%q,"message":{"message_id":56,"date":%d,"chat":{"id":-9,"type":"supergroup"},"from":{"id":42,"is_bot":true}}}}]`, allow, time.Now().Unix())
			case 13:
				status = 409
			default:
				t.Fatal(p.Offset)
			}
		case "getChatMember":
			switch p.User {
			case 42, 8:
				result = fmt.Sprintf(`{"user":{"id":%d},"status":"administrator","can_restrict_members":true,"can_delete_messages":true}`, p.User)
			case 7:
				result = `{"user":{"id":7},"status":"member"}`
				if until != 0 {
					result = fmt.Sprintf(`{"user":{"id":7},"status":"restricted","is_member":true,"until_date":%d,"can_send_messages":false}`, until)
				}
			default:
				t.Fatal(p.User)
			}
		case "sendMessage":
			if p.Chat != -9 || p.Reply.Message != 55 || len(p.Markup.Keys) != 1 || len(p.Markup.Keys[0]) != 2 {
				t.Fatal(p)
			}
			operations = append(operations, "send")
			result = `{"message_id":56}`
		case "editMessageText":
			if p.Chat != -9 || p.Message != 56 {
				t.Fatal(p)
			}
			if len(p.Markup.Keys) > 0 {
				if len(p.Markup.Keys) != 2 || p.Markup.Keys[1][0].Text != "申诉" || len(p.Markup.Keys[0]) != 2 || !strings.Contains(p.Markup.Keys[0][0].Text, "放行") {
					t.Fatal(p)
				}
				allow = p.Markup.Keys[0][0].Data
				operations = append(operations, "held")
			} else {
				if !strings.Contains(p.Text, "解除") {
					t.Fatal(p)
				}
				operations = append(operations, "closed")
			}
			result = `{"message_id":56}`
		case "restrictChatMember":
			if p.Chat != -9 || p.User != 7 {
				t.Fatal(p)
			}
			if p.Permissions["can_send_messages"] {
				operations = append(operations, "release")
			} else {
				const duration = 5 * 60
				if remaining := p.Until - time.Now().Unix(); remaining < duration-5 || remaining > duration {
					t.Fatalf("unexpected default hold duration: %d seconds", remaining)
				}
				operations = append(operations, "mute")
				until = p.Until
			}
		case "answerCallbackQuery":
			if p.Query != "click" || !strings.Contains(p.Text, "放行") {
				t.Fatal(p)
			}
			operations = append(operations, "answer")
		default:
			t.Fatal(method)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"ok":true,"result":` + result + `}`))}, nil
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := run(ctx, "", "", "", "")
	var apiErr *telegram.APIError
	if !errors.As(err, &apiErr) || apiErr.Code != 409 || !slices.Equal(operations, []string{"send", "mute", "held", "release", "closed", "answer"}) {
		t.Fatal(operations, err)
	}
}
