package bot

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"adguardbot/internal/state"
)

// The original message ID is the idempotency key within a bot and chat.
type violation struct {
	Actor, Card, Until int64
	Signature          string
	Action             string
	Appeal             string `json:",omitempty"`
}

func (b *Bot) violationPath(chat int64) string {
	return fmt.Sprintf("%s.%d.%d.violations.json", b.cfg.LabelsPath, b.self.ID, chat)
}

func (b *Bot) restoreViolations() error {
	for chat := range b.violations {
		data, err := os.ReadFile(b.violationPath(chat))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		var records map[int64]violation
		if err := json.Unmarshal(data, &records); err != nil {
			return err
		}
		if records == nil {
			return errors.New("invalid violation history")
		}
		cards := make(map[int64]bool)
		for id, v := range records {
			hash, err := hex.DecodeString(v.Signature)
			if id <= 0 || v.Actor <= 0 || err != nil || len(hash) != 32 || v.Until < 0 ||
				(v.Action != "warn" && v.Action != "mute" && v.Action != "ban") ||
				(v.Appeal != "" && v.Appeal != "pending" && v.Appeal != "denied" && v.Appeal != "revoked") ||
				(v.Action == "ban" && v.Card != 0) || (v.Action != "ban" && (v.Card <= 0 || cards[v.Card])) {
				return errors.New("invalid violation record")
			}
			cards[v.Card] = true
		}
		b.violations[chat] = records
	}
	return nil
}

func (b *Bot) saveViolation(chat, id int64, v violation) error {
	records := b.violations[chat]
	old, exists := records[id]
	records[id] = v
	if err := state.WriteJSON(b.violationPath(chat), records); err != nil {
		if exists {
			records[id] = old
		} else {
			delete(records, id)
		}
		return err
	}
	return nil
}

func (b *Bot) strikes(chat, actor int64) int {
	count := 0
	for _, v := range b.violations[chat] {
		if v.Actor == actor && v.Appeal != "revoked" {
			count++
		}
	}
	return count
}
