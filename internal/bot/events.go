package bot

import (
	"context"

	"gitlab.com/tehidev/go/std/fstore"
	"gitlab.com/tehidev/go/tbot"

	"github.com/shimin/duorooms_bot/internal/repo"
)

type Events struct {
	ctx    context.Context
	db     repo.DB
	client *tbot.Client
}

func newEvents(ctx context.Context, db repo.DB, client *tbot.Client) *Events {
	return &Events{ctx: ctx, db: db, client: client}
}

func (e *Events) ChatJoined(chatID, userID int64) error {
	return e.db.ChatEventCreate(e.ctx, &repo.ChatEvent{
		ChatID: chatID,
		UserID: &userID,
		Type:   repo.ChatEventJoined,
	})
}

func (e *Events) ChatRejoined(chatID, userID int64) error {
	return e.db.ChatEventCreate(e.ctx, &repo.ChatEvent{
		ChatID: chatID,
		UserID: &userID,
		Type:   repo.ChatEventRejoined,
	})
}

func (e *Events) ChatComplete(chatID, userID int64) error {
	return e.db.ChatEventCreate(e.ctx, &repo.ChatEvent{
		ChatID: chatID,
		UserID: &userID,
		Type:   repo.ChatEventComplete,
	})
}

func (e *Events) ChatMoney(chatID, userID int64, price int64) error {
	return e.db.ChatEventCreate(e.ctx, &repo.ChatEvent{
		ChatID: chatID,
		UserID: &userID,
		Type:   repo.ChatEventMoney,
		Price:  price,
	})
}

func (e *Events) NewChatUpdate(from *tbot.User, chatID int64, u *tbot.Update, fStore fstore.Client) error {
	chatUpdate := &repo.ChatUpdate{
		UpdateID:    u.ID,
		ChatID:      chatID,
		Update:      u,
		MessageText: u.MessageText(),
	}
	if from != nil {
		chatUpdate.UserID = &from.ID
	}
	if u.Message != nil {
		if u.Message.Caption != "" {
			chatUpdate.Caption = u.Message.Caption
		}
		if len(u.Message.Photo) > 0 {
			if name, data, err := downloadPhoto(e.client, u.Message.Photo); err == nil {
				if link, err := fStore.PutData(e.ctx, "chat-photos", name, data); err == nil {
					chatUpdate.PhotoURL = link
				}
			}
		}
	}
	return e.db.ChatUpdateCreate(e.ctx, chatUpdate)
}
