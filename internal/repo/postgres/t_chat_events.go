package postgres

import "github.com/shimin/duorooms_bot/internal/repo"

func (db *DB) ChatEventCreate(ctx Context, e *repo.ChatEvent) error {
	const q = `
		INSERT INTO chat_events (
			date, chat_id, user_id, type
		)
		VALUES
			($1,$2,$3,$4)
		RETURNING id
	`
	if e.Date == 0 {
		e.Date.SetNow()
	}
	row := db.QueryRow(
		ctx, q,
		e.Date, e.ChatID, e.UserID, e.Type,
	)
	return stack(row.Scan(&e.ID))
}

func (db *DB) ChatEventsCount(ctx Context) (count int64, err error) {
	row := db.QueryRow(ctx, "SELECT COUNT(*) FROM chat_events")
	err = stack(row.Scan(&count))
	return
}

func (db *DB) ChatEventsCountByType(ctx Context, t repo.ChatEventType) (count int64, err error) {
	row := db.QueryRow(ctx, "SELECT COUNT(*) FROM chat_events WHERE type = $1", t)
	err = stack(row.Scan(&count))
	return
}

func (db *DB) ChatEventsCountByChatID(ctx Context, chatID PK) (count int64, err error) {
	row := db.QueryRow(ctx, "SELECT COUNT(*) FROM chat_events WHERE chat_id = $1", chatID)
	err = stack(row.Scan(&count))
	return
}

func (db *DB) ChatEventsCountByTypeChatID(ctx Context, t repo.ChatEventType, chatID PK) (count int64, err error) {
	row := db.QueryRow(ctx, "SELECT COUNT(*) FROM chat_events WHERE type = $1 AND chat_id = $2", t, chatID)
	err = stack(row.Scan(&count))
	return
}
