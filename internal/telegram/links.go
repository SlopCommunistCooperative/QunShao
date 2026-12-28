package telegram

import "unicode/utf16"

func (e Entity) Value(text string) string {
	if e.Type == "text_link" {
		return e.URL
	}
	if e.Offset < 0 || e.Length <= 0 || e.Length > len(text)-e.Offset {
		return ""
	}
	// Telegram indexes UTF-16 code units, including surrogate pairs.
	start, units := -1, 0
	for i, r := range text {
		if units == e.Offset {
			start = i
		}
		if units == e.Offset+e.Length && start >= 0 {
			return text[start:i]
		}
		units += utf16.RuneLen(r)
	}
	if start >= 0 && units == e.Offset+e.Length {
		return text[start:]
	}
	return ""
}

func (m Message) EntityLinks() []string {
	var links []string
	add := func(value string) {
		if value != "" {
			links = append(links, value)
		}
	}
	collect := func(text string, entities []Entity) {
		for _, e := range entities {
			switch e.Type {
			case "url", "text_link", "mention":
				add(e.Value(text))
			}
		}
	}
	collect(m.Text, m.Entities)
	collect(m.Caption, m.CaptionEntities)
	return links
}

// Telegram supplies one action per inline button.
func (b Button) TargetURL() string {
	switch {
	case b.URL != "":
		return b.URL
	case b.LoginURL != nil:
		return b.LoginURL.URL
	case b.WebApp != nil:
		return b.WebApp.URL
	default:
		return ""
	}
}

func (m Message) Links() []string {
	links := m.EntityLinks()
	if m.ReplyMarkup != nil {
		for _, row := range m.ReplyMarkup.InlineKeyboard {
			for _, b := range row {
				if target := b.TargetURL(); target != "" {
					links = append(links, target)
				}
			}
		}
	}
	return links
}
