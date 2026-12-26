package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shimin/tbot"
)

func TestWithdrawAndRejoin(t *testing.T) {
	a := testApp(t)
	a.cfg.Club.PhoneRegistration = true
	a.cfg.Club.Consent = "consent"
	a.cfg.Club.Policy = "policy"
	v := a.cfg.documentVersion()
	_, err := a.db.Exec(`
 update member set tier='vip',hookah=50000,tea=0,phone='+00000000001',marketing=true,announcements=true,agreed=now(),consent='prior' where id=2;
 insert into bookings(id,uid,desk,guests,starts,ends,confirmed,status) values
 (11,2,4,2,now()+interval '1 day',now()+interval '26 hours',null,'booked'),
 (12,2,5,2,now()+interval '2 days',now()+interval '50 hours',now(),'booked'),
 (13,2,6,2,now()-interval '30 min',now()+interval '90 min',now(),'seated'),
 (14,3,7,2,now()+interval '2 days',now()+interval '50 hours',now(),'booked'),
 (15,2,8,2,now()-interval '5 days',now()-interval '4 days',now(),'finished');
 insert into visits(id,uid,desk,booking) values(21,2,6,13);
 insert into orders(visit,shift_id,item,tea,hookah_price,tea_price,tier,promo,state) values(21,1,'hookah','',50000,0,'vip',false,'served');
 insert into seating(id,uid,desk,shared,expires) values(31,2,8,true,now()+interval '10 minutes');
 insert into table_hint values(2,8,now()+interval '10 minutes');
 insert into jobs(key,recipient,body) values ('remind:12',2,'{}'),('promo:test:2',2,'{}'),('seat:31:4',4,'{}'),('booking:11:4',4,'{}'),('booking:14:4',4,'{}'),('order:1:4',4,'{}');
 insert into sessions values ('other',3,'web',now()+interval '1 hour')`)
	check(t, err)
	_, err = a.db.Exec(`insert into sessions values($1,2,'web',now()+interval '1 hour'),($2,2,'code',now()+interval '1 hour')`, digest("old"), digest("pending"))
	check(t, err)
	verify := func(q string) {
		t.Helper()
		var ok bool
		check(t, a.db.QueryRow(q).Scan(&ok))
		if !ok {
			t.Fatal(q)
		}
	}
	server := a.router()
	get := func(path string, code int) {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", path, nil)
		req.AddCookie(&http.Cookie{Name: a.cookie(), Value: "old"})
		server.ServeHTTP(w, req)
		if w.Code != code {
			t.Fatal(path, w.Code)
		}
	}
	login := func(code string, status int) {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/login", strings.NewReader(fmt.Sprintf(`{"code":%q}`, code)))
		req.Header.Set("X-Club", "1")
		server.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatal("login", w.Code, w.Body.String())
		}
	}
	var n int64 = 100
	send := func(text string, contact *tbot.Contact) string {
		t.Helper()
		n++
		m := &tbot.Message{Chat: &tbot.Chat{ID: 2, Type: tbot.ChatTypePrivate}, From: &tbot.User{ID: 2, FirstName: "Test"}, Text: text, Contact: contact}
		check(t, a.ServeUpdate(&tbot.Update{ID: n, Message: m}))
		var body string
		check(t, a.db.QueryRow("select body::text from jobs where key=$1", fmt.Sprintf("reply:%d", n)).Scan(&body))
		return body
	}
	get("/api/session", 200)
	msg := send("/revoke", nil)
	if !strings.Contains(msg, "Членство остановлено") || !strings.Contains(msg, "без посадки — 2") {
		t.Fatal(msg)
	}
	verify("select registered is null and phone is null and agreed is null and consent is null and not marketing and not announcements and tier='base' and hookah is null and tea is null from member where id=2")
	verify("select not exists(select from sessions where uid=2) and exists(select from sessions where uid=3)")
	verify("select count(*)=2 from bookings where id in (11,12) and status='cancelled'")
	verify("select count(*)=3 from bookings where (id,status) in ((13,'seated'),(14,'booked'),(15,'finished'))")
	verify("select not exists(select from table_hint where uid=2) and not exists(select from seating where uid=2)")
	verify("select count(*)=4 from jobs where state='cancelled' and key in('remind:12','promo:test:2','seat:31:4','booking:11:4')")
	verify("select count(*)=2 from jobs where state='pending' and key in('booking:14:4','order:1:4')")
	verify("select v.ended is null and p.total=50000 and p.tier='vip' from visits v join priced p on v.id=p.visit where v.id=21")
	for _, path := range []string{"/api/state", "/api/session", "/api/client-report?uid=2"} {
		get(path, 401)
	}
	login("pending", 401)
	if a.perform(2, Action{Op: "announcements", PS: true, Key: secret()}) == nil {
		t.Fatal("inactive account used")
	}
	if a.perform(1, Action{Op: "tier", UID: 2, Value: "top", Key: secret()}) == nil {
		t.Fatal("inactive tier updated")
	}
	if a.perform(1, Action{Op: "bookingDecision", ID: 11, PS: true, Key: secret()}) == nil {
		t.Fatal("cancelled booking confirmed")
	}
	if strings.Contains(send("/login", nil), "Одноразовый код") {
		t.Fatal("code available")
	}
	send("/revoke", nil)
	verify("select count(*)=1 from consent_log where member_id=2 and kind='withdraw'")
	check(t, a.init())
	contact := &tbot.Contact{UserID: 2, PhoneNumber: "00000000001"}
	send("", contact)
	agree := "Согласен · " + v[:12]
	if strings.Contains(send(agree, nil), "request_contact") {
		t.Fatal("accepted old consent without fresh age acknowledgment")
	}
	verify("select registered is null and phone is null and consent is null from member where id=2")
	send("Мне есть 18 лет", nil)
	if !strings.Contains(send(agree, nil), "request_contact") {
		t.Fatal("no contact request")
	}
	send("", &tbot.Contact{UserID: 3, PhoneNumber: "00000000002"})
	verify("select registered is null and phone is null from member where id=2")
	send("", contact)
	again, err := user(a.db.QueryRow(memberSQL + "where id=2 and registered is not null"))
	check(t, err)
	if again.Tier != "base" || again.Hookah != 90000 || again.Tea != 15000 || again.Marketing {
		t.Fatal("membership benefits restored")
	}
	verify("select count(*)=2 from bookings where status='cancelled' and uid=2")
	get("/api/session", 401)
	login("pending", 401)
	_, err = a.db.Exec("insert into sessions values($1,2,'code',now()+interval '1 minute')", digest("newcode"))
	check(t, err)
	login("newcode", 200)
	check(t, a.perform(1, Action{Op: "tier", UID: 2, Value: "top", Key: secret()}))
	verify("select tier='top' from member where id=2")
}

func TestWithdrawFromGuestProfile(t *testing.T) {
	a := testApp(t)
	_, err := a.db.Exec(`update member set tier='top',registered=now() where id=2`)
	check(t, err)
	_, err = a.db.Exec("insert into sessions values($1,2,'web',now()+interval '1 hour')", digest("test-guest"))
	check(t, err)
	submit := func(uid int64, status int) {
		t.Helper()
		body, _ := json.Marshal(Action{Op: "withdraw", Key: secret(), UID: uid})
		r := httptest.NewRequest("POST", "/api/action", strings.NewReader(string(body)))
		r.AddCookie(&http.Cookie{Name: a.cookie(), Value: "test-guest"})
		r.Header.Set("X-Club", "1")
		w := httptest.NewRecorder()
		a.router().ServeHTTP(w, r)
		if w.Code != status {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	submit(3, 409)
	submit(0, 200)
	submit(0, 401)
	var ok bool
	check(t, a.db.QueryRow(`select (select registered is null and tier='base' from member where id=2)
 and (select registered is not null from member where id=3)
 and (select count(*)=1 from jobs where recipient=2 and key like 'withdraw:%')`).Scan(&ok))
	if !ok {
		t.Fatal("wrong guest or missing notification")
	}
}
