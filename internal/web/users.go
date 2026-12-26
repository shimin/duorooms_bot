package web

import (
	"net/http"

	"gitlab.com/tehidev/go/std/httpx"

	"github.com/shimin/duorooms_bot/internal/repo"
)

func viewUsersList(db repo.DB) httpx.Handler {
	return func(r *httpx.Request) (err error) {
		users, err := db.UsersList(r)
		if err != nil {
			return err
		}

		items := []*responseUserList{}
		for _, user := range users {
			item := &responseUserList{
				User: user,
			}
			item.ChatsCount, err = db.ChatsCountByOwnerID(r, user.ID)
			if err != nil {
				return err
			}
			item.ReferralsCount, err = db.ReferralLinksCountByUserID(r, user.ID)
			if err != nil {
				return err
			}
			items = append(items, item)
		}

		return r.Response.JSON(http.StatusOK, items)
	}
}

type responseUserList struct {
	*repo.User

	ChatsCount     int64 `json:"chats_count"`
	ReferralsCount int64 `json:"referrals_count"`
}

func viewUserOverview(db repo.DB) httpx.Handler {
	return func(r *httpx.Request) error {
		userID := r.RouteInt("user-id")

		user, err := db.UserByID(r, userID)
		if err != nil {
			return err
		}
		chats, err := db.ChatsByOwnerID(r, userID)
		if err != nil {
			return err
		}

		chatsFilled := []*responseChatList{}
		for _, chat := range chats {
			item := &responseChatList{
				Chat: chat,
			}
			item.EventsCount, err = db.ChatEventsCountByChatID(r, chat.ID)
			if err != nil {
				return err
			}
			item.UpdatesCount, err = db.ChatUpdatesCountByChatID(r, chat.ID)
			if err != nil {
				return err
			}
			chatsFilled = append(chatsFilled, item)
		}

		res := &responseUserOverview{
			User:  user,
			Chats: chatsFilled,
		}
		res.ReferralsCount, err = db.ReferralLinksCountByUserID(r, user.ID)
		if err != nil {
			return err
		}
		if user.InvitedByUserID != nil {
			byUser, err := db.UserByID(r, *user.InvitedByUserID)
			if err != nil {
				return err
			}
			if byUser != nil {
				res.InvitedByUserName = byUser.Name()
			}
		}

		return r.Response.JSON(http.StatusOK, res)
	}
}

type responseUserOverview struct {
	User  *repo.User          `json:"user"`
	Chats []*responseChatList `json:"chats"`

	ReferralsCount    int64  `json:"referrals_count"`
	InvitedByUserName string `json:"invited_by_user_name"`
}

func viewUserClearReferral(db repo.DB) httpx.Handler {
	return func(r *httpx.Request) error {
		userID := r.RouteInt("user-id")

		if err := db.UserClearReferralByID(r, userID); err != nil {
			return err
		}

		return r.Response.StatusNoContent()
	}
}
