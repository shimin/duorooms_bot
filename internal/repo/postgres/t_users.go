package postgres

import "github.com/shimin/duorooms_bot/internal/repo"

func (db *DB) UserCreate(ctx Context, u *repo.User) error {
	const q = `
		INSERT INTO users (
			id, created_at, updated_at,
			first_name, last_name, username,
			lang_code, role_id, is_premium, is_bot,
			invited_by_user_id
		)
		VALUES
			($1,$2,0, $3,$4,$5, $6,$7,$8,$9, $10)
		RETURNING id
	`
	u.CreatedAt.SetNow()
	row := db.QueryRow(
		ctx, q,
		u.ID, u.CreatedAt,
		u.Firstname, u.Lastname, u.Username,
		u.LangCode, u.RoleID, u.IsPremium, u.IsBot,
		u.InvitedByUserID,
	)
	return row.Scan(&u.ID)
}

func (db *DB) UserUpdate(ctx Context, u *repo.User) error {
	const q = `
		UPDATE users SET
			updated_at = $1,
			first_name = $2, last_name = $3, username = $4,
			lang_code = $5,
			role_id = $6, is_premium = $7, is_bot = $8,
			invited_by_user_id = $9
		WHERE id = $10
	`
	_, err := db.Exec(
		ctx, q,
		nowUnixTime(),
		u.Firstname, u.Lastname, u.Username,
		u.LangCode,
		u.RoleID, u.IsPremium, u.IsBot,
		u.InvitedByUserID,
		u.ID,
	)
	return stack(err)
}

func (db *DB) UserClearReferralByID(ctx Context, userID PK) error {
	const q = `
		UPDATE users SET
			updated_at = $1,
			invited_by_user_id = null
		WHERE id = $2
	`
	_, err := db.Exec(ctx, q, nowUnixTime(), userID)
	return stack(err)
}

func (db *DB) UserByID(ctx Context, id PK) (*repo.User, error) {
	const q = `
		SELECT
			id, created_at, updated_at,
			first_name, last_name, username,
			lang_code, role_id, is_premium, is_bot,
			invited_by_user_id
		FROM users
		WHERE id = $1
	`
	var u repo.User
	row := db.QueryRow(ctx, q, id)
	err := row.Scan(
		&u.ID, &u.CreatedAt, &u.UpdatedAt,
		&u.Firstname, &u.Lastname, &u.Username,
		&u.LangCode, &u.RoleID, &u.IsPremium, &u.IsBot,
		&u.InvitedByUserID,
	)
	if err == ErrNoRows {
		return nil, nil
	}
	return &u, stack(err)
}

func (db *DB) UsersList(ctx Context) (users []*repo.User, err error) {
	const q = `
		SELECT
			id, created_at, updated_at,
			first_name, last_name, username,
			lang_code, role_id, is_premium, is_bot,
			invited_by_user_id
		FROM users
	`
	rows, err := db.Query(ctx, q)
	if err != nil {
		return nil, stack(err)
	}
	defer rows.Close()
	for rows.Next() {
		var u repo.User
		err = rows.Scan(
			&u.ID, &u.CreatedAt, &u.UpdatedAt,
			&u.Firstname, &u.Lastname, &u.Username,
			&u.LangCode, &u.RoleID, &u.IsPremium, &u.IsBot,
			&u.InvitedByUserID,
		)
		if err != nil {
			return nil, stack(err)
		}
		users = append(users, &u)
	}
	return
}

func (db *DB) UsersCount(ctx Context) (count int64, err error) {
	row := db.QueryRow(ctx, "SELECT COUNT(*) FROM users")
	err = stack(row.Scan(&count))
	return
}

func (db *DB) UsersWithReferralCount(ctx Context) (count int64, err error) {
	row := db.QueryRow(ctx, "SELECT COUNT(*) FROM users WHERE invited_by_user_id is not null")
	err = stack(row.Scan(&count))
	return
}
