package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/shimin/tbot"
)

func check(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func testApp(t *testing.T) *App {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to an isolated club_test database")
	}
	db, e := openDB(dsn)
	check(t, e)
	t.Cleanup(func() { db.Close() })
	var name string
	check(t, db.QueryRow("select current_database()").Scan(&name))
	if name != "club_test" {
		t.Fatal("requires club_test")
	}
	_, e = db.Exec("drop schema if exists club2 cascade")
	check(t, e)
	a := &App{db: db, media: t.TempDir()}
	a.cfg.Club.Zone = "Europe/Moscow"
	a.cfg.Club.Username = "demo_bot"
	a.loc, e = time.LoadLocation(a.cfg.Club.Zone)
	check(t, e)
	a.cfg.Club.Closing = []string{"01:00", "01:00", "01:00", "01:00", "03:00", "03:00", "03:00"}
	a.cfg.Club.Owners = []int64{1}
	check(t, a.init())
	check(t, a.init())
	check(t, a.calendar(time.Now()))
	_, e = db.Exec(`insert into member(id,name,role,registered) values (2,'Guest','guest',now()),(3,'Other','guest',now()),(4,'Staff','staff',now()),(5,'DJ','dj',now())`)
	check(t, e)
	return a
}
func TestAuth(t *testing.T) {
	now := time.Now()
	ts := fmt.Sprint(now.Unix())
	data := url.Values{"auth_date": {ts}, "user": {`{"id":42}`}}
	sig := mac(mac([]byte("WebAppData"), "test"), "auth_date="+ts+"\nuser="+data.Get("user"))
	data.Set("hash", hex.EncodeToString(sig))
	if telegramID(data.Encode(), "test", now) != 42 || telegramID(data.Encode(), "test", now.Add(6*time.Minute)) != 0 {
		t.Fatal("freshness")
	}
	data.Set("user", `{"id":43}`)
	if telegramID(data.Encode(), "test", now) != 0 {
		t.Fatal("tampering")
	}
}
func TestVenue(t *testing.T) {
	a := testApp(t)
	check(t, a.schedule(time.Now()))
	for _, id := range []int64{1, 2, 4, 5} {
		u, e := user(a.db.QueryRow(memberSQL+"where id=$1", id))
		check(t, e)
		w := httptest.NewRecorder()
		a.state(w, httptest.NewRequest("GET", "/api/state", nil), u)
		if w.Code != 200 {
			t.Fatalf("state %d: %s", id, w.Body.String())
		}
		var s map[string]any
		check(t, json.Unmarshal(w.Body.Bytes(), &s))
		if len(s["desks"].([]any)) != 11 || id == 2 && s["people"] != nil {
			t.Fatal("desk or privacy")
		}
	}
	date := time.Now().In(a.loc).AddDate(0, 0, 1).Format(time.DateOnly)
	b := Action{Op: "book", Key: "repeat", Desk: 1, Seats: 6, PS: true, Date: date + "T17:00"}
	check(t, a.perform(2, b))
	check(t, a.perform(2, b))
	if a.perform(3, b) == nil {
		t.Fatal("overlap")
	}
	b.Date = date + "T19:00"
	check(t, a.perform(3, b))
	if a.perform(2, Action{Op: "role", UID: 3, Value: "owner"}) == nil {
		t.Fatal("upgrade")
	}
	check(t, a.perform(1, Action{Op: "schedule", ID: 7, UID: 4, Key: "s"}))
	check(t, a.perform(4, Action{Op: "intro", ID: 7, Text: "Смена", Key: "post"}))
	check(t, a.perform(4, Action{Op: "swap", ID: 7, UID: 1, Key: "swap"}))
	check(t, a.perform(1, Action{Op: "take", ID: 7, Key: "take"}))
}
func TestSale(t *testing.T) {
	a := testApp(t)
	_, e := a.db.Exec("delete from shifts;insert into shifts(id,day,slot,starts,ends,worker) values(900,current_date,2,now()-interval '1 hour',now()+interval '1 hour',4)")
	check(t, e)
	send := func(id int64, b Action) { t.Helper(); b.Key = secret(); check(t, a.perform(id, b)) }
	if a.perform(2, Action{Op: "order", Value: "hookah"}) == nil {
		t.Fatal("offsite")
	}
	send(4, Action{Op: "seat", UID: 2, Desk: 11})
	for i, item := range []string{"hookah", "tea", "tea", "set"} {
		send(2, Action{Op: "order", Value: item, Tea: "green"})
		for _, state := range []string{"accepted", "ready", "served"} {
			send(4, Action{Op: "advance", ID: int64(i + 1), Value: state})
		}
	}
	_, e = a.db.Exec("update orders set promo=true")
	check(t, e)
	send(4, Action{Op: "pay", ID: 1, Value: "card"})
	if a.perform(4, Action{Op: "pay", ID: 1, Value: "card"}) == nil {
		t.Fatal("double payment")
	}
	send(4, Action{Op: "close", ID: 900})
	var paid, earned int
	check(t, a.db.QueryRow("select paid from visits where id=1").Scan(&paid))
	check(t, a.db.QueryRow("select base+rate*(totals->>'hookahs')::int+tea_rate*(totals->>'paid_teas')::int from shift_report where id=900").Scan(&earned))
	if paid != 195000 || earned != 32500 {
		t.Fatal(paid, earned)
	}
}
func TestLedger(t *testing.T) {
	a := testApp(t)
	amt := 100
	check(t, a.perform(1, Action{Op: "ledger", Value: "salary", UID: 4, Qty: 1, Amount: &amt, Text: "pay", Key: "add"}))
	amt = 200
	check(t, a.perform(1, Action{Op: "correct", ID: 1, Qty: 1, Amount: &amt, Text: "pay", Key: "edit"}))
	_, e := a.db.Exec("insert into ledger(kind,employee,label,qty,amount,author,created) values('salary',4,'pay',1,200,1,now()-interval '10 minutes')")
	check(t, e)
	for _, q := range []string{"update ledger set amount=1 where id=2", "delete from ledger where id=1"} {
		if _, e = a.db.Exec(q); e == nil {
			t.Fatal("unlocked")
		}
	}
}
func TestRegister(t *testing.T) {
	a := testApp(t)
	a.cfg.Club.PhoneRegistration = true
	a.cfg.Club.Consent = "demo"
	a.cfg.Club.Policy = "demo"
	m := &tbot.Message{Chat: &tbot.Chat{ID: 99, Type: tbot.ChatTypePrivate}, From: &tbot.User{ID: 99, FirstName: "Test"}, Text: "Мне есть 18 лет"}
	check(t, a.ServeUpdate(&tbot.Update{ID: 10, Message: m}))
	m.Text = "Согласен · " + a.cfg.documentVersion()[:12]
	check(t, a.ServeUpdate(&tbot.Update{ID: 11, Message: m}))
	m.Text = ""
	m.Contact = &tbot.Contact{UserID: 1, PhoneNumber: "00000000000"}
	check(t, a.ServeUpdate(&tbot.Update{ID: 12, Message: m}))
	var ok bool
	check(t, a.db.QueryRow("select registered is null from member where id=99").Scan(&ok))
	if !ok {
		t.Fatal("foreign phone")
	}
	m.Contact.UserID = 99
	check(t, a.ServeUpdate(&tbot.Update{ID: 13, Message: m}))
	check(t, a.db.QueryRow("select registered is not null from member where id=99").Scan(&ok))
	if !ok {
		t.Fatal("own phone")
	}
	if strings.Contains(caption("Тест", "Смена", ""), "http") {
		t.Fatal("link")
	}
}

