package web

import (
	"net/http"

	"gitlab.com/tehidev/go/std/httpx"

	"github.com/shimin/duorooms_bot/internal/repo"
)

func viewChatsList(db repo.DB) httpx.Handler {
	return func(r *httpx.Request) (err error) {
		chats, err := db.ChatsList(r)
		if err != nil {
			return err
		}

		items := []*responseChatList{}
		for _, chat := range chats {
			completedCount, err := db.ChatEventsCountByTypeChatID(r, repo.ChatEventComplete, chat.ID)
			if err != nil {
				return err
			}
			item := &responseChatList{
				Chat:      chat,
				Completed: completedCount > 0,
			}
			item.EventsCount, err = db.ChatEventsCountByChatID(r, chat.ID)
			if err != nil {
				return err
			}
			item.UpdatesCount, err = db.ChatUpdatesCountByChatID(r, chat.ID)
			if err != nil {
				return err
			}
			user, err := db.UserByID(r, chat.OwnerUserID)
			if err != nil {
				return err
			}
			if user != nil {
				item.OwnerName = user.Name()
			}
			items = append(items, item)
		}

		return r.Response.JSON(http.StatusOK, items)
	}
}

type responseChatList struct {
	*repo.Chat

	OwnerName    string `json:"owner_name"`
	EventsCount  int64  `json:"events_count"`
	UpdatesCount int64  `json:"updates_count"`
	Completed    bool   `json:"completed"`
}

func viewChatOverview(db repo.DB) httpx.Handler {
	return func(r *httpx.Request) error {
		chatID := r.RouteInt("chat-id")

		chat, err := db.ChatByID(r, chatID)
		if err != nil {
			return err
		}
		updates, err := db.ChatUpdatesByChatID(r, chatID)
		if err != nil {
			return err
		}

		users := map[repo.PK]*repo.User{}
		for _, u := range updates {
			if u.UserID != nil {
				users[*u.UserID] = nil
			}
		}
		for userID := range users {
			user, err := db.UserByID(r, userID)
			if err != nil {
				return err
			}
			users[userID] = user
		}

		updatesFilled := []*responseChatUpdate{}
		for _, u := range updates {
			uf := &responseChatUpdate{
				ChatUpdate: u,
			}
			if u.UserID != nil {
				uf.UserName = users[*u.UserID].Name()
			}
			updatesFilled = append(updatesFilled, uf)
		}

		completedCount, err := db.ChatEventsCountByTypeChatID(r, repo.ChatEventComplete, chatID)
		if err != nil {
			return err
		}

		return r.Response.JSON(http.StatusOK, &responseChatOverview{
			Chat:      chat,
			Updates:   updatesFilled,
			Completed: completedCount > 0,
		})
	}
}

type responseChatUpdate struct {
	*repo.ChatUpdate

	UserName string `json:"user_name"`
}

type responseChatOverview struct {
	Chat      *repo.Chat            `json:"chat"`
	Updates   []*responseChatUpdate `json:"updates"`
	Completed bool                  `json:"completed"`
}
