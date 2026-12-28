package telegram

type ChatMemberUpdated struct {
	Chat          Chat   `json:"chat"`
	From          User   `json:"from"`
	Date          int64  `json:"date"`
	OldChatMember Member `json:"old_chat_member"`
	NewChatMember Member `json:"new_chat_member"`
}

func (m Member) ordinaryMember() bool {
	return m.Status == "member" || m.Status == "restricted" && m.IsMember
}

func (u ChatMemberUpdated) Transition() (user User, joined bool, ok bool) {
	old, next := u.OldChatMember, u.NewChatMember
	if next.User.ID <= 0 || old.User.ID != next.User.ID || old.User.IsBot || next.User.IsBot {
		return User{}, false, false
	}
	absent := old.Status == "left" || old.Status == "kicked" || old.Status == "restricted" && !old.IsMember
	if absent && next.ordinaryMember() {
		return next.User, true, true
	}
	if old.ordinaryMember() && next.Status == "left" && u.From.ID == next.User.ID && !u.From.IsBot {
		return next.User, false, true
	}
	return User{}, false, false
}
