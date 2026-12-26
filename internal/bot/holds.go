package bot

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"adguardbot/internal/state"
)

const maxHolds = 512

func (b *Bot) holdPath(chat int64) string {
	return fmt.Sprintf("%s.%d.%d.holds.json", b.cfg.LabelsPath, b.self.ID, chat)
}

// Only restrictions that may need an early release survive a restart.
func (b *Bot) saveHolds(chat int64) error {
	holds := make([]*review, 0)
	now := time.Now().Unix()
	for _, r := range b.reviews[chat] {
		if r.Until > now {
			holds = append(holds, r)
		}
	}
	if len(holds) > maxHolds {
		return errors.New("review hold limit reached")
	}
	return state.WriteJSON(b.holdPath(chat), holds)
}

func (b *Bot) restoreHolds() error {
	if b.cfg.ReviewMode == "off" || (b.cfg.Mode != "mute" && b.cfg.Mode != "ban") {
		return nil
	}
	now := time.Now().Unix()
	for chat, pending := range b.reviews {
		data, err := os.ReadFile(b.holdPath(chat))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		var holds []*review
		if err := json.Unmarshal(data, &holds); err != nil {
			return err
		}
		cards := make(map[int64]bool)
		for _, r := range holds {
			if r == nil || r.Card <= 0 || r.Original <= 0 || r.Actor <= 0 || r.Sent <= 0 ||
				pending[r.Original] != nil || cards[r.Card] || len(holds) > maxHolds {
				return errors.New("invalid review hold")
			}
			if r.Until <= now {
				continue
			}
			if key, err := hex.DecodeString(r.Signature); err != nil || (len(key) != 32 && r.Signature != "") {
				return errors.New("invalid review fingerprint")
			}
			r.chat, r.expires = chat, r.Until
			cards[r.Card] = true
			pending[r.Original] = r
		}
		if len(pending) < len(holds) {
			if err := b.saveHolds(chat); err != nil {
				return err
			}
		}
	}
	return nil
}
