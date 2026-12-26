package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shimin/tbot"
)

func TestMenuRoleGrid(t *testing.T) {
	a := &App{}
	a.cfg.Club.URL = "https://example.test"
	for _, tc := range []struct {
		role      string
		rows      int
		staff, dj bool
	}{
		{"guest", 3, false, false}, {"staff", 4, true, false}, {"admin", 4, true, false}, {"owner", 4, true, true}, {"dj", 4, false, true},
	} {
		b := a.menuPage(tc.role, 0, false)
		rows := b["reply_markup"].(object)["inline_keyboard"].([][]object)
		if len(rows) != tc.rows {
			t.Fatal(tc.role, rows)
		}
		for _, r := range rows {
			if len(r) != 2 {
				t.Fatal(tc.role, r)
			}
			for _, b := range r {
				label := []rune(b["text"].(string))
				if len(label) > 15 || label[0] < 0x2000 {
					t.Fatal("unbalanced label", b)
				}
			}
		}
		raw, _ := json.Marshal(b)
		if strings.Contains(string(raw), "/staff") != tc.staff || strings.Contains(string(raw), "/music") != tc.dj || !strings.Contains(string(raw), "menu:help:0") {
			t.Fatal(tc.role, rows)
		}
	}
	for _, cmd := range []string{"/id", "/login", "/stop", "/revoke", "/start"} {
		if strings.Contains(homeText, cmd) || !strings.Contains(helpText, cmd) {
			t.Fatal(cmd)
		}
	}
}

func TestHelpEditsOriginalMessage(t *testing.T) {
	a := testApp(t)
	a.cfg.Club.URL = "https://example.test"
	a.publicUntil.Store(time.Now().Add(time.Minute).Unix())
	calls := make(chan string, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID     int64 `json:"message_id"`
			Chat   int64 `json:"chat_id"`
			Text   string
			Markup object `json:"reply_markup"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		method := strings.TrimPrefix(r.URL.Path, "/bottest/")
		calls <- method
		if method == "answerCallbackQuery" {
			fmt.Fprint(w, `{"ok":true,"result":true}`)
			return
		}
		if body.ID != 87 || body.Chat != 2 {
			t.Error("wrong message")
		}
		if body.Text == helpText {
			if !strings.Contains(fmt.Sprint(body.Markup), "menu:home:4") {
				t.Error("table lost")
			}
		} else if body.Text != homeText || !strings.Contains(fmt.Sprint(body.Markup), "table=4&view=menu") {
			t.Error("wrong home")
		}
		fmt.Fprint(w, `{"ok":true,"result":{"message_id":87}}`)
	}))
	defer srv.Close()
	var err error
	a.tg, err = tbot.NewClient().WithEndPoint(srv.URL).WithAccessToken("test").Build()
	check(t, err)
	defer a.tg.Stop()
	for i, op := range []string{"menu:help:4", "menu:home:4"} {
		q := &tbot.CallbackQuery{ID: "cb", From: &tbot.User{ID: 2}, Message: &tbot.Message{ID: 87, Chat: &tbot.Chat{ID: 2, Type: tbot.ChatTypePrivate}}, Data: op}
		check(t, a.ServeUpdate(&tbot.Update{ID: int64(i + 10), CallbackQuery: q}))
		if !a.dispatch() || len(calls) != 2 || <-calls != "answerCallbackQuery" || <-calls != "editMessageText" {
			t.Fatal("wrong callback delivery")
		}
	}
}

func TestSignupInlineButtons(t *testing.T) {
	a := testApp(t)
	a.cfg.Club.URL = "https://example.test"
	a.cfg.Club.PhoneRegistration = true
	a.cfg.Club.Policy = "Policy"
	a.cfg.Club.Consent = "Consent"
	q := &tbot.CallbackQuery{ID: "cb", From: &tbot.User{ID: 99, FirstName: "Test"}, Message: &tbot.Message{ID: 87, Chat: &tbot.Chat{ID: 99, Type: tbot.ChatTypePrivate}}}
	var n int64
	click := func(op string) string {
		t.Helper()
		n++
		q.Data = op
		check(t, a.ServeUpdate(&tbot.Update{ID: n, CallbackQuery: q}))
		var body string
		check(t, a.db.QueryRow("select body::text from jobs where key=$1", fmt.Sprintf("reply:%d", n)).Scan(&body))
		return body
	}
	version := a.cfg.documentVersion()[:12]
	b := click("signup:age")
	if !strings.Contains(b, "signup:agree:"+version) || strings.Count(b, version) != 1 || !strings.Contains(b, "/consent") || !strings.Contains(b, "/policy") {
		t.Fatal(b)
	}
	a.cfg.Club.Policy += " v2"
	if strings.Contains(click("signup:agree:"+version), "request_contact") {
		t.Fatal("expired consent")
	}
	click("signup:age")
	if !strings.Contains(click("signup:agree:"+a.cfg.documentVersion()[:12]), "request_contact") {
		t.Fatal("missing contact button")
	}
	if !strings.Contains(click("menu:login"), "signup:age") {
		t.Fatal("unregistered account got code")
	}
}
