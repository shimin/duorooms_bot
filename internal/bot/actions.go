package bot

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gitlab.com/tehidev/go/monolog"
	"gitlab.com/tehidev/go/std/fstore"
	"gitlab.com/tehidev/go/std/helpers"
	"gitlab.com/tehidev/go/tbot"

	"github.com/shimin/duorooms_bot/internal/content"
	"github.com/shimin/duorooms_bot/internal/repo"
)

func getUser(ctx *tbot.Context, db repo.DB, u *tbot.User) (*repo.User, error) {
	user, err := db.UserByID(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		user = &repo.User{
			ID:        u.ID,
			Firstname: u.FirstName,
			Lastname:  u.LastName,
			Username:  u.Username,
			LangCode:  u.LanguageCode,
			IsPremium: u.IsPremium,
			IsBot:     u.IsBot,
		}
		user.RoleID = 0
		if err = db.UserCreate(ctx, user); err != nil {
			return nil, err
		}
	}
	return user, nil
}

func checkUser(ctx *tbot.Context, db repo.DB, u *tbot.User) error {
	cacheKey := "users:" + strconv.FormatInt(u.ID, 10)
	if exist, _ := ctx.GetBool(cacheKey); !exist {
		if _, err := getUser(ctx, db, u); err != nil {
			return err
		}
		return ctx.PutBool(cacheKey, true)
	}
	return nil
}

func actionCheckUserAndChatType(client *tbot.Client, db repo.DB, storage *Storage, events *Events) tbot.Action {
	return func(ctx *tbot.Context) error {
		if ctx.NoUpdate() {
			return nil
		}

		if parts := strings.Fields(ctx.Update.MessageText()); len(parts) > 0 && parts[0] == "/start" {
			return ctx.JumpParam("on_what_can_do")
		}

		return ctx.Next()
	}
}

func actionCheckUserAndChatType2(client *tbot.Client, db repo.DB, storage *Storage, events *Events) tbot.Action {
	const deleteReferralLinkAfterUse = false

	return func(ctx *tbot.Context) error {
		if ctx.NoUpdate() {
			return nil
		}

		c := ctx.Update.Chat()
		u := ctx.Update.User()

		var owner *tbot.User

		if c.Type == tbot.ChatTypePrivate {
			owner = u
		} else {
			members, err := client.GetChatAdministrators(&tbot.RequestGetChatAdministrators{
				ChatID: ctx.ChatID,
			})
			if err != nil {
				return err
			}
			for _, m := range members {
				if m.Status == tbot.ChatMemberOwner {
					owner = m.User
					break
				}
			}
		}

		user, err := getUser(ctx, db, owner)
		if err != nil {
			return err
		}
		if user.InvitedByUserID == nil && user.ID == owner.ID {
			if parts := strings.Fields(ctx.Update.MessageText()); len(parts) == 2 && parts[0] == "/start" {
				token := parts[1]
				link, err := db.ReferralLinkByToken(ctx, token)
				if err != nil {
					return err
				}
				if link != nil {
					user.InvitedByUserID = &link.UserID
					if err = db.UserUpdate(ctx, user); err != nil {
						return err
					}
					if deleteReferralLinkAfterUse {
						if err = db.ReferralLinkDeleteByID(ctx, link.ID); err != nil {
							return err
						}
						if referral, err := storage.GetReferralMessage(token); err == nil {
							_ = client.DeleteMessage(&tbot.RequestDeleteMessage{
								ChatID:    referral.ChatID,
								MessageID: referral.MsgID,
							})
						}
					}
				}
			}
		}

		chat, err := db.ChatByID(ctx, c.ID)
		if err != nil {
			return err
		}
		if chat == nil {
			chat = &repo.Chat{
				ID:          c.ID,
				Type:        c.Type,
				Title:       c.Title,
				Description: c.Description,
				OwnerUserID: owner.ID,
			}
			if err = db.ChatCreate(ctx, chat); err != nil {
				return err
			}
			err = events.ChatJoined(c.ID, u.ID)
		} else {
			err = events.ChatRejoined(c.ID, u.ID)
		}
		if err != nil {
			return err
		}

		if err = ctx.PutString("chat_name", chat.Title); err != nil {
			return err
		}

		isAllowedChat := user.InvitedByUserID != nil
		if err = ctx.PutBool("is_allowed_chat", isAllowedChat); err != nil {
			return err
		}

		if chat.Type == tbot.ChatTypePrivate {
			if isAllowedChat {
				return ctx.JumpParam("on_private")
			}
			return ctx.JumpParam("on_deny_private")
		}
		return ctx.JumpParam("on_what_can_do")
	}
}

