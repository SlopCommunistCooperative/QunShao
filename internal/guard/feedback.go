package guard

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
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
	if err := os.MkdirAll(filepath.Dir(l.path), 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(l.path), ".labels-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(items)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(file.Name(), l.path); err != nil {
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
		if r.id != id {
			continue
		}
		if err := e.labels.save(label{r.signature, spam}); err != nil {
			return err
		}
		for i := range e.recent {
			x := &e.recent[i]
			if x.signature == r.signature {
				x.strike = false
				x.fragment = ""
				x.target = ""
				x.decision = Decision{Action: Allow, Reasons: []string{"管理员匹配"}}
				if spam {
					x.decision.Action = Delete
				}
			}
		}
		return nil
	}
	return ErrUnknown
}
