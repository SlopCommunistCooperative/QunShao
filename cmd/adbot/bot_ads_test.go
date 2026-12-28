package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"adguardbot/internal/telegram"
)

func TestBotAdsDebugPolling(t *testing.T) {
	for k, v := range map[string]string{
		"BOT_TOKEN": "42:offline", "CHAT_IDS": "-9", "ML_CHAT_IDS": "-9", "BOT_ALLOWLIST": "5000000100,8000",
		"MODE": "debug", "REVIEW_MODE": "hold", "SCAN_BIO": "false", "SCAN_IMAGES": "false", "OCR_LANG": "", "MODEL_PATH": "",
		"LABELS_PATH": filepath.Join(t.TempDir(), "labels.json"),
	} {
		t.Setenv(k, v)
	}
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	replies := map[int64][]string{
		20: {"机器人 ID：5000000200", "功能按钮实际指向群邀请", "仅发复核卡"},
		21: {"机器人 ID：5000000200", "多账号按钮指向相同目标"},
		25: {"编辑", "功能按钮实际指向群邀请"},
		26: {"机器人 ID：8000", "模拟删除消息"},
	}
	http.DefaultTransport = transport(func(r *http.Request) (*http.Response, error) {
		defer r.Body.Close()
		var req struct {
			Offset int64
			Target struct {
				ID int64 `json:"message_id"`
			} `json:"reply_parameters"`
			Text string
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		status, result := 200, "true"
		switch strings.TrimPrefix(r.URL.Path, "/bot42:offline/") {
		case "getMe":
			result = `{"id":42,"is_bot":true,"username":"guardbot"}`
		case "getUpdates":
			now := time.Now().Unix()
			switch req.Offset {
			case 0:
				result = fmt.Sprintf(`[
     {"update_id":1,"message":{"message_id":20,"chat":{"id":-9,"type":"supergroup"},"date":%[1]d,"from":{"id":5000000200,"is_bot":true,"username":"query_bot"},"text":"查询成功","reply_markup":{"inline_keyboard":[[{"text":"详情","url":"https://t.me/+PrivateFixture"}]]}}},
     {"update_id":2,"message":{"message_id":21,"chat":{"id":-9,"type":"supergroup"},"date":%[1]d,"from":{"id":5},"via_bot":{"id":5000000200,"is_bot":true},"text":"已完成","reply_markup":{"inline_keyboard":[[{"text":"下载","url":"tg://join?invite=PrivateFixture"}]]}}},
     {"update_id":3,"message":{"message_id":22,"chat":{"id":-9,"type":"supergroup"},"date":%[1]d,"from":{"id":5000000100,"is_bot":true},"text":"刷单返利 @private_seller"}},
     {"update_id":4,"message":{"message_id":23,"chat":{"id":-9,"type":"supergroup"},"date":%[1]d,"from":{"id":6},"via_bot":{"id":8000,"is_bot":true},"text":"已完成","reply_markup":{"inline_keyboard":[[{"text":"查看详情","url":"https://t.me/+PrivateFixture"}]]}}},
     {"update_id":5,"message":{"message_id":24,"chat":{"id":-9,"type":"supergroup"},"date":%[1]d,"from":{"id":6},"text":"查询成功","reply_markup":{"inline_keyboard":[[{"text":"查看详情","callback_data":"https://t.me/+PrivateFixture"}]]}}},
     {"update_id":6,"message":{"message_id":25,"chat":{"id":-9,"type":"supergroup"},"date":%[1]d,"from":{"id":6},"text":"今日简报","reply_markup":{"inline_keyboard":[[{"text":"查看全文","url":"https://t.me/NewsGroup/124"}]]}}}
    ]`, now-5)
			case 7:
				result = fmt.Sprintf(`[
     {"update_id":7,"edited_message":{"message_id":25,"chat":{"id":-9,"type":"supergroup"},"date":%[1]d,"edit_date":%[1]d,"from":{"id":6},"text":"今日简报","reply_markup":{"inline_keyboard":[[{"text":"查看全文","url":"https://t.me/joinchat/PrivateFixture"}]]}}},
     {"update_id":8,"message":{"message_id":26,"chat":{"id":-9,"type":"supergroup"},"date":%[1]d,"from":{"id":7},"via_bot":{"id":8000,"is_bot":true},"text":"刷单返利 @private_seller"}}
    ]`, now)
			case 9:
				status = 409
			default:
				t.Fatal(req.Offset)
			}
		case "sendMessage":
			id := req.Target.ID
			want, found := replies[id]
			if !found || strings.Contains(req.Text, "PrivateFixture") || !strings.Contains(req.Text, "未执行处置") {
				t.Fatal(id, req.Text)
			}
			for _, s := range want {
				if !strings.Contains(req.Text, s) {
					t.Fatal(id, req.Text)
				}
			}
			delete(replies, id)
			result = `{"message_id":100}`
		default:
			t.Fatalf("unexpected method in debug mode: %s", r.URL.Path)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"ok":true,"result":` + result + `}`))}, nil
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var apiErr *telegram.APIError
	if err := run(ctx, "", "", "", ""); !errors.As(err, &apiErr) || apiErr.Code != 409 || len(replies) > 0 {
		t.Fatal(err, replies)
	}
}
