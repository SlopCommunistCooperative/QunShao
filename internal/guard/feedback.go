package guard

import (
	"encoding/json"
	"errors"
	"os"
	"slices"

	"adguardbot/internal/state"
)

var ErrUnknown = errors.New("未找到近期消息")

type label struct {
	Signature string `json:"signature"`
	Spam      bool   `json:"spam"`
}

type Labels struct {
	path  string
	items []label
	index map[string]bool
}

func OpenLabels(path string) (*Labels, error) {
	store := &Labels{path: path, index: map[string]bool{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(data, &store.items); err != nil {
		return nil, err
	}
	for _, item := range store.items {
		store.index[item.Signature] = item.Spam
	}
	return store, nil
}

func (l *Labels) lookup(signature string) (bool, bool) {
	if l == nil {
		return false, false
	}
	spam, found := l.index[signature]
	return spam, found
}

func (l *Labels) save(item label) error {
	if l == nil {
		return errors.New("未配置纠错存储")
	}
	items := slices.DeleteFunc(slices.Clone(l.items), func(old label) bool { return old.Signature == item.Signature })
	items = append(items, item)
	if len(items) > 2048 {
		items = items[len(items)-2048:]
	}
	if err := state.WriteJSON(l.path, items); err != nil {
		return err
	}
	l.items = items
	clear(l.index)
	for _, v := range items {
		l.index[v.Signature] = v.Spam
	}
	return nil
}

func (e *Engine) Correct(id int64, spam bool) error {
	for _, r := range e.recent {
		if r.id == id {
			return e.CorrectSignature(r.signature, spam)
		}
	}
	return ErrUnknown
}

// CorrectSignature also works after a held message leaves the recent window.
func (e *Engine) CorrectSignature(signature string, spam bool) error {
	if err := e.labels.save(label{signature, spam}); err != nil {
		return err
	}
	for i := range e.recent {
		x := &e.recent[i]
		if x.signature == signature {
			x.strike = false
			x.fragment = ""
			x.target = ""
			x.decision = Decision{Action: Allow, Reasons: []string{"管理员匹配"}, BotID: x.decision.BotID}
			if spam {
				x.decision.Action = Delete
			}
		}
	}
	return nil
}
