package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"adguardbot/internal/bot"
	"adguardbot/internal/guard"
	"adguardbot/internal/media"
	"adguardbot/internal/model"
	"adguardbot/internal/telegram"
)

func main() {
	check := flag.String("check", "", "classify a local message")
	picture := flag.String("image", "", "scan a local JPEG or PNG with optional -check caption")
	replayPath := flag.String("replay", "", "replay local JSONL events, or - for stdin")
	path := flag.String("model", os.Getenv("MODEL_PATH"), "override embedded model")
	flag.Parse()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx, *check, *picture, *replayPath, *path); err != nil && !errors.Is(err, context.Canceled) {
		slog.Error("stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, check, picture, replayPath, path string) error {
	if flag.NArg() != 0 {
		return errors.New("unexpected arguments, use -help")
	}
	classifier, err := model.Load(path)
	if err != nil {
		return fmt.Errorf("load model: %w", err)
	}
	if replayPath != "" {
		if check != "" || picture != "" {
			return errors.New("use -replay on its own")
		}
		if replayPath == "-" {
			return replay(os.Stdin, os.Stdout, classifier)
		}
		input, err := os.Open(replayPath)
		if err != nil {
			return err
		}
		defer input.Close()
		return replay(input, os.Stdout, classifier)
	}
	if check != "" || picture != "" {
		ev := guard.Event{Actor: 1, Text: check}
		if picture != "" {
			file, err := os.Open(picture)
			if err != nil {
				return err
			}
			defer file.Close()
			data, err := io.ReadAll(io.LimitReader(file, media.MaxBytes+1))
			if err != nil {
				return err
			}
			result, err := media.Scan(ctx, data, os.Getenv("OCR_LANG"))
			if err != nil {
				return err
			}
			ev.OCR, ev.QR = result.Text, result.QR
		}
		return json.NewEncoder(os.Stdout).Encode(guard.New(classifier.Score, nil).Judge(ev))
	}
	cfg, err := bot.ParseSettings(os.Getenv)
	if err != nil {
		return err
	}
	token := os.Getenv("BOT_TOKEN")
	if !strings.Contains(token, ":") || strings.ContainsAny(token, " /?#\r\n\t") {
		return errors.New("missing or invalid BOT_TOKEN")
	}
	app, err := bot.New(telegram.New(token), cfg, classifier.Score)
	if err != nil {
		return err
	}
	return app.Run(ctx)
}

func replay(input io.Reader, output io.Writer, classifier *model.Model) error {
	engines := map[int64]*guard.Engine{}
	encoder := json.NewEncoder(output)
	scanner := bufio.NewScanner(input)
	scanner.Buffer(nil, 1<<20)
	line := 0
	for scanner.Scan() {
		line++
		var ev guard.Event
		if err := json.Unmarshal(scanner.Bytes(), &ev); err != nil {
			return fmt.Errorf("line %d: %w", line, err)
		}
		if ev.ID <= 0 || ev.Actor == 0 || ev.ChatID >= 0 || ev.Time <= 0 {
			return fmt.Errorf("line %d requires chat_id < 0, actor_id != 0, positive message_id and time", line)
		}
		e := engines[ev.ChatID]
		if e == nil {
			e = guard.New(classifier.Score, nil)
			engines[ev.ChatID] = e
		}
		d := e.Judge(ev)
		if d.CanEscalate {
			e.ConfirmDeletion(ev.ID)
		}
		if err := encoder.Encode(struct {
			Chat int64 `json:"chat_id"`
			ID   int64 `json:"message_id"`
			guard.Decision
		}{ev.ChatID, ev.ID, d}); err != nil {
			return err
		}
	}
	return scanner.Err()
}
