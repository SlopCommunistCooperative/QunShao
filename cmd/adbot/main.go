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
	groups := flag.Bool("groups", false, "list group IDs from one poll without confirming updates")
	check := flag.String("check", "", "classify a local message")
	picture := flag.String("image", "", "scan a local JPEG or PNG with optional -check caption")
	replayPath := flag.String("replay", "", "replay local JSONL events, or - for stdin")
	path := flag.String("model", os.Getenv("MODEL_PATH"), "override embedded model")
	flag.Parse()
	flag.Visit(func(f *flag.Flag) {
		if (f.Name == "check" || f.Name == "replay" || f.Name == "image") && f.Value.String() == "" {
			slog.Error("expected nonempty value", "flag", f.Name)
			os.Exit(2)
		}
	})
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	var err error
	if *groups {
		if flag.NFlag() != 1 || flag.NArg() != 0 {
			err = errors.New("use -groups on its own")
		} else {
			err = listGroups(ctx, os.Stdout)
		}
	} else {
		err = run(ctx, *check, *picture, *replayPath, *path)
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		slog.Error("stopped", "error", err)
		os.Exit(1)
	}
}

func client() (*telegram.Client, error) {
	token := os.Getenv("BOT_TOKEN")
	if !strings.Contains(token, ":") || strings.ContainsAny(token, " /?#\r\n\t") {
		return nil, errors.New("missing or invalid BOT_TOKEN")
	}
	return telegram.New(token), nil
}

func listGroups(ctx context.Context, out io.Writer) error {
	api, err := client()
	if err != nil {
		return err
	}
	updates, err := api.Updates(ctx, 0)
	if err != nil {
		return err
	}
	seen := map[int64]bool{}
	for _, u := range updates {
		m := u.Message
		if m == nil {
			m = u.EditedMessage
		}
		if m == nil || (m.Chat.Type != "group" && m.Chat.Type != "supergroup") || seen[m.Chat.ID] {
			continue
		}
		seen[m.Chat.ID] = true
		if _, err = fmt.Fprintln(out, m.Chat.ID); err != nil {
			return err
		}
	}
	if len(seen) == 0 {
		return errors.New("no group in the first batch of updates")
	}
	return nil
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
	api, err := client()
	if err != nil {
		return err
	}
	app, err := bot.New(api, cfg, classifier.Score)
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
