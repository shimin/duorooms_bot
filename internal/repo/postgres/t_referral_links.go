package postgres

import "github.com/shimin/duorooms_bot/internal/repo"

func (db *DB) ReferralLinkCreate(ctx Context, link *repo.ReferralLink) error {
	const q = `
		INSERT INTO referral_links (
			created_at, expired_at, user_id, token
		)
		VALUES
			($1,$2,$3,$4)
		RETURNING id
	`
	link.CreatedAt.SetNow()
	row := db.QueryRow(
		ctx, q,
		link.CreatedAt, link.ExpiredAt, link.UserID, link.Token,
	)
	return stack(row.Scan(&link.ID))
}

func (db *DB) ReferralLinkByToken(ctx Context, token string) (*repo.ReferralLink, error) {
	const q = `
		SELECT id, created_at, expired_at, user_id, token
		FROM referral_links
		WHERE token = $1
	`
	var link repo.ReferralLink
	row := db.QueryRow(ctx, q, token)
	err := row.Scan(
		&link.ID, &link.CreatedAt, &link.ExpiredAt, &link.UserID, &link.Token,
	)
	if err == ErrNoRows {
		return nil, nil
	}
	return &link, stack(err)
}

func (db *DB) ReferralLinkDeleteByID(ctx Context, id PK) error {
	const q = `
		DELETE FROM referral_links
		WHERE id = $1
	`
	_, err := db.Exec(ctx, q, id)
	return stack(err)
}

func (db *DB) ReferralLinksCount(ctx Context) (count int64, err error) {
	row := db.QueryRow(ctx, "SELECT COUNT(*) FROM referral_links")
	err = stack(row.Scan(&count))
	return
}

func (db *DB) ReferralLinksCountByUserID(ctx Context, userID PK) (count int64, err error) {
	row := db.QueryRow(ctx, "SELECT COUNT(*) FROM referral_links WHERE user_id = $1", userID)
	err = stack(row.Scan(&count))
	return
}
