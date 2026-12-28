package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"adguardbot/internal/telegram"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestPollThroughMediaAndModeration(t *testing.T) {
	for k, v := range map[string]string{
		"BOT_TOKEN": "42:offline", "CHAT_IDS": "-9", "ML_CHAT_IDS": "-9", "MODE": "ban",
		"LABELS_PATH": filepath.Join(t.TempDir(), "labels.json"), "OCR_LANG": "", "SCAN_BIO": "true", "SCAN_IMAGES": "true",
	} {
		t.Setenv(k, v)
	}
	code, err := qrcode.NewQRCodeWriter().EncodeWithoutHint("https://example.test/login", gozxing.BarcodeFormat_QR_CODE, 256, 256)
	if err != nil {
		t.Fatal(err)
	}
	var image bytes.Buffer
	if err = png.Encode(&image, code); err != nil {
		t.Fatal(err)
	}
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	var deleted []int64
	var restrictions []string
	notices := 0
	poll := 0
	http.DefaultTransport = transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.telegram.org" {
			t.Fatalf("unexpected host %s", r.URL.Host)
		}
		var params struct {
			Text    string
			Offset  int64
			User    int64 `json:"user_id"`
			Chat    int64 `json:"chat_id"`
			Message int64 `json:"message_id"`
		}
		if r.Body != nil {
			if err := json.NewDecoder(r.Body).Decode(&params); err != nil {
				t.Fatal(err)
			}
			r.Body.Close()
		}
		result := "true"
		status := 200
		method := strings.TrimPrefix(r.URL.Path, "/bot42:offline/")
		switch method {
		case "getMe":
			result = `{"id":42,"is_bot":true,"username":"offline"}`
		case "getUpdates":
			poll++
			if poll > 1 {
				if params.Offset != 15 {
					t.Fatal(params.Offset)
				}
				status = 409
				break
			}
			result = fmt.Sprintf(`[
            {"update_id":11,"message":{"message_id":5,"date":%[1]d,"chat":{"id":-9,"type":"supergroup"},"from":{"id":7},"photo":[{"file_id":"x","width":256,"height":256}],"caption":"兼职日结"}},
            {"update_id":12,"edited_message":{"message_id":6,"edit_date":%[1]d,"chat":{"id":-9,"type":"supergroup"},"from":{"id":7},"text":"博彩代理","entities":[{"type":"text_link","url":"https://example.test"}]}},
            {"update_id":13,"message":{"message_id":7,"date":%[1]d,"chat":{"id":-9,"type":"supergroup"},"from":{"id":7},"text":"刷单返利 @example_test"}},
            {"update_id":14,"message":{"message_id":8,"date":%[1]d,"chat":{"id":-9,"type":"supergroup"},"from":{"id":7},"text":"刷单返利 @example_test"}}
            ]`, time.Now().Unix())
		case "getFile":
			result = `{"file_path":"photos/x.png"}`
		case "/file/bot42:offline/photos/x.png":
			return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(image.Bytes()))}, nil
		case "getChat":
			result = `{"id":7,"type":"private"}`
		case "getChatMember":
			if params.User == 42 {
				result = `{"user":{"id":42},"status":"administrator","can_restrict_members":true,"can_delete_messages":true}`
			} else {
				result = `{"user":{"id":7},"status":"member"}`
			}
		case "deleteMessage":
			if params.Chat != -9 {
				t.Fatal(params)
			}
			deleted = append(deleted, params.Message)
		case "sendMessage":
			notices++
			if params.Chat != -9 || !strings.Contains(params.Text, "tg://user?id=7") || (notices == 1 && !strings.Contains(params.Text, "警告")) || (notices == 2 && !strings.Contains(params.Text, "禁言")) {
				t.Fatal(params)
			}
			result = fmt.Sprintf(`{"message_id":%d}`, 100+notices)
		case "restrictChatMember", "banChatMember":
			if params.Chat != -9 || params.User != 7 {
				t.Fatal(params)
			}
			restrictions = append(restrictions, method)
		default:
			t.Fatal(method)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"ok":true,"result":` + result + `}`))}, nil
	})
	err = run(context.Background(), "", "", "", "")
	var apiErr *telegram.APIError
	if !errors.As(err, &apiErr) || apiErr.Code != 409 {
		t.Fatal(err)
	}
	if notices != 2 || !slices.Equal(deleted, []int64{5, 6, 7, 8}) || !slices.Equal(restrictions, []string{"restrictChatMember", "banChatMember"}) {
		t.Fatal(deleted, restrictions)
	}
}

func TestListGroups(t *testing.T) {
	t.Setenv("BOT_TOKEN", "42:offline")
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	http.DefaultTransport = transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/bot42:offline/getUpdates" {
			t.Fatal(r.URL.Path)
		}
		defer r.Body.Close()
		body := `{"ok":true,"result":[
          {"message":{"chat":{"type":"private","id":5}}},
          {"message":{"chat":{"type":"supergroup","id":-42},"text":"private text"}},
          {"edited_message":{"chat":{"type":"supergroup","id":-42}}},
          {"message":{"chat":{"type":"group","id":-7}}}
        ]}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	var out bytes.Buffer
	if err := listGroups(context.Background(), &out); err != nil || out.String() != "-42\n-7\n" {
		t.Fatal(out.String(), err)
	}
}
