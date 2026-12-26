package telegram

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"strings"
	"time"
)

const MaxFileSize = 4 << 20

type file struct {
	Path string `json:"file_path"`
	Size int64  `json:"file_size"`
}

func (c *Client) Download(ctx context.Context, fileID string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	f, err := call[file](ctx, c, "getFile", params{"file_id": fileID})
	if err != nil {
		return nil, err
	}
	if f.Size < 0 || f.Size > MaxFileSize {
		return nil, errors.New("invalid Telegram file size")
	}
	if !fs.ValidPath(f.Path) || f.Path == "." || strings.ContainsAny(f.Path, "\\%?#") {
		return nil, errors.New("invalid Telegram file path")
	}
	resp, err := c.request(ctx, http.MethodGet, "/file/bot"+c.token+"/"+f.Path, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, statusError(resp)
	}
	if resp.ContentLength > MaxFileSize {
		return nil, errors.New("Telegram file too large")
	}
	return readBounded(resp.Body, MaxFileSize)
}
