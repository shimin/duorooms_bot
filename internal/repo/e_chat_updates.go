package repo

import "gitlab.com/tehidev/go/tbot"

type ChatUpdates interface {
	ChatUpdateCreate(ctx Context, u *ChatUpdate) error

	ChatUpdatesByChatID(ctx Context, chatID PK) ([]*ChatUpdate, error)

	ChatUpdatesCount(ctx Context) (count int64, err error)
	ChatUpdatesCountByChatID(ctx Context, chatID PK) (count int64, err error)
}

type ChatUpdate struct {
	ID PK `json:"id"`

	UpdateID PK `json:"update_id"`

	Date Unix `json:"date"`

	ChatID PK  `json:"chat_id"`
	UserID *PK `json:"user_id"`

	Update *tbot.Update `json:"update"`

	MessageText string `json:"message_text"`
	Caption     string `json:"caption"`
	PhotoURL    string `json:"photo_url"`
}
