package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/shimin/tbot"
)

func TestRosterPauseAndReactivation(t *testing.T) {
	a := testApp(t)
	_, err := a.db.Exec(`
 insert into member(id,name,role,registered) values (6,'Manager','admin',now());
 update member set fixed=19000 where id=4;
 insert into ledger(kind,employee,label,qty,amount,author) values ('salary',4,'test',1,19000,1);
 update shifts set worker=4,closed=now(),fixed=19000 where id=1;
 update shifts set worker=4,approved=true,photo='old',intro='before' where id in(7,8);
 update shifts set worker=1,swap_to=4,swap_shift=7 where id=9;
 update shifts set swap_to=1,swap_shift=9 where id=7;
 insert into jobs(key,recipient,body) values ('post:7:2',2,'{}')`)
	check(t, err)
	verify := func(q string) {
		t.Helper()
		var ok bool
		check(t, a.db.QueryRow(q).Scan(&ok))
		if !ok {
			t.Fatal(q)
		}
	}
	picks := []ShiftPick{{7, 0}, {8, 0}}
	pause := Action{Op: "pause", UID: 4, Shifts: picks, Key: "pause"}
	if a.perform(4, pause) == nil || a.perform(2, pause) == nil || a.perform(6, Action{Op: "pause", UID: 1, Key: "admin"}) == nil {
		t.Fatal("unauthorized pause")
	}
	if a.perform(1, Action{Op: "pause", UID: 4, Shifts: picks[:1], Key: "stale"}) == nil {
		t.Fatal("partial snapshot")
	}
	check(t, a.perform(6, pause))
	check(t, a.perform(6, pause))
	verify("select paused and role='staff' and fixed=19000 from member where id=4")
	verify("select worker=4 and fixed=19000 and closed is not null from shifts where id=1")
	verify("select count(*)=1 from ledger where employee=4 and amount=19000")
	verify("select count(*)=2 from shifts where id in(7,8) and revision=1 and worker is null and not approved and photo=''")
	verify("select count(*)=0 from shifts where swap_to is not null or swap_shift is not null")
	verify("select state='cancelled' from jobs where key='post:7:2'")
	if a.perform(1, Action{Op: "schedule", ID: 7, UID: 4, Revision: 1, Key: "assign"}) == nil || a.perform(1, Action{Op: "swap", ID: 9, UID: 4, Key: "swap"}) == nil {
		t.Fatal("inactive employee was eligible")
	}
	u, e := user(a.db.QueryRow(memberSQL + "where id=4"))
	check(t, e)
	w := httptest.NewRecorder()
	a.state(w, httptest.NewRequest("GET", "/api/state", nil), u)
	var s struct {
		Staff                     bool
		Reports, Payments, People []object
	}
	check(t, json.Unmarshal(w.Body.Bytes(), &s))
	if s.Staff || len(s.Reports) != 1 || len(s.Payments) != 1 || len(s.People) != 0 {
		t.Fatal("paused worker history or floor access", s)
	}
	if a.perform(6, Action{Op: "resume", UID: 4, Shifts: []ShiftPick{{7, 1}, {8, 0}}, Key: "conflict"}) == nil {
		t.Fatal("stale second shift assigned")
	}
	verify("select paused from member where id=4")
	verify("select worker is null and revision=1 from shifts where id=7")
	check(t, a.perform(6, Action{Op: "resume", UID: 4, Shifts: []ShiftPick{{7, 1}, {8, 1}}, Key: "resume"}))
	verify("select not paused and fixed=19000 from member where id=4")
	if a.perform(1, Action{Op: "schedule", ID: 7, UID: 6, Revision: 1, Key: "outdated"}) == nil {
		t.Fatal("overwrote a newer assignment")
	}
	verify("select count(*)=2 from shifts where id in(7,8) and worker=4 and revision=2 and confirmed_at is null")
	verify("select count(*)=2 from jobs where recipient=4 and key like 'assignment:%' and state='pending' and body#>>'{reply_markup,inline_keyboard,0,0,callback_data}'=key")
	if a.perform(1, Action{Op: "confirmShift", ID: 7, Revision: 2, Key: "wrong-user"}) == nil {
		t.Fatal("another user confirmed")
	}
	update := &tbot.Update{ID: 91, CallbackQuery: &tbot.CallbackQuery{ID: "test", From: &tbot.User{ID: 4}, Message: &tbot.Message{Chat: &tbot.Chat{ID: 4, Type: tbot.ChatTypePrivate}}, Data: "assignment:7:2"}}
	check(t, a.ServeUpdate(update))
	check(t, a.ServeUpdate(update))
	verify("select confirmed_at is not null from shifts where id=7")
	verify("select confirmed_at is null from shifts where id=8")
	check(t, a.perform(1, Action{Op: "pause", UID: 4, Other: 6, Shifts: []ShiftPick{{7, 2}, {8, 2}}, Key: "cover"}))
	verify("select count(*)=2 from shifts where id in (7,8) and worker=6 and revision=3 and confirmed_at is null")
	verify("select count(*)=0 from jobs where recipient=4 and key like 'assignment:%' and state='pending'")
	check(t, a.perform(1, Action{Op: "resume", UID: 4, Shifts: []ShiftPick{{7, 3}}, Key: "return"}))
	update.ID++
	check(t, a.ServeUpdate(update))
	verify("select confirmed_at is null and worker=4 and revision=4 from shifts where id=7")
	check(t, a.perform(4, Action{Op: "confirmShift", ID: 7, Revision: 4, Key: "fresh"}))
	verify("select confirmed_at is not null from shifts where id=7")
	check(t, a.schedule(time.Now()))
}

func TestHireAndFinishShift(t *testing.T) {
	a := testApp(t)
	_, err := a.db.Exec(`insert into member(id,name,role,registered) values(6,'Manager','admin',now());
 update shifts set starts=now()-interval '30 min',ends=now()+interval '30 min',worker=4 where id=6`)
	check(t, err)
	hire := Action{Op: "hire", UID: 2, Key: "hire", Shifts: []ShiftPick{{7, 0}, {8, 0}}}
	if a.perform(6, hire) == nil || a.perform(4, hire) == nil {
		t.Fatal("only owner may grant a role")
	}
	if a.perform(1, Action{Op: "hire", UID: 2, Key: "past", Shifts: []ShiftPick{{7, 0}, {6, 0}}}) == nil {
		t.Fatal("assigned a started shift")
	}
	load := func(id int) User {
		u, e := user(a.db.QueryRow(memberSQL+"where id=$1", id))
		check(t, e)
		return u
	}
	if load(2).Role != "guest" {
		t.Fatal("partial hire")
	}
	check(t, a.perform(1, hire))
	if !load(2).staff() {
		t.Fatal("missing staff role")
	}
	check(t, a.perform(6, Action{Op: "pause", UID: 4, Key: "pause-now"}))
	if u := load(4); !u.Paused || !u.staff() {
		t.Fatal("ongoing shift must remain available")
	}
	check(t, a.perform(4, Action{Op: "close", ID: 6, Key: "close"}))
	if load(4).staff() {
		t.Fatal("floor still accessible after closing")
	}
}