func actionSendGreetMessage(client *tbot.Client) tbot.Action {
	return func(ctx *tbot.Context) error {
		if ctx.NoUpdate() {
			_, err := client.SendMessage(&tbot.RequestSendMessage{
				ChatID: ctx.ChatID,
				Text:   ctx.Param("text"),
				ReplyMarkup: &tbot.InlineKeyboardMarkup{InlineKeyboard: [][]*tbot.InlineKeyboardButton{{
					{Text: ctx.Param("btn_text"), CallbackData: "rules_next"},
				}}},
			})
			return err
		}
		if ctx.Update.CallbackData() == "rules_next" {
			_ = client.AnswerCallbackByUpdate(ctx.Update)
			return ctx.Next()
		}
		return nil
	}
}

func actionResetConversation(ctx *tbot.Context) error {
	if err := ctx.PutInt64("owner_id", 0); err != nil {
		return err
	}
	if err := ctx.PutInt64("client_id", 0); err != nil {
		return err
	}
	if err := ctx.PutInt("owner_phrase_idx", 0); err != nil {
		return err
	}
	if err := ctx.PutInt("client_phrase_idx", 0); err != nil {
		return err
	}
	if err := ctx.PutBool("now_money_phrase", false); err != nil {
		return err
	}
	if err := ctx.PutInt64("price", 3000); err != nil {
		return err
	}
	return ctx.Next()
}

func actionSelectNextPlayer(client *tbot.Client) tbot.Action {
	return func(ctx *tbot.Context) error {
		ownerID, err := ctx.GetInt64("owner_id")
		if err != nil {
			return err
		}
		clientID, err := ctx.GetInt64("client_id")
		if err != nil {
			return err
		}
		if ctx.NoUpdate() {
			if ownerID != 0 && clientID != 0 {
				return ctx.JumpParam("on_completed")
			}
			if ownerID == 0 && clientID == 0 {
				_, err = client.SendMessage(&tbot.RequestSendMessage{
					ChatID: ctx.ChatID,
					Text:   ctx.Param("player1"),
				})
			} else {
				_, err = client.SendMessage(&tbot.RequestSendMessage{
					ChatID: ctx.ChatID,
					Text:   ctx.Param("player2"),
				})
			}
			return err
		}
		if ctx.Update.MessageText() == "" {
			return nil
		}

		userID := ctx.Update.Message.From.ID

		member, err := client.GetChatMember(&tbot.RequestGetChatMember{
			ChatID: ctx.ChatID,
			UserID: userID,
		})
		if err != nil {
			return err
		}

		if member.Status == tbot.ChatMemberOwner {
			if ownerID == 0 {
				if err = ctx.PutInt64("owner_id", userID); err != nil {
					return err
				}
				if err = ctx.PutString("owner_name", ctx.Update.MessageText()); err != nil {
					return err
				}
			}
		} else if clientID == 0 {
			if err = ctx.PutInt64("client_id", userID); err != nil {
				return err
			}
			if err = ctx.PutString("client_name", ctx.Update.MessageText()); err != nil {
				return err
			}
		}
		return ctx.Next()
	}
}

