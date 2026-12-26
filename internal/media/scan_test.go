package media_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"adguardbot/internal/media"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

const target = "https://t.me/sample_user"

func qr(t testing.TB, payload string) image.Image {
	t.Helper()
	code, err := qrcode.NewQRCodeWriter().EncodeWithoutHint(payload, gozxing.BarcodeFormat_QR_CODE, 256, 256)
	if err != nil {
		t.Fatal(err)
	}
	return code
}

func asPNG(t testing.TB, src image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestScanCodes(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	code := qr(t, target)
	var compressed bytes.Buffer
	if err := jpeg.Encode(&compressed, code, nil); err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{asPNG(t, code), compressed.Bytes()} {
		got, err := media.Scan(context.Background(), data, "")
		if err != nil || !slices.Equal(got.QR, []string{target}) || got.Text != "" {
			t.Fatalf("scan %v, error %v", got, err)
		}
	}
}

func TestScanMultiple(t *testing.T) {
	im := image.NewGray(image.Rect(0, 0, 512, 256))
	draw.Draw(im, im.Bounds(), qr(t, target), image.Point{}, draw.Src)
	draw.Draw(im, image.Rect(256, 0, 512, 256), qr(t, "example"), image.Point{}, draw.Src)
	got, err := media.Scan(context.Background(), asPNG(t, im), "")
	if err != nil || !slices.Contains(got.QR, target) || !slices.Contains(got.QR, "example") {
		t.Fatalf("scan %v, error %v", got, err)
	}
}

func TestImageLimits(t *testing.T) {
	small := asPNG(t, image.NewGray(image.Rect(0, 0, 100, 100)))
	if got, err := media.Scan(context.Background(), small, ""); err != nil || len(got.QR) != 0 {
		t.Fatalf("blank scan %v, error %v", got, err)
	}
	for name, data := range map[string][]byte{
		"unknown":   []byte("not an image"),
		"truncated": small[:len(small)-20],
		"large":     append(small, make([]byte, media.MaxBytes)...),
		"wide":      asPNG(t, image.NewGray(image.Rect(0, 0, 5000, 1))),
		"dense":     asPNG(t, image.NewGray(image.Rect(0, 0, 2100, 2100))),
	} {
		if _, err := media.Scan(context.Background(), data, ""); err == nil {
			t.Errorf("accepted %s image", name)
		}
	}
}

func TestOCRFailureRetainsCodes(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	data := asPNG(t, qr(t, target))
	for _, lang := range []string{"chi_sim", "--help", "eng+../../file"} {
		got, err := media.Scan(context.Background(), data, lang)
		if err == nil || got.Text != "" || !slices.Equal(got.QR, []string{target}) {
			t.Fatalf("scan %v, error %v", got, err)
		}
	}
}

func fakeOCR(t *testing.T, script string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("requires POSIX sh")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tesseract"), []byte("#!/bin/sh\n"+script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestOCRProcess(t *testing.T) {
	t.Setenv("BOT_TOKEN", "test-secret")
	fakeOCR(t, `set -eu
test "$*" = "stdin stdout -l chi_sim+eng --psm 11"
test -z "${BOT_TOKEN-}"
test "$OMP_THREAD_LIMIT" = 1
read -r header
test "$header" = P5
/bin/cat >/dev/null
echo "扫码进群"`)
	data := asPNG(t, qr(t, target))
	got, err := media.Scan(context.Background(), data, "chi_sim+eng")
	if err != nil || got.Text != "扫码进群" || !slices.Equal(got.QR, []string{target}) {
		t.Fatalf("scan %v, error %v", got, err)
	}
}

func TestOCRDeadline(t *testing.T) {
	fakeOCR(t, "exec /bin/sleep 10")
	data := asPNG(t, qr(t, target))
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	got, err := media.Scan(ctx, data, "chi_sim")
	if !errors.Is(err, context.DeadlineExceeded) || !slices.Equal(got.QR, []string{target}) {
		t.Fatalf("scan %v, error %v", got, err)
	}
}

func BenchmarkScanQR(b *testing.B) {
	data := asPNG(b, qr(b, target))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		got, err := media.Scan(context.Background(), data, "")
		if err != nil || !slices.Contains(got.QR, target) {
			b.Fatalf("scan %v, error %v", got, err)
		}
	}
}

func TestDenseQRPatterns(t *testing.T) {
	im := image.NewGray(image.Rect(0, 0, 256*5, 256*5))
	code := qr(t, target)
	for y := 0; y < 5; y++ {
		for x := 0; x < 5; x++ {
			draw.Draw(im, code.Bounds().Add(image.Pt(x*256, y*256)), code, image.Point{}, draw.Src)
		}
	}
	if _, err := media.Scan(context.Background(), asPNG(t, im), ""); err == nil {
		t.Fatal("dense QR patterns must abort early")
	}
}

func TestChineseOCR(t *testing.T) {
	if os.Getenv("RUN_OCR_TEST") != "1" {
		t.Skip("requires tesseract with chi_sim and eng")
	}
	data, err := os.ReadFile("testdata/poster.png")
	if err != nil {
		t.Fatal(err)
	}
	got, err := media.Scan(context.Background(), data, "chi_sim+eng")
	if err != nil || !strings.Contains(strings.Join(strings.Fields(got.Text), ""), "扫码进群免费领取红包") {
		t.Fatalf("OCR %q, error %v", got.Text, err)
	}
	t.Logf("OCR %q", got.Text)
}
