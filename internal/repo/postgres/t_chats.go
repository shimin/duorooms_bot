package postgres

import "github.com/shimin/duorooms_bot/internal/repo"

func (db *DB) ChatCreate(ctx Context, c *repo.Chat) error {
	const q = `
		INSERT INTO chats (
			id, created_at,
			type, title, description,
			owner_user_id
		)
		VALUES
			($1,$2, $3,$4,$5, $6)
	`
	if c.CreatedAt == 0 {
		c.CreatedAt.SetNow()
	}
	_, err := db.Exec(
		ctx, q,
		c.ID, c.CreatedAt,
		c.Type, c.Title, c.Description,
		c.OwnerUserID,
	)
	return stack(err)
}

func (db *DB) ChatByID(ctx Context, id PK) (*repo.Chat, error) {
	const q = `
		SELECT
			id, created_at,
			type, title, description,
			owner_user_id
		FROM chats
		WHERE id = $1
	`
	var c repo.Chat
	row := db.QueryRow(ctx, q, id)
	err := row.Scan(
		&c.ID, &c.CreatedAt,
		&c.Type, &c.Title, &c.Description,
		&c.OwnerUserID,
	)
	if err == ErrNoRows {
		return nil, nil
	}
	return &c, stack(err)
}

func (db *DB) ChatsList(ctx Context) (chats []*repo.Chat, err error) {
	const q = `
		SELECT
			id, created_at,
			type, title, description,
			owner_user_id
		FROM chats
	`
	rows, err := db.Query(ctx, q)
	if err != nil {
		return nil, stack(err)
	}
	defer rows.Close()
	for rows.Next() {
		var c repo.Chat
		err = rows.Scan(
			&c.ID, &c.CreatedAt,
			&c.Type, &c.Title, &c.Description,
			&c.OwnerUserID,
		)
		if err != nil {
			return nil, stack(err)
		}
		chats = append(chats, &c)
	}
	return
}

func (db *DB) ChatsByOwnerID(ctx Context, ownerID PK) (chats []*repo.Chat, err error) {
	const q = `
		SELECT
			id, created_at,
			type, title, description,
			owner_user_id
		FROM chats
		WHERE owner_user_id = $1
	`
	rows, err := db.Query(ctx, q, ownerID)
	if err != nil {
		return nil, stack(err)
	}
	defer rows.Close()
	for rows.Next() {
		var c repo.Chat
		err = rows.Scan(
			&c.ID, &c.CreatedAt,
			&c.Type, &c.Title, &c.Description,
			&c.OwnerUserID,
		)
		if err != nil {
			return nil, stack(err)
		}
		chats = append(chats, &c)
	}
	return
}

func (db *DB) ChatsCount(ctx Context) (count int64, err error) {
	row := db.QueryRow(ctx, "SELECT COUNT(*) FROM chats")
	err = stack(row.Scan(&count))
	return
}

func (db *DB) ChatsCountByOwnerID(ctx Context, ownerID PK) (count int64, err error) {
	row := db.QueryRow(ctx, "SELECT COUNT(*) FROM chats WHERE owner_user_id = $1", ownerID)
	err = stack(row.Scan(&count))
	return
}
