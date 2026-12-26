package repo

import "gitlab.com/tehidev/go/tbot/codes"

type Users interface {
	UserCreate(ctx Context, u *User) error
	UserUpdate(ctx Context, u *User) error

	UserClearReferralByID(ctx Context, userID PK) error

	UserByID(ctx Context, id PK) (*User, error)
	UsersList(ctx Context) ([]*User, error)

	UsersCount(ctx Context) (count int64, err error)
	UsersWithReferralCount(ctx Context) (count int64, err error)
}

type User struct {
	ID PK `json:"id"`

	CreatedAt Unix `json:"created_at"`
	UpdatedAt Unix `json:"updated_at"`

	Firstname string `json:"first_name"`
	Lastname  string `json:"last_name"`
	Username  string `json:"username"`

	LangCode  codes.Language `json:"lang_code"`
	RoleID    int64          `json:"role_id"`
	IsPremium bool           `json:"is_premium"`
	IsBot     bool           `json:"is_bot"`

	InvitedByUserID *PK `json:"invited_by_user_id"`
}

func (u *User) Name() string {
	if u.Username != "" {
		return u.Username
	}
	if u.Lastname != "" {
		return u.Firstname + " " + u.Lastname
	}
	return u.Firstname
}
