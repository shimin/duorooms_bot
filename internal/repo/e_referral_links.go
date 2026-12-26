package repo

type ReferralLinks interface {
	ReferralLinkCreate(ctx Context, link *ReferralLink) error

	ReferralLinkByToken(ctx Context, token string) (*ReferralLink, error)

	ReferralLinkDeleteByID(ctx Context, id PK) error

	ReferralLinksCount(ctx Context) (count int64, err error)
	ReferralLinksCountByUserID(ctx Context, id PK) (count int64, err error)
}

type ReferralLink struct {
	ID PK `json:"id"`

	CreatedAt Unix `json:"created_at"`
	ExpiredAt Unix `json:"expired_at"`

	UserID PK `json:"user_id"`

	Token string `json:"token"`
}
