package media

import (
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/multi/qrcode"
)

const MaxBytes = 4 << 20

type Result struct {
	QR   []string
	Text string
}

func Scan(ctx context.Context, data []byte, ocrLang string) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if len(data) > MaxBytes {
		return Result{}, errors.New("media exceeds 4 MiB")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") {
		return Result{}, errors.New("expected JPEG or PNG")
	}
	if cfg.Width > 4096 || cfg.Height > 4096 || cfg.Width*cfg.Height > 4_000_000 {
		return Result{}, errors.New("image dimensions exceed limit")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return Result{}, errors.New("image decode failed")
	}
	src := gozxing.NewLuminanceSourceFromImage(img)
	codes, qrErr := readCodes(src)
	result := Result{QR: codes}
	if ocrLang == "" || ctx.Err() != nil {
		return result, errors.Join(qrErr, ctx.Err())
	}
	result.Text, err = recognize(ctx, src, ocrLang)
	return result, errors.Join(qrErr, err)
}

func readCodes(src gozxing.LuminanceSource) (texts []string, err error) {
	defer func() {
		if recover() != nil {
			texts, err = nil, errors.New("QR scan aborted")
		}
	}()
	bitmap, err := gozxing.NewBinaryBitmap(gozxing.NewHybridBinarizer(src))
	if err != nil {
		return nil, err
	}

	// ZXing enumerates triples and its callback has no cancellation return.
	points := 0
	limit := gozxing.ResultPointCallback(func(gozxing.ResultPoint) {
		points++
		if points > 48 {
			panic("too many QR candidates")
		}
	})
	codes, err := qrcode.NewQRCodeMultiReader().DecodeMultiple(bitmap, map[gozxing.DecodeHintType]any{
		gozxing.DecodeHintType_NEED_RESULT_POINT_CALLBACK: limit,
	})
	if _, absent := err.(gozxing.NotFoundException); absent {
		return nil, nil
	}
	if err != nil {
		return nil, errors.New("QR decode failed")
	}
	for _, code := range codes {
		value := strings.TrimSpace(code.GetText())
		if value != "" && utf8.ValidString(value) && !slices.Contains(texts, value) {
			texts = append(texts, value)
			if len(texts) == 8 {
				break
			}
		}
	}
	return texts, nil
}
