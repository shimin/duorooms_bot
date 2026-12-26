package bot

import (
	"time"

	"gitlab.com/tehidev/go/tbot"
)

func actionSendMessage(client *tbot.Client) tbot.Action {
	return func(ctx *tbot.Context) error {
		_, err := client.SendMessage(&tbot.RequestSendMessage{
			ChatID: ctx.ChatID,
			Text:   ctx.Param("text"),
		})
		if err != nil {
			return err
		}
		return ctx.Next()
	}
}

func actionTypingStatus(client *tbot.Client) tbot.Action {
	return func(ctx *tbot.Context) error {
		err := client.SendChatAction(&tbot.RequestSendChatAction{
			ChatID: ctx.ChatID,
			Action: tbot.ChatActionTyping,
		})
		if err != nil {
			return err
		}
		dur, err := ctx.ParamDuration("timeout")
		if err != nil {
			return err
		}
		time.Sleep(dur)

		return ctx.Next()
	}
}

func actionStandby(ctx *tbot.Context) error {
	return nil
}