func TestCategories(t *testing.T) {
	for _, c := range []struct {
		tier                 string
		h, tea, wantH, wantT int
	}{
		{"base", -1, -1, 90000, 15000}, {"top", -1, -1, 80000, 10000}, {"vip", -1, -1, 70000, 0}, {"vip", 51000, 7000, 51000, 7000}} {
		u := User{Tier: c.tier, Hookah: c.h, Tea: c.tea}
		u.prices()
		if u.Hookah != c.wantH || u.Tea != c.wantT {
			t.Fatal(u)
		}
	}
}
func TestPostAndTrade(t *testing.T) {
	a := testApp(t)
	_, e := a.db.Exec(`update shifts set worker=case id when 7 then 4 else 1 end where id in (7,8);
 update member set announcements=true where id=2`)
	check(t, e)
	if a.perform(4, Action{Op: "swap", ID: 7, UID: 1, Other: 7, Key: "wrong-owner"}) == nil {
		t.Fatal("trade with another employee's shift")
	}
	check(t, a.perform(4, Action{Op: "swap", ID: 7, UID: 1, Other: 8, Key: "trade"}))
	check(t, a.perform(1, Action{Op: "take", ID: 7, Key: "take"}))
	var worker int
	check(t, a.db.QueryRow("select worker from shifts where id=8").Scan(&worker))
	if worker != 4 {
		t.Fatal("trade")
	}
	_, e = a.db.Exec(`update shifts set starts=now()+interval '30 min',intro='Привет',photo='test',approved=true where id=8`)
	check(t, e)
	for i := 0; i < 2; i++ {
		check(t, a.schedule(time.Now()))
	}
	var count int
	check(t, a.db.QueryRow("select count(*) from jobs where key like 'post:%' and recipient=2").Scan(&count))
	if count != 1 {
		t.Fatal("posts", count)
	}
	_, e = a.db.Exec("update jobs set result=123,state='sent' where recipient=2;update shifts set intro='Изменено' where id=8")
	check(t, e)
	check(t, a.schedule(time.Now()))
	var post string
	check(t, a.db.QueryRow("select body->>'message_id' from jobs where key like 'post:%' and recipient=2").Scan(&post))
	if post != "123" {
		t.Fatal(post)
	}
}
func TestRetentionAndSchedule(t *testing.T) {
	a := testApp(t)
	var n int
	check(t, a.db.QueryRow(`select count(*) from shifts where slot=2 and (ends at time zone 'Europe/Moscow')::time<>case when extract(isodow from day)>=5 then time '03:00' else time '01:00' end`).Scan(&n))
	if n != 0 {
		t.Fatal(n)
	}
	_, e := a.db.Exec(`update shifts set closed=now() where id=1;
 insert into tracks(uid,shift_id,title,source,file,state,started) select 2,1,'test','',n::text,'played',now() from generate_series(1,102)n;
 insert into likes select id,2 from tracks where id<=101`)
	check(t, e)
	check(t, a.cleanup())
	check(t, a.db.QueryRow("select count(*) from tracks where file is not null").Scan(&n))
	if n != 100 {
		t.Fatal(n)
	}
	if mp3valid(strings.NewReader("not an mp3")) {
		t.Fatal("invalid audio")
	}
}
func TestBookingRace(t *testing.T) {
	a := testApp(t)
	when := time.Now().In(a.loc).AddDate(0, 0, 2).Format(time.DateOnly) + "T14:00"
	outcomes := make(chan error, 2)
	for _, uid := range []int64{2, 3} {
		go func() { outcomes <- a.perform(uid, Action{Op: "book", Desk: 11, Seats: 2, Date: when, Key: "desk"}) }()
	}
	if (<-outcomes == nil) == (<-outcomes == nil) {
		t.Fatal("expected exactly one booking")
	}
}
func TestNoDemoInRelease(t *testing.T) {
	a := testApp(t)
	for _, path := range []string{"/demo", "/api/state", "/api/audio/1"} {
		w := httptest.NewRecorder()
		a.router().ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code == 200 {
			t.Fatal(path)
		}
	}
}

