package telegram

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestDownload(t *testing.T) {
	for _, tt := range []struct {
		name, path string
		size       int
		download   bool
	}{
		{"normal", "photos/file_1.jpg", 4, true},
		{"missing", "", 0, false},
		{"oversize", "photos/too_large.jpg", MaxFileSize + 1, false},
		{"traversal", "photos/../private", 0, false},
		{"escape", "%2e%2e/private", 0, false},
		{"absolute", "/etc/passwd", 0, false},
		{"remote", "https://example.org", 0, false},
		{"chunked", "photos/large.jpg", 0, true},
		{"redirect", "photos/redirect.jpg", 0, true},
		{"rate", "photos/rate.jpg", 0, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/bot"+testToken+"/getFile" {
					var input map[string]string
					if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input["file_id"] != "sample" {
						t.Error("missing file identifier")
					}
					fmt.Fprintf(w, `{"ok":true,"result":{"file_path":%q,"file_size":%d}}`, tt.path, tt.size)
					return
				}
				if !tt.download || r.URL.Path != "/file/bot"+testToken+"/"+tt.path || r.Method != http.MethodGet {
					t.Error("unexpected download")
					w.WriteHeader(400)
					return
				}
				switch tt.name {
				case "chunked":
					w.(http.Flusher).Flush()
					fmt.Fprint(w, strings.Repeat("x", MaxFileSize+1))
				case "redirect":
					http.Redirect(w, r, "/other", http.StatusFound)
				case "rate":
					w.Header().Set("Retry-After", "8")
					w.WriteHeader(429)
					fmt.Fprint(w, testToken)
				default:
					fmt.Fprint(w, "file")
				}
			})
			data, err := c.Download(context.Background(), "sample")
			if tt.name == "normal" {
				if err != nil || string(data) != "file" {
					t.Fatalf("download = %q %v", data, err)
				}
				return
			}
			if len(data) > 0 || err == nil || strings.Contains(err.Error(), testToken) {
				t.Fatalf("unsafe download: %d bytes, %v", len(data), err)
			}
			if tt.name == "rate" && RetryAfter(err) != 8*time.Second {
				t.Error("missing Retry-After")
			}
		})
	}
}
