package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/shimin/tbot"
)

func TestSharedCalendarAccess(t *testing.T) {
	a := testApp(t)
	_, err := a.db.Exec(`
 insert into member(id,name,role,registered) values(6,'Admin','admin',now()),(7,'Paused','staff',now()),(8,'Pending','guest',null);
 update member set paused=true where id=7;
 update member set tier='top' where id=3;
 update shifts set worker=4,swap_to=1,swap_shift=8,photo='private-file',intro='private-draft',link='https://t.me/private' where id=7;
 update shifts set worker=1 where id=8`)
	check(t, err)
	var month string
	check(t, a.db.QueryRow("select to_char(day,'YYYY-MM') from shifts where id=7").Scan(&month))
	handler := a.router()
	get := func(uid int, m string, want int) map[string]json.RawMessage {
		t.Helper()
		token := fmt.Sprintf("calendar-test-%d", uid)
		_, err := a.db.Exec("insert into sessions values($1,$2,'web',now()+interval '1 hour') on conflict do nothing", digest(token), uid)
		check(t, err)
		req := httptest.NewRequest("GET", "/api/state?month="+m, nil)
		req.Header.Set("Cookie", "__Host-club="+token)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("status %d for uid %d, want %d", w.Code, uid, want)
		}
		if want != 200 {
			return nil
		}
		var state map[string]json.RawMessage
		check(t, json.Unmarshal(w.Body.Bytes(), &state))
		return state
	}
	get(8, month, 401)
	get(2, "2026-16", 400)
	calendar := get(1, month, 200)["calendar"]
	var shifts []object
	check(t, json.Unmarshal(calendar, &shifts))
	found := false
	for _, s := range shifts {
		if len(s) != 5 || s["day"] == nil || s["slot"] == nil || s["starts"] == nil || s["ends"] == nil || s["day"].(string)[:7] != month {
			t.Fatal("calendar fields", s)
		}
		if _, ok := s["name"]; !ok {
			t.Fatal("no name field")
		}
		if s["name"] == "Staff" {
			found = true
		}
	}
	if !found {
		t.Fatal("staff name missing")
	}
	for _, uid := range []int{2, 3, 4, 5, 6, 7} {
		state := get(uid, month, 200)
		if !bytes.Equal(state["calendar"], calendar) {
			t.Fatal("different calendar for", uid)
		}
		if uid == 2 || uid == 3 || uid == 5 {
			for _, k := range []string{"shifts", "people", "reports", "payments", "rates", "supplies"} {
				if state[k] != nil {
					t.Fatalf("private %s shared with %d", k, uid)
				}
			}
		}
	}
	_, err = a.db.Exec("update member set tier='vip' where id=2")
	check(t, err)
	if actual := get(2, month, 200); !bytes.Equal(actual["calendar"], calendar) || actual["shifts"] != nil {
		t.Fatal("VIP calendar")
	}
	for _, uid := range []int64{2, 3, 4, 7} {
		if a.perform(uid, Action{Op: "schedule", ID: 7, UID: 1, Key: "manual"}) == nil {
			t.Fatal("unauthorized manual assignment", uid)
		}
		if a.perform(uid, Action{Op: "scheduleDay", UID: 1, Other: 4, Shifts: []ShiftPick{{9, 0}, {10, 0}}, Key: "pair"}) == nil {
			t.Fatal("unauthorized day assignment", uid)
		}
	}
	for _, action := range []Action{
		{Op: "swap", ID: 7, UID: 1, Key: "offer"},
		{Op: "take", ID: 7, Key: "accept"},
		{Op: "intro", ID: 7, Text: "new", Key: "intro"},
		{Op: "confirmShift", ID: 7, Revision: 1, Key: "confirm"},
		{Op: "close", ID: 1, Key: "close"},
	} {
		if a.perform(2, action) == nil {
			t.Fatal("guest action allowed", action.Op)
		}
	}
	check(t, a.perform(4, Action{Op: "swap", ID: 7, UID: 1, Other: 8, Key: "ask"}))
	if !bytes.Equal(get(2, month, 200)["calendar"], calendar) {
		t.Fatal("unaccepted trade changed the calendar")
	}
	check(t, a.perform(1, Action{Op: "take", ID: 7, Key: "accepted"}))
	if bytes.Equal(get(2, month, 200)["calendar"], calendar) {
		t.Fatal("accepted trade missing")
	}
}

func TestCalendarDayAssignment(t *testing.T) {
	a := testApp(t)
	var last time.Time
	check(t, a.db.QueryRow("select max(day) from shifts").Scan(&last))
	if last.AddDate(0, 0, 1).Day() != 1 {
		t.Fatal("planning month is incomplete", last)
	}
	_, err := a.db.Exec("insert into member(id,name,role,registered) values(6,'Admin','admin',now())")
	check(t, err)
	for _, cmd := range []Action{
		{Op: "scheduleDay", UID: 4, Other: 4, Shifts: []ShiftPick{{7, 0}, {10, 0}}, Key: "split"},
		{Op: "scheduleDay", UID: 4, Other: 2, Shifts: []ShiftPick{{7, 0}, {8, 0}}, Key: "guest"},
		{Op: "scheduleDay", UID: 4, Shifts: []ShiftPick{{7, 0}}, Key: "half"},
	} {
		if a.perform(6, cmd) == nil {
			t.Fatal("invalid day", cmd.Key)
		}
	}
	check(t, a.perform(6, Action{Op: "scheduleDay", UID: 4, Other: 4, Shifts: []ShiftPick{{7, 0}, {8, 0}}, Key: "both"}))
	var count int
	check(t, a.db.QueryRow("select count(*) from shifts where id in (7,8) and worker=4 and revision=1 and confirmed_at is null").Scan(&count))
	if count != 2 {
		t.Fatal("expected both shifts")
	}
	check(t, a.ServeUpdate(&tbot.Update{ID: 106, Message: &tbot.Message{Chat: &tbot.Chat{ID: 2, Type: tbot.ChatTypePrivate}, From: &tbot.User{ID: 2}, Text: "/start"}}))
	var keyboard string
	check(t, a.db.QueryRow("select body->'reply_markup'->>'inline_keyboard' from jobs where key='reply:106'").Scan(&keyboard))
	if !bytes.Contains([]byte(keyboard), []byte("/app?view=shifts")) {
		t.Fatal("missing calendar button")
	}
}
