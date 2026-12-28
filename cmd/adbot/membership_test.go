package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"adguardbot/internal/telegram"
)

func TestMembershipDebugPolling(t *testing.T) {
	dir := t.TempDir()
	for k, v := range map[string]string{
		"BOT_TOKEN": "42:offline", "CHAT_IDS": "-9", "MODE": "debug", "REVIEW_MODE": "hold",
		"ML_CHAT_IDS": "", "SCAN_BIO": "false", "SCAN_IMAGES": "false", "OCR_LANG": "", "MODEL_PATH": "",
		"LABELS_PATH": filepath.Join(dir, "labels.json"),
	} {
		t.Setenv(k, v)
	}
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	var notices []string
	var replies []int64
	http.DefaultTransport = transport(func(r *http.Request) (*http.Response, error) {
		defer r.Body.Close()
		var p struct {
			Offset  int64
			Updates []string `json:"allowed_updates"`
			Chat    int64    `json:"chat_id"`
			Text    string
			Reply   struct {
				ID int64 `json:"message_id"`
			} `json:"reply_parameters"`
			Markup struct {
				Keys [][]telegram.InlineButton `json:"inline_keyboard"`
			} `json:"reply_markup"`
		}
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			t.Fatal(err)
		}
		method := strings.TrimPrefix(r.URL.Path, "/bot42:offline/")
		status := 200
		result := "true"
		switch method {
		case "getMe":
			result = `{"id":42,"is_bot":true,"username":"offline"}`
		case "getUpdates":
			if !slices.Contains(p.Updates, "chat_member") {
				t.Fatal(p.Updates)
			}
			now := time.Now().Unix()
			switch p.Offset {
			case 0:
				result = fmt.Sprintf(`[
				 {"update_id":51,"message":{"message_id":101,"date":%[1]d,"chat":{"id":-9,"type":"supergroup"},"from":{"id":1},"new_chat_members":[{"id":8,"first_name":"日赚千元 私聊 @private_seller"}]}},
				 {"update_id":52,"chat_member":{"chat":{"id":-9,"type":"supergroup"},"date":%[1]d,"from":{"id":1},"old_chat_member":{"status":"left","user":{"id":8}},"new_chat_member":{"status":"member","user":{"id":8,"first_name":"日赚千元 私聊 @private_seller"}}}}
				]`, now-6)
			case 53:
				result = fmt.Sprintf(`[
				 {"update_id":53,"message":{"message_id":102,"date":%[1]d,"chat":{"id":-9,"type":"supergroup"},"from":{"id":8},"left_chat_member":{"id":8}}},
				 {"update_id":54,"message":{"message_id":103,"date":%[1]d,"chat":{"id":-9,"type":"supergroup"},"from":{"id":1},"new_chat_members":[{"id":9,"first_name":"兼职日结1"},{"id":10,"first_name":"兼职日结2"},{"id":11,"first_name":"兼职日结3"}]}}
				]`, now)
			case 55:
				status = 409
			default:
				t.Fatal(p.Offset)
			}
		case "sendMessage":
			if p.Chat != -9 || len(p.Markup.Keys) != 0 || strings.Contains(p.Text, "private_seller") || !strings.Contains(p.Text, "未执行处置") {
				t.Fatal(p)
			}
			replies = append(replies, p.Reply.ID)
			if p.Reply.ID == 102 {
				status = 400
				break
			}
			notices = append(notices, p.Text)
			result = `{"message_id":777}`
		default:
			t.Fatalf("unexpected operation in debug mode %s", method)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"ok":true,"result":` + result + `}`))}, nil
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := run(ctx, "", "", "", "")
	var apiErr *telegram.APIError
	if !errors.As(err, &apiErr) || apiErr.Code != 409 {
		t.Fatal(err)
	}
	if !slices.Equal(replies, []int64{101, 102, 0, 103}) || len(notices) != 3 {
		t.Fatal(replies, notices)
	}
	for i, reason := range []string{"入群昵称", "入群秒退", "多账号使用相似"} {
		if !strings.Contains(notices[i], reason) {
			t.Fatal(notices[i])
		}
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
}
