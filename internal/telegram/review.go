package telegram

import (
	"context"
	"errors"
	"fmt"
	"html"
)

func reviewParams(chatID int64, text string, buttons [][]InlineButton) (params, error) {
	for _, row := range buttons {
		for _, button := range row {
			if len(button.Data) < 1 || len(button.Data) > 64 {
				return nil, errors.New("Telegram callback data must be 1-64 bytes")
			}
		}
	}
	if buttons == nil {
		buttons = [][]InlineButton{}
	}
	return params{
		"chat_id": chatID, "text": text,
		"link_preview_options": params{"is_disabled": true},
		"reply_markup":         params{"inline_keyboard": buttons},
	}, nil
}

func (c *Client) SendReview(ctx context.Context, chatID, replyTo, threadID int64, text string, buttons [][]InlineButton) (int64, error) {
	if replyTo <= 0 {
		return 0, errors.New("missing Telegram review target")
	}
	args, err := reviewParams(chatID, text, buttons)
	if err != nil {
		return 0, err
	}
	args["reply_parameters"] = params{"message_id": replyTo, "allow_sending_without_reply": false}
	return c.sendCard(ctx, args, threadID)
}

// A notice must still be deliverable after the original message was deleted.
func (c *Client) SendNotice(ctx context.Context, chatID, threadID, actor int64, text string, buttons [][]InlineButton) (int64, error) {
	mention := fmt.Sprintf(`<a href="tg://user?id=%d">成员 %d</a>，`, actor, actor)
	args, err := reviewParams(chatID, mention+html.EscapeString(text), buttons)
	if err != nil {
		return 0, err
	}
	args["parse_mode"] = "HTML"
	return c.sendCard(ctx, args, threadID)
}

func (c *Client) sendCard(ctx context.Context, args params, threadID int64) (int64, error) {
	if threadID > 0 {
		args["message_thread_id"] = threadID
	}
	message, err := call[Message](ctx, c, "sendMessage", args)
	if err != nil {
		return 0, err
	}
	if message.MessageID <= 0 {
		return 0, errors.New("missing Telegram review message ID")
	}
	return message.MessageID, nil
}

func (c *Client) EditReview(ctx context.Context, chatID, messageID int64, text string, buttons [][]InlineButton) error {
	args, err := reviewParams(chatID, text, buttons)
	if err != nil {
		return err
	}
	args["message_id"] = messageID
	_, err = call[Message](ctx, c, "editMessageText", args)
	return err
}

func (c *Client) Answer(ctx context.Context, queryID, text string) error {
	return c.action(ctx, "answerCallbackQuery", params{"callback_query_id": queryID, "text": text})
}

func (c *Client) Unmute(ctx context.Context, chatID, userID int64) error {
	return c.action(ctx, "restrictChatMember", params{
		"chat_id": chatID, "user_id": userID,
		"use_independent_chat_permissions": true,
		"permissions": params{
			"can_send_messages": true, "can_send_audios": true,
			"can_send_documents": true, "can_send_photos": true,
			"can_send_videos": true, "can_send_video_notes": true,
			"can_send_voice_notes": true, "can_send_polls": true,
			"can_send_other_messages": true, "can_add_web_page_previews": true,
			"can_react_to_messages": true, "can_edit_tag": true,
			"can_change_info": true, "can_invite_users": true,
			"can_pin_messages": true, "can_manage_topics": true,
		},
	})
}