func TestDJLease(t *testing.T) {
	a := testApp(t)
	_, e := a.db.Exec("insert into sessions values($1,5,'web',now()+interval '1 hour')", digest("dj-session"))
	check(t, e)
	handler := a.router()
	for i, c := range []struct {
		tab, path string
		want      int
	}{{"a", "", 200}, {"b", "", 409}, {"a", "?stop", 200}, {"b", "", 200}} {
		r := httptest.NewRequest("POST", "/api/lease"+c.path, nil)
		r.Header.Set("X-Club", "1")
		r.Header.Set("X-Device", strings.Repeat(c.tab, 36))
		r.Header.Set("Cookie", "__Host-club=dj-session")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Fatal(i, w.Code, w.Body.String())
		}
	}
}

func TestTeaAllocation(t *testing.T) {
	a := testApp(t)
	_, e := a.db.Exec(`insert into visits(uid,desk) values(2,1);
 insert into orders(visit,shift_id,item,tea,hookah_price,tea_price,tier,promo,state,served_shift)
 values(1,1,'tea','black',0,15000,'base',true,'served',1),
 (1,1,'hookah','',90000,0,'base',true,'served',1),
 (1,1,'tea','green',0,15000,'base',true,'served',1),
 (1,1,'set','black',90000,15000,'base',true,'served',1),
 (1,2,'tea','black',0,15000,'base',false,'served',2),
 (1,2,'set','black',90000,15000,'base',false,'served',2)`)
	check(t, e)
	var amounts string
	var teas int
	check(t, a.db.QueryRow("select string_agg(total::text,',' order by id) from priced").Scan(&amounts))
	if amounts != "15000,90000,0,90000,15000,105000" {
		t.Fatal(amounts)
	}
	check(t, a.db.QueryRow("select (shift_totals(1)->>'paid_teas')::int").Scan(&teas))
	if teas != 0 {
		t.Fatal("unpaid")
	}
	_, e = a.db.Exec("update shifts set summary=shift_totals(1),closed=now() where id=1;update visits set paid=315000,ended=now(),paid_shift=2")
	check(t, e)
	check(t, a.db.QueryRow("select (totals->>'paid_teas')::int from shift_report where id=1").Scan(&teas))
	if teas != 1 {
		t.Fatal("late settlement", teas)
	}
}

func TestMiniAppLaunch(t *testing.T) {
	a := testApp(t)
	a.cfg.Club.URL = "https://example.test"
	m := &tbot.Message{Chat: &tbot.Chat{ID: 1, Type: tbot.ChatTypePrivate}, From: &tbot.User{ID: 1}, Text: "/start home"}
	check(t, a.ServeUpdate(&tbot.Update{ID: 100, Message: m}))
	var raw string
	check(t, a.db.QueryRow("select body->'reply_markup'->>'inline_keyboard' from jobs where key='reply:100'").Scan(&raw))
	if !strings.Contains(raw, "/app?view=book") || !strings.Contains(raw, "/staff") || !strings.Contains(raw, "/music") {
		t.Fatal(raw)
	}
}
