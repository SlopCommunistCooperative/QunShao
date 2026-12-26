package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/makiuchi-d/gozxing"
)

var languages = regexp.MustCompile(`^[a-zA-Z0-9_]+(\+[a-zA-Z0-9_]+)*$`)

func recognize(ctx context.Context, src gozxing.LuminanceSource, lang string) (string, error) {
	if len(lang) > 64 || !languages.MatchString(lang) {
		return "", errors.New("invalid OCR language")
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "tesseract", "stdin", "stdout", "-l", lang, "--psm", "11")
	cmd.Env = []string{"OMP_THREAD_LIMIT=1"}
	if prefix := os.Getenv("TESSDATA_PREFIX"); prefix != "" {
		cmd.Env = append(cmd.Env, "TESSDATA_PREFIX="+prefix)
	}
	header := fmt.Sprintf("P5\n%d %d\n255\n", src.GetWidth(), src.GetHeight())
	cmd.Stdin = io.MultiReader(strings.NewReader(header), bytes.NewReader(src.GetMatrix()))
	var out ocrOutput
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("tesseract: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

type ocrOutput []byte

func (out *ocrOutput) Write(data []byte) (int, error) {
	if len(*out)+len(data) > 16<<10 {
		return 0, errors.New("OCR output exceeds 16 KiB")
	}
	*out = append(*out, data...)
	return len(data), nil
}