func actionAskQuestion(log monolog.Log, client *tbot.Client, phrases *content.Phrases, db repo.DB, fStore fstore.Client, events *Events) tbot.Action {
	return func(ctx *tbot.Context) error {
		ownerID, err := ctx.GetInt64("owner_id")
		if err != nil {
			return err
		}
		ownerPhraseIdx, err := ctx.GetInt("owner_phrase_idx")
		if err != nil {
			return err
		}
		clientPhraseIdx, err := ctx.GetInt("client_phrase_idx")
		if err != nil {
			return err
		}
		ownerName, err := ctx.GetString("owner_name")
		if err != nil {
			return err
		}
		clientName, err := ctx.GetString("client_name")
		if err != nil {
			return err
		}
		btnTimeout, _ := strconv.ParseInt(ctx.Param("btn_timeout"), 10, 64)
		lastBtnTime, _ := ctx.GetInt64("last_btn_time")
		btnNextText := ctx.Param("btn_next")

		isAllowedChat, err := ctx.GetBool("is_allowed_chat")
		if err != nil {
			return err
		}
		nowMoneyPhrase, err := ctx.GetBool("now_money_phrase")
		if err != nil {
			return err
		}
		chatName, err := ctx.GetString("chat_name")
		if err != nil {
			return err
		}
		chatPrice, err := ctx.GetInt64("price")
		if err != nil {
			return err
		}

		if ctx.HasUpdate() {
			updUser := ctx.Update.User()

			if err = checkUser(ctx, db, updUser); err != nil {
				return err
			}

			if err = events.NewChatUpdate(updUser, ctx.ChatID, ctx.Update, fStore); err != nil {
				return err
			}

			isOwnerUpdate := updUser.ID == ownerID
			if strings.EqualFold(ctx.Update.MessageText(), btnNextText) {
				t := time.Now().Unix()
				if since := t - lastBtnTime; since > btnTimeout {
					if clientPhraseIdx == phrases.Count(isAllowedChat) {
						if err = events.ChatComplete(ctx.ChatID, updUser.ID); err != nil {
							return err
						}
						return ctx.JumpParam("on_completed")
					}
					if isOwnerUpdate || !nowMoneyPhrase {
						if err = ctx.PutInt64("last_btn_time", t); err != nil {
							return err
						}
						if nowMoneyPhrase {
							if err = events.ChatMoney(ctx.ChatID, updUser.ID, chatPrice); err != nil {
								return err
							}
						}
						return ctx.Next()
					}
				}
			}
			return nil
		}

		var msg strings.Builder

		ownerStep := ownerPhraseIdx <= clientPhraseIdx
		var phrase *content.Phrase
		if ownerStep {
			phrase = phrases.Owner[ownerPhraseIdx]
			if phrase.Action {
				fmt.Fprintf(&msg, ctx.Param("ask_action"), ownerName)
			} else {
				fmt.Fprintf(&msg, ctx.Param("ask_question"), ownerName)
			}
			msg.WriteString("\n\n")
			msg.WriteString(phrase.Text)

			if err = storeNextPhrase(ctx, phrases, isAllowedChat, true, ownerPhraseIdx); err != nil {
				return err
			}
		} else {
			phrase = phrases.Client[clientPhraseIdx]
			if phrase.Action {
				fmt.Fprintf(&msg, ctx.Param("ask_action"), clientName)
			} else {
				fmt.Fprintf(&msg, ctx.Param("ask_question"), clientName)
			}
			msg.WriteString("\n\n")
			msg.WriteString(phrase.Text)

			if err = storeNextPhrase(ctx, phrases, isAllowedChat, false, clientPhraseIdx); err != nil {
				return err
			}
		}
		if err := ctx.PutBool("now_money_phrase", phrase.Money); err != nil {
			return err
		}

		msg.WriteString("\n\n")
		msg.WriteString(ctx.Param("let_next"))

		msgText := msg.String()
		if phrase.SetPrice {
			msgText = fmt.Sprintf(msgText, chatPrice)
		}

		botMsg, err := client.SendMessage(&tbot.RequestSendMessage{
			ChatID: ctx.ChatID,
			Text:   msgText,
			ReplyMarkup: tbot.ReplyKeyboardMarkup{
				ResizeKeyboard: true,
				Keyboard: [][]*tbot.KeyboardButton{{
					{Text: btnNextText},
				}},
			},
		})
		if err != nil {
			return err
		}
		if err = events.NewChatUpdate(nil, ctx.ChatID, &tbot.Update{Message: botMsg}, fStore); err != nil {
			return err
		}

		if phrase.GetPrice {
			if err = sendChangePrice(ctx, client, ownerID, chatName, clientName, chatPrice); err != nil {
				log.Error().Err(err).Int64("chat_id", ownerID).Msg("sendChangePrice")
			}
		}

		return nil
	}
}

