package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func TestReviewUpdatesAndMember(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bot" + testToken + "/getUpdates":
			io.WriteString(w, `{"ok":true,"result":[
				{"update_id":201,"callback_query":{"id":"abc","from":{"id":29},"data":"review:allow",
					"message":{"message_id":18,"message_thread_id":2,"chat":{"id":-1000123456789}}}},
				{"update_id":202,"callback_query":{"id":"def","from":{"id":31},"inline_message_id":"inline","data":"other"}}
			]}`)
		case "/bot" + testToken + "/getChatMember":
			io.WriteString(w, `{"ok":true,"result":{"status":"restricted","is_member":true,"can_send_messages":true,"until_date":2000000123}}`)
		default:
			t.Error("unexpected API method")
		}
	})
	ctx := context.Background()
	updates, err := client.Updates(ctx, 201)
	if err != nil || len(updates) != 2 {
		t.Fatalf("updates = %+v, %v", updates, err)
	}
	query := updates[0].CallbackQuery
	if query == nil || query.ID != "abc" || query.From.ID != 29 || query.Data != "review:allow" || query.Message == nil {
		t.Fatalf("callback = %+v", query)
	}
	if msg := query.Message; msg.MessageID != 18 || msg.MessageThreadID != 2 || msg.Chat.ID != -1000123456789 {
		t.Fatalf("callback message = %+v", msg)
	}
	if inline := updates[1].CallbackQuery; inline == nil || inline.Message != nil {
		t.Fatalf("inline callback = %+v", inline)
	}
	member, err := client.Member(ctx, query.Message.Chat.ID, 61)
	if err != nil || member.UntilDate != 2000000123 || !member.IsMember || !member.CanSendMessages {
		t.Fatalf("member = %+v, %v", member, err)
	}
}

func reviewRequest(t *testing.T, method, body, result string) *Client {
	t.Helper()
	var want map[string]any
	if err := json.Unmarshal([]byte(body), &want); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	t.Cleanup(func() {
		if calls.Load() != 1 {
			t.Errorf("expected one %s call, got %d", method, calls.Load())
		}
	})
	return newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var got map[string]any
		if r.URL.Path != "/bot"+testToken+"/"+method || json.NewDecoder(r.Body).Decode(&got) != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("expected %s %s, got %s %v", method, body, r.URL.Path, got)
		}
		fmt.Fprintf(w, `{"ok":true,"result":%s}`, result)
	})
}

func TestReviewRequests(t *testing.T) {
	ctx := context.Background()
	buttons := [][]InlineButton{{{Text: "放行", Data: "allow"}, {Text: "广告", Data: "spam"}}}
	const keyboard = `{"inline_keyboard":[[{"text":"放行","callback_data":"allow"},{"text":"广告","callback_data":"spam"}]]}`
	const message = `{"message_id":18}`
	for _, threadID := range []int64{0, 2} {
		thread := ""
		if threadID != 0 {
			thread = `"message_thread_id":2,`
		}
		client := reviewRequest(t, "sendMessage", `{`+thread+`
			"chat_id":-1000123456789,"text":"请审核","link_preview_options":{"is_disabled":true},
			"reply_parameters":{"message_id":7,"allow_sending_without_reply":false},
			"reply_markup":`+keyboard+`}`, message)
		id, err := client.SendReview(ctx, -1000123456789, 7, threadID, "请审核", buttons)
		if err != nil || id != 18 {
			t.Fatalf("SendReview = %d, %v", id, err)
		}
	}
	for _, tc := range []struct {
		buttons [][]InlineButton
		markup  string
	}{
		{buttons, keyboard},
		{nil, `{"inline_keyboard":[]}`},
		{[][]InlineButton{}, `{"inline_keyboard":[]}`},
	} {
		client := reviewRequest(t, "editMessageText", `{
			"chat_id":-1000123456789,"message_id":18,"text":"更新","link_preview_options":{"is_disabled":true},
			"reply_markup":`+tc.markup+`}`, message)
		if err := client.EditReview(ctx, -1000123456789, 18, "更新", tc.buttons); err != nil {
			t.Fatal(err)
		}
	}
	client := reviewRequest(t, "answerCallbackQuery", `{"callback_query_id":"abc","text":"已放行"}`, "true")
	if err := client.Answer(ctx, "abc", "已放行"); err != nil {
		t.Fatal(err)
	}
}

func TestUnmuteLiftsAllRestrictions(t *testing.T) {
	client := reviewRequest(t, "restrictChatMember", `{
		"chat_id":-1000123456789,"user_id":61,"use_independent_chat_permissions":true,
		"permissions":{
			"can_send_messages":true,"can_send_audios":true,"can_send_documents":true,
			"can_send_photos":true,"can_send_videos":true,"can_send_video_notes":true,
			"can_send_voice_notes":true,"can_send_polls":true,"can_send_other_messages":true,
			"can_add_web_page_previews":true,"can_change_info":true,"can_invite_users":true,
			"can_pin_messages":true,"can_manage_topics":true,"can_react_to_messages":true,"can_edit_tag":true
		}
	}`, "true")
	if err := client.Unmute(context.Background(), -1000123456789, 61); err != nil {
		t.Fatal(err)
	}
}

func TestRejectUnboundReview(t *testing.T) {
	ctx := context.Background()
	var calls atomic.Int32
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(400)
			io.WriteString(w, `{"ok":false,"error_code":400,"description":"reply message not found"}`)
			return
		}
		io.WriteString(w, `{"ok":true,"result":{"message_id":0}}`)
	})
	buttons := [][]InlineButton{{{Text: "放行", Data: strings.Repeat("a", 64)}}}
	if _, err := client.SendReview(ctx, -9, 0, 0, "审核", buttons); err == nil {
		t.Error("accepted a missing reply target")
	}
	var apiErr *APIError
	if _, err := client.SendReview(ctx, -9, 1, 0, "审核", buttons); !errors.As(err, &apiErr) || apiErr.Code != 400 || calls.Load() != 1 {
		t.Fatalf("missing target: %v, calls = %d", err, calls.Load())
	}
	if _, err := client.SendReview(ctx, -9, 1, 0, "审核", buttons); err == nil {
		t.Error("accepted a missing review message ID")
	}
	for _, data := range []string{"", strings.Repeat("中", 22)} {
		buttons[0][0].Data = data
		if err := client.EditReview(ctx, -9, 1, "审核", buttons); err == nil || calls.Load() != 2 {
			t.Errorf("invalid callback: %v, calls = %d", err, calls.Load())
		}
	}
}

func TestNoticeAfterDeletion(t *testing.T) {
	client := reviewRequest(t, "sendMessage", `{
		"chat_id":-9,"message_thread_id":12,"parse_mode":"HTML",
		"text":"<a href=\"tg://user?id=7\">成员 7</a>，警告 &lt;1&gt;",
		"link_preview_options":{"is_disabled":true},
		"reply_markup":{"inline_keyboard":[[{"text":"申诉","callback_data":"appeal:open"}]]}
	}`, `{"message_id":80}`)
	id, err := client.SendNotice(context.Background(), -9, 12, 7, "警告 <1>", [][]InlineButton{{{Text: "申诉", Data: "appeal:open"}}})
	if err != nil || id != 80 {
		t.Fatal(id, err)
	}
}
