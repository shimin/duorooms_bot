package repo

import "context"

type (
	PK = int64 // primary key

	Context = context.Context
)

type DB interface {
	Users
	Chats
	ChatEvents
	ChatUpdates
	ReferralLinks
}