func sendChangePrice(ctx *tbot.Context, client *tbot.Client, ownerID int64, chatName, clientName string, chatPrice int64) error {
	sChatID := strconv.FormatInt(ctx.ChatID, 10)
	sChatPrice := strconv.FormatInt(chatPrice, 10)
	msg, err := client.SendMessage(&tbot.RequestSendMessage{
		ChatID: ownerID,
		Text:   fmt.Sprintf(ctx.Param("can_price"), clientName, chatName),
		ReplyMarkup: &tbot.InlineKeyboardMarkup{InlineKeyboard: [][]*tbot.InlineKeyboardButton{{
			{Text: "-", CallbackData: sChatID + "-price"},
			{Text: sChatPrice, CallbackData: "curr_price"},
			{Text: "+", CallbackData: sChatID + "+price"},
		}}},
	})
	if err != nil {
		return err
	}
	return ctx.PutInt64("price_msg_id", msg.ID)
}

func storeNextPhrase(ctx *tbot.Context, phrases *content.Phrases, isAllowedChat, isOwner bool, phraseIdx int) (err error) {
	slice := phrases.Client
	if isOwner {
		slice = phrases.Owner
	}
	phraseIdx++
	if phraseIdx < phrases.Count(isAllowedChat) {
		for h := slice[phraseIdx].Hidden; h && !isAllowedChat; h = slice[phraseIdx].Hidden {
			phraseIdx++
		}
	}
	if isOwner {
		return ctx.PutInt("owner_phrase_idx", phraseIdx)
	}
	return ctx.PutInt("client_phrase_idx", phraseIdx)
}

func actionDoneMessage(client *tbot.Client) tbot.Action {
	return func(ctx *tbot.Context) error {
		_, err := client.SendMessage(&tbot.RequestSendMessage{
			ChatID: ctx.ChatID,
			Text:   ctx.Param("text"),
			ReplyMarkup: tbot.ReplyKeyboardRemove{
				RemoveKeyboard: true,
			},
		})
		if err != nil {
			return err
		}
		return ctx.Next()
	}
}

func actionPrivateListen(client *tbot.Client, db repo.DB, storage *Storage) tbot.Action {
	return func(ctx *tbot.Context) error {
		if ctx.NoUpdate() {
			_, err := client.SendMessage(&tbot.RequestSendMessage{
				ChatID: ctx.ChatID,
				Text:   ctx.Param("msg_text"),
				ReplyMarkup: tbot.ReplyKeyboardMarkup{
					ResizeKeyboard: true,
					Keyboard: [][]*tbot.KeyboardButton{
						{
							{Text: ctx.Param("order_hookah_btn")},
							{Text: ctx.Param("order_tea_btn")},
						},
						{
							{Text: ctx.Param("report_btn")},
						},
					},
				},
				// ReplyMarkup: tbot.InlineKeyboardMarkup{InlineKeyboard: [][]*tbot.InlineKeyboardButton{
				// 	{{Text: ctx.Param("order_hookah_btn"), CallbackData: "order_hookah"}},
				// 	{{Text: ctx.Param("order_tea_btn"), CallbackData: "order_tea"}},
				// }},
			})
			return err
		}

		if ctx.Update.CallbackData() == "order_hookah" {
			_ = client.AnswerCallbackByUpdate(ctx.Update)

			link := &repo.ReferralLink{
				UserID: ctx.Update.User().ID,
				Token:  helpers.FastRandomString(36),
			}
			if err := db.ReferralLinkCreate(ctx, link); err != nil {
				return err
			}

			textLink := fmt.Sprintf("https://t.me/%s?start=%s", ctx.Param("bot_username"), link.Token)
			textPrefix := ctx.Param("referral_link")
			fullText := textPrefix + "\n" + textLink

			msg, err := client.SendMessage(&tbot.RequestSendMessage{
				ChatID: ctx.ChatID,
				Text:   fullText,
				Entities: []*tbot.MessageEntity{{
					Type:   tbot.MessageEntityCode,
					Offset: utf8.RuneCountInString(textPrefix),
					Length: utf8.RuneCountInString(textLink) + 1,
				}},
			})
			if err != nil {
				return err
			}
			if err = storage.PutReferralMessage(link.Token, ctx.ChatID, msg.ID); err != nil {
				return err
			}
			return nil
		}

		return ctx.Next()
	}
}
