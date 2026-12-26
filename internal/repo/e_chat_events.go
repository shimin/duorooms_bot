package repo

type ChatEvents interface {
	ChatEventCreate(ctx Context, e *ChatEvent) error

	ChatEventsCount(ctx Context) (count int64, err error)
	ChatEventsCountByType(ctx Context, t ChatEventType) (count int64, err error)
	ChatEventsCountByChatID(ctx Context, chatID PK) (count int64, err error)
	ChatEventsCountByTypeChatID(ctx Context, t ChatEventType, chatID PK) (count int64, err error)
}

type ChatEvent struct {
	ID PK `json:"id"`

	Date Unix `json:"date"`

	ChatID PK  `json:"chat_id"`
	UserID *PK `json:"user_id"`

	Type ChatEventType `json:"type"`

	Price int64 `json:"price"`
}

type ChatEventType string

const (
	ChatEventJoined   ChatEventType = "joined"
	ChatEventRejoined ChatEventType = "rejoined"
	ChatEventMoney    ChatEventType = "money"
	ChatEventComplete ChatEventType = "complete"
	ChatEventClosed   ChatEventType = "closed"
)
