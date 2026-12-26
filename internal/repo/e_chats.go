package repo

import "gitlab.com/tehidev/go/tbot"

type Chats interface {
	ChatCreate(ctx Context, c *Chat) error

	ChatByID(ctx Context, id PK) (*Chat, error)

	ChatsList(ctx Context) ([]*Chat, error)
	ChatsByOwnerID(ctx Context, ownerID PK) ([]*Chat, error)

	ChatsCount(ctx Context) (count int64, err error)
	ChatsCountByOwnerID(ctx Context, ownerID PK) (count int64, err error)
}

type Chat struct {
	ID PK `json:"id"`

	CreatedAt Unix `json:"created_at"`

	Type        tbot.ChatType `json:"type"`
	Title       string        `json:"title"`
	Description string        `json:"description"`

	OwnerUserID PK `json:"owner_user_id"`
}
