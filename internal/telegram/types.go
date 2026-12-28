package telegram

type Update struct {
	UpdateID      int64              `json:"update_id"`
	Message       *Message           `json:"message"`
	EditedMessage *Message           `json:"edited_message"`
	CallbackQuery *CallbackQuery     `json:"callback_query"`
	ChatMember    *ChatMemberUpdated `json:"chat_member"`
}

type CallbackQuery struct {
	ID      string   `json:"id"`
	From    User     `json:"from"`
	Message *Message `json:"message"`
	Data    string   `json:"data"`
}

type InlineButton struct {
	Text string `json:"text"`
	Data string `json:"callback_data"`
}

type User struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
}

type Chat struct {
	ID          int64  `json:"id"`
	Type        string `json:"type"`
	Title       string `json:"title"`
	Username    string `json:"username"`
	Bio         string `json:"bio"`
	Description string `json:"description"`
}

type Member struct {
	User               User   `json:"user"`
	Status             string `json:"status"`
	UntilDate          int64  `json:"until_date"`
	IsMember           bool   `json:"is_member"`
	CanSendMessages    bool   `json:"can_send_messages"`
	CanRestrictMembers bool   `json:"can_restrict_members"`
	CanDeleteMessages  bool   `json:"can_delete_messages"`
}

type Message struct {
	MessageID          int64       `json:"message_id"`
	MessageThreadID    int64       `json:"message_thread_id"`
	Date               int64       `json:"date"`
	EditDate           int64       `json:"edit_date"`
	Chat               Chat        `json:"chat"`
	From               *User       `json:"from"`
	SenderChat         *Chat       `json:"sender_chat"`
	ViaBot             *User       `json:"via_bot"`
	IsAutomaticForward bool        `json:"is_automatic_forward"`
	NewChatMembers     []User      `json:"new_chat_members"`
	LeftChatMember     *User       `json:"left_chat_member"`
	Text               string      `json:"text"`
	Caption            string      `json:"caption"`
	Entities           []Entity    `json:"entities"`
	CaptionEntities    []Entity    `json:"caption_entities"`
	Photo              []PhotoSize `json:"photo"`
	Document           *Document   `json:"document"`
	Sticker            *Sticker    `json:"sticker"`
	ReplyToMessage     *Message    `json:"reply_to_message"`
	ForwardOrigin      *Origin     `json:"forward_origin"`
	ReplyMarkup        *Markup     `json:"reply_markup"`
}

type Origin struct {
	Type           string `json:"type"`
	SenderUser     *User  `json:"sender_user"`
	SenderChat     *Chat  `json:"sender_chat"`
	Chat           *Chat  `json:"chat"`
	SenderUserName string `json:"sender_user_name"`
}

type PhotoSize struct {
	FileID   string `json:"file_id"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	FileSize int64  `json:"file_size"`
}

type Document struct {
	FileID   string `json:"file_id"`
	FileName string `json:"file_name"`
	MimeType string `json:"mime_type"`
	FileSize int64  `json:"file_size"`
}

type Sticker struct {
	FileID     string `json:"file_id"`
	Emoji      string `json:"emoji"`
	IsAnimated bool   `json:"is_animated"`
	IsVideo    bool   `json:"is_video"`
}

type Entity struct {
	Type   string `json:"type"`
	Offset int    `json:"offset"`
	Length int    `json:"length"`
	URL    string `json:"url"`
	User   *User  `json:"user"`
}

type Markup struct {
	InlineKeyboard [][]Button `json:"inline_keyboard"`
}

type Button struct {
	Text     string `json:"text"`
	URL      string `json:"url"`
	LoginURL *Link  `json:"login_url"`
	WebApp   *Link  `json:"web_app"`
}

type Link struct {
	URL string `json:"url"`
}
