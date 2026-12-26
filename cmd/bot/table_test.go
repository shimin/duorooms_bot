package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shimin/tbot"
)

func TestTableLanding(t *testing.T) {
	// No session, database, or Telegram client should be needed to scan a card.
	a := &App{}
	a.cfg.Club.Username = "duorooms_bot"
	h := a.router()
	for _, name := range []string{"", "future_bot", "wrong/name?start=other"} {
		a.cfg.Club.MaxUsername = name
		for i := 1; i <= 11; i++ {
			code := fmt.Sprintf("%02d", i)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/t/"+code+"?start=table_99&next=https://other.test", nil))
			page := w.Body.String()
			if w.Code != http.StatusOK || !strings.Contains(page, fmt.Sprintf("<h1>Стол № %d</h1>", i)) ||
				!strings.Contains(page, `href="https://t.me/duorooms_bot?start=table_`+code+`"`) {
				t.Fatalf("wrong table or Telegram destination for table %s", code)
			}
			if strings.Contains(page, "other.test") || strings.Contains(page, "table_99") ||
				w.Header().Get("Location") != "" || w.Header().Get("Set-Cookie") != "" {
				t.Fatal("unexpected redirect, session or query data")
			}
			if name == "future_bot" {
				if !strings.Contains(page, `href="https://max.ru/future_bot?start=table_`+code+`"`) {
					t.Fatalf("missing MAX destination for table %s", code)
				}
			} else if strings.Contains(page, "max.ru") || strings.Contains(page, "Открыть MAX") {
				t.Fatal("MAX offered without a valid bot name")
			}
		}
	}
	for _, code := range []string{"", "0", "00", "1", "+1", "-1", "12", "99", "001", "0a", "01/", "01/other", "01%2F02"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/t/"+code, nil))
		if w.Code != http.StatusNotFound {
			t.Errorf("unexpected status %d for /t/%s", w.Code, code)
		}
	}
}

func TestTableStartSelectsDeskWithoutSeating(t *testing.T) {
	a := testApp(t)
	a.cfg.Club.URL = "https://club.test"
	a.cfg.Club.PhoneRegistration = true
	a.cfg.Club.Policy, a.cfg.Club.Consent = "test", "test"
	start := func(uid, id int64, code string) {
		t.Helper()
		m := &tbot.Message{From: &tbot.User{ID: uid}, Chat: &tbot.Chat{ID: uid, Type: tbot.ChatTypePrivate}, Text: "/start table_" + code}
		check(t, a.telegramMessage(id, m, 0, 0))
	}
	for i := 1; i <= 11; i++ {
		start(2, int64(i), fmt.Sprintf("%02d", i))
		var body string
		check(t, a.db.QueryRow("select body::text from jobs where key=$1", fmt.Sprintf("reply:%d", i)).Scan(&body))
		if !strings.Contains(body, fmt.Sprintf("https://club.test/app?table=%d&view=menu", i)) {
			t.Fatalf("wrong menu for table %d", i)
		}
	}
	start(99, 12, "05")
	var ok bool
	check(t, a.db.QueryRow(`select exists(select from table_hint where uid=99 and desk=5 and expires>now())
		and not exists(select from visits) and not exists(select from seating)`).Scan(&ok))
	if !ok {
		t.Fatal("expected a pending table hint for signup and no automatic seating")
	}
}
