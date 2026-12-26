package postgres

import "github.com/shimin/duorooms_bot/internal/repo"

func (db *DB) ChatUpdateCreate(ctx Context, u *repo.ChatUpdate) error {
	const q = `
		INSERT INTO chat_updates (
			update_id, date, chat_id, user_id, update, message_text, caption, photo_url
		)
		VALUES
			($1,$2,$3,$4,$5,$6,$7,$8)
		RETURNING id
	`
	if u.Date == 0 {
		u.Date.SetNow()
	}
	row := db.QueryRow(
		ctx, q,
		u.UpdateID, u.Date, u.ChatID, u.UserID, u.Update, u.MessageText, u.Caption, u.PhotoURL,
	)
	return stack(row.Scan(&u.ID))
}

func (db *DB) ChatUpdatesByChatID(ctx Context, chatID PK) (updates []*repo.ChatUpdate, err error) {
	const q = `
		SELECT
			id, update_id, date, chat_id, user_id, update, message_text, caption, photo_url
		FROM chat_updates
		WHERE chat_id = $1
		ORDER BY date ASC
	`
	rows, err := db.Query(ctx, q, chatID)
	if err != nil {
		return nil, stack(err)
	}
	defer rows.Close()
	for rows.Next() {
		var u repo.ChatUpdate
		err = rows.Scan(
			&u.ID, &u.UpdateID, &u.Date, &u.ChatID, &u.UserID, &u.Update, &u.MessageText, &u.Caption, &u.PhotoURL,
		)
		if err != nil {
			return nil, stack(err)
		}
		updates = append(updates, &u)
	}
	return
}

func (db *DB) ChatUpdatesCount(ctx Context) (count int64, err error) {
	row := db.QueryRow(ctx, "SELECT COUNT(*) FROM chat_updates")
	err = stack(row.Scan(&count))
	return
}

func (db *DB) ChatUpdatesCountByChatID(ctx Context, chatID PK) (count int64, err error) {
	row := db.QueryRow(ctx, "SELECT COUNT(*) FROM chat_updates WHERE chat_id = $1", chatID)
	err = stack(row.Scan(&count))
	return
}
