package bot

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

const defaultReviewDays = 30

type Settings struct {
	Chats        map[int64]bool
	BotAllowlist map[int64]bool
	Mode         string
	ReviewMode   string
	ReviewDays   int
	OCRLang      string
	LabelsPath   string
	ScanImages   bool
	ScanBio      bool
}

func (s Settings) canModerate() bool {
	return s.Mode == "delete" || s.Mode == "mute" || s.Mode == "ban"
}

func ParseSettings(get func(string) string) (Settings, error) {
	s := Settings{Chats: map[int64]bool{}, Mode: get("MODE"), OCRLang: get("OCR_LANG"), LabelsPath: get("LABELS_PATH")}
	if s.LabelsPath == "" {
		s.LabelsPath = "var/labels.json"
	}
	switch s.Mode {
	case "":
		s.Mode = "observe"
	case "observe", "debug", "delete", "mute", "ban":
	default:
		return s, errors.New("MODE must be observe, debug, delete, mute or ban")
	}
	s.ReviewMode = get("REVIEW_MODE")
	switch s.ReviewMode {
	case "":
		s.ReviewMode = "hold"
	case "off", "buttons", "hold":
	default:
		return s, errors.New("REVIEW_MODE must be off, buttons or hold")
	}
	s.ReviewDays = defaultReviewDays
	if value := get("REVIEW_MUTE_DAYS"); value != "" {
		days, err := strconv.Atoi(value)
		if err != nil || days < 1 || days > 365 {
			return s, errors.New("REVIEW_MUTE_DAYS must be between 1 and 365")
		}
		s.ReviewDays = days
	}
	for _, key := range []string{"CHAT_IDS", "ML_CHAT_IDS"} {
		value := get(key)
		if key == "ML_CHAT_IDS" && value == "" {
			continue
		}
		for _, item := range strings.Split(value, ",") {
			id, err := strconv.ParseInt(strings.TrimSpace(item), 10, 64)
			if err != nil || id >= 0 {
				return s, fmt.Errorf("%s requires negative group IDs", key)
			}
			if _, ok := s.Chats[id]; key == "ML_CHAT_IDS" && !ok {
				return s, errors.New("ML_CHAT_IDS must be a subset of CHAT_IDS")
			}
			s.Chats[id] = key == "ML_CHAT_IDS"
		}
	}
	if value := strings.TrimSpace(get("BOT_ALLOWLIST")); value != "" {
		allowed := make(map[int64]bool)
		for _, item := range strings.Split(value, ",") {
			id, err := strconv.ParseUint(strings.TrimSpace(item), 10, 63)
			if err != nil || id == 0 {
				return s, errors.New("BOT_ALLOWLIST requires comma-separated positive numeric bot IDs")
			}
			allowed[int64(id)] = true
		}
		s.BotAllowlist = allowed
	}
	if s.OCRLang != "" && (get("ML_CHAT_IDS") == "" || len(s.OCRLang) > 64 || !regexp.MustCompile(`^[a-zA-Z0-9_]+(\+[a-zA-Z0-9_]+)*$`).MatchString(s.OCRLang)) {
		return s, errors.New("OCR_LANG requires valid language names and ML_CHAT_IDS")
	}
	for key, dst := range map[string]*bool{"SCAN_IMAGES": &s.ScanImages, "SCAN_BIO": &s.ScanBio} {
		switch get(key) {
		case "", "true":
			*dst = true
		case "false":
		default:
			return s, fmt.Errorf("%s must be true or false", key)
		}
	}
	return s, nil
}
