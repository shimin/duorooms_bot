package bot

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"gitlab.com/tehidev/go/tbot"
)

func TestStartMenu(t *testing.T) {
	type message struct {
		ChatID int64  `json:"chat_id"`
		Text   string `json:"text"`
		Markup struct {
			Keyboard [][]tbot.KeyboardButton `json:"keyboard"`
		} `json:"reply_markup"`
	}
	messages := make(chan message, 3)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m message
		if r.URL.Path != "/bottest/sendMessage" || json.NewDecoder(r.Body).Decode(&m) != nil {
			t.Error("unexpected Telegram request")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		select {
		case messages <- m:
		default:
			t.Error("too many Telegram messages")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, `{"ok":true,"result":{"message_id":1}}`)
	}))
	defer server.Close()
	client, err := tbot.NewClient().WithAccessToken("test").WithEndPoint(server.URL).Build()
	if err != nil {
		t.Fatal(err)
	}
	defer client.Stop()
	script, err := os.ReadFile("../../cmd/bot/assets/bot_script.yml")
	if err != nil {
		t.Fatal(err)
	}
	rt, err := buildRuntime(tbot.NewRuntime(), script, nil, client, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"", "/start"} {
		err := rt.ServeUpdate(&tbot.Update{Message: &tbot.Message{
			Chat: &tbot.Chat{ID: 42, Type: tbot.ChatTypePrivate},
			From: &tbot.User{ID: 42, LanguageCode: "ru"},
			Text: text,
		}})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(messages) != 2 {
		t.Fatalf("want greeting and menu, got %d messages", len(messages))
	}
	greeting, menu := <-messages, <-messages
	if greeting.ChatID != 42 || greeting.Text == "" || menu.ChatID != 42 || menu.Text == "" || len(menu.Markup.Keyboard) == 0 {
		t.Fatalf("invalid greeting or menu: %+v %+v", greeting, menu)
	}
}
