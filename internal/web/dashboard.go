package web

import (
	"net/http"

	"gitlab.com/tehidev/go/std/httpx"

	"github.com/shimin/duorooms_bot/internal/repo"
)

func viewDashboard(db repo.DB) httpx.Handler {
	return func(r *httpx.Request) (err error) {
		var res dashboardResponse
		res.UsersCount, err = db.UsersCount(r)
		if err != nil {
			return err
		}
		res.UsersWithReferralCount, err = db.UsersWithReferralCount(r)
		if err != nil {
			return err
		}
		res.ReferralLinksCount, err = db.ReferralLinksCount(r)
		if err != nil {
			return err
		}
		res.ChatsCount, err = db.ChatsCount(r)
		if err != nil {
			return err
		}
		res.ChatsEventsCount, err = db.ChatEventsCount(r)
		if err != nil {
			return err
		}
		res.ChatsUpdatesCount, err = db.ChatUpdatesCount(r)
		if err != nil {
			return err
		}
		res.ChatsStartedCount, err = db.ChatEventsCountByType(r, repo.ChatEventJoined)
		if err != nil {
			return err
		}
		res.ChatsMoneyCount, err = db.ChatEventsCountByType(r, repo.ChatEventMoney)
		if err != nil {
			return err
		}
		res.ChatsCompletedCount, err = db.ChatEventsCountByType(r, repo.ChatEventComplete)
		if err != nil {
			return err
		}
		return r.Response.JSON(http.StatusOK, res)
	}
}

type dashboardResponse struct {
	UsersCount             int64 `json:"users_count"`
	UsersWithReferralCount int64 `json:"users_with_referral_count"`
	ReferralLinksCount     int64 `json:"referral_links_count"`
	ChatsCount             int64 `json:"chats_count"`
	ChatsEventsCount       int64 `json:"chats_events_count"`
	ChatsUpdatesCount      int64 `json:"chats_updates_count"`
	ChatsStartedCount      int64 `json:"chats_started_count"`
	ChatsMoneyCount        int64 `json:"chats_money_count"`
	ChatsCompletedCount    int64 `json:"chats_completed_count"`
}
