package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

type Client struct {
	origin string
	token  string
	http   *http.Client
}

func New(token string) *Client {
	return &Client{
		origin: "https://api.telegram.org",
		token:  token,
		http: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

type APIError struct {
	Code       int
	RetryAfter int
}

func (e *APIError) Error() string {
	return fmt.Sprintf("Telegram API error %d", e.Code)
}

func RetryAfter(err error) time.Duration {
	var result *APIError
	if errors.As(err, &result) && result.RetryAfter > 0 && result.RetryAfter <= 1<<31-1 {
		return time.Duration(result.RetryAfter) * time.Second
	}
	return 0
}

type params map[string]any

type response[T any] struct {
	OK         bool `json:"ok"`
	Result     *T   `json:"result"`
	Code       int  `json:"error_code"`
	Parameters struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
}

func call[T any](ctx context.Context, c *Client, method string, args params) (T, error) {
	var zero T
	timeout := 8 * time.Second
	if method == "getUpdates" {
		timeout = 35 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	body, err := json.Marshal(args)
	if err != nil {
		return zero, err
	}
	resp, err := c.request(ctx, http.MethodPost, "/bot"+c.token+"/"+method, bytes.NewReader(body))
	if err != nil {
		return zero, err
	}
	defer resp.Body.Close()
	data, err := readBounded(resp.Body, 8<<20)
	if err != nil {
		return zero, err
	}
	var envelope response[T]
	if err := json.Unmarshal(data, &envelope); err != nil && resp.StatusCode == http.StatusOK {
		return zero, errors.New("invalid Telegram response")
	}
	if resp.StatusCode != http.StatusOK || !envelope.OK {
		apiErr := statusError(resp)
		if envelope.Code != 0 {
			apiErr.Code = envelope.Code
		}
		if envelope.Parameters.RetryAfter > 0 {
			apiErr.RetryAfter = envelope.Parameters.RetryAfter
		}
		return zero, apiErr
	}
	if envelope.Result == nil {
		return zero, errors.New("missing Telegram result")
	}
	return *envelope.Result, nil
}

func statusError(resp *http.Response) *APIError {
	after, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
	return &APIError{Code: resp.StatusCode, RetryAfter: after}
}

func (c *Client) request(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	// net/http errors can contain the complete token-bearing URL.
	req, err := http.NewRequestWithContext(ctx, method, c.origin+path, body)
	if err != nil {
		return nil, errors.New("invalid Telegram request URL")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("Telegram connection failed")
	}
	return resp, nil
}

func readBounded(body io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return nil, errors.New("incomplete Telegram response")
	}
	if int64(len(data)) > limit {
		return nil, errors.New("Telegram response exceeds size limit")
	}
	return data, nil
}

func (c *Client) Me(ctx context.Context) (User, error) {
	return call[User](ctx, c, "getMe", params{})
}

func (c *Client) Updates(ctx context.Context, offset int64) ([]Update, error) {
	return call[[]Update](ctx, c, "getUpdates", params{
		"offset": offset, "limit": 30, "timeout": 25,
		"allowed_updates": []string{"message", "edited_message", "callback_query", "chat_member"},
	})
}

func (c *Client) Chat(ctx context.Context, id int64) (Chat, error) {
	return call[Chat](ctx, c, "getChat", params{"chat_id": id})
}

func (c *Client) Member(ctx context.Context, chatID, userID int64) (Member, error) {
	return call[Member](ctx, c, "getChatMember", params{"chat_id": chatID, "user_id": userID})
}

func (c *Client) action(ctx context.Context, method string, args params) error {
	ok, err := call[bool](ctx, c, method, args)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("Telegram rejected action")
	}
	return nil
}

func (c *Client) Delete(ctx context.Context, chatID, messageID int64) error {
	return c.action(ctx, "deleteMessage", params{"chat_id": chatID, "message_id": messageID})
}

func (c *Client) Mute(ctx context.Context, chatID, userID, untilUnix int64) error {
	// Telegram treats durations below 30 seconds or above 366 days as permanent.
	now := time.Now().Unix()
	if untilUnix < now+45 || untilUnix > now+365*86400 {
		return errors.New("unsafe Telegram mute duration")
	}
	return c.action(ctx, "restrictChatMember", params{
		"chat_id": chatID, "user_id": userID, "until_date": untilUnix,
		"permissions":                      params{"can_send_messages": false},
		"use_independent_chat_permissions": true,
	})
}

func (c *Client) Ban(ctx context.Context, chatID, userID int64) error {
	return c.action(ctx, "banChatMember", params{"chat_id": chatID, "user_id": userID})
}

func (c *Client) Send(ctx context.Context, chatID int64, text string) error {
	_, err := call[Message](ctx, c, "sendMessage", params{
		"chat_id": chatID, "text": text,
		"link_preview_options": params{"is_disabled": true},
	})
	return err
}
