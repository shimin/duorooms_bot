package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func scenario(t *testing.T) (*App, func(int64, Action), func(string)) {
	t.Helper()
	a := testApp(t)
	_, err := a.db.Exec(`delete from shifts;
 insert into shifts(id,day,slot,worker,starts,ends) values(900,current_date,2,4,now()-interval '1h',now()+interval '1h');
 insert into visits(uid,desk) values(2,1);`)
	check(t, err)
	return a, func(uid int64, b Action) {
			t.Helper()
			b.Key = secret()
			if err := a.perform(uid, b); err != nil {
				t.Fatal(b.Op, err)
			}
		}, func(q string) {
			t.Helper()
			var ok bool
			check(t, a.db.QueryRow(q).Scan(&ok))
			if !ok {
				t.Fatal(q)
			}
		}
}

func TestSplitReceipts(t *testing.T) {
	a, send, verify := scenario(t)
	_, err := a.db.Exec(`update visits set party=1;insert into visits(uid,desk,party) values(3,1,1);
 insert into orders(visit,item,shift_id,served_shift,state,tea,hookah_price,tea_price,tier,promo) values
 (1,'hookah',900,900,'served','',90000,0,'base',false),
 (2,'hookah',900,900,'served','',80000,0,'top',false)`)
	check(t, err)
	amount := 170000
	b := Action{Op: "payPart", ID: 1, Qty: 3, Amount: &amount, Value: "cash", Key: "first"}
	check(t, a.perform(4, b))
	check(t, a.perform(4, b))
	verify("select count(*)=1 and sum(amount)=56667 from instalments")
	verify("select shift_totals(900)->>'cash'='56667' and shift_totals(900)->>'bills'='0'")
	for _, bad := range []Action{{Op: "payPart", ID: 1, Qty: 3, Amount: &amount, Value: "cash"}, {Op: "pay", ID: 1, Amount: &amount, Value: "cash"}, {Op: "payPart", ID: 1, Revision: 1, Qty: 2, Amount: &amount, Value: "card"}} {
		if a.perform(4, bad) == nil {
			t.Fatal("stale receipt")
		}
	}
	if a.perform(3, Action{Op: "order", Value: "hookah"}) == nil {
		t.Fatal("order after partial payment")
	}
	_, err = a.db.Exec(`update shifts set ends=now(),slot=1 where id=900;
 insert into shifts(id,day,slot,worker,starts,ends) values(901,current_date,2,4,now(),now()+interval '1h')`)
	check(t, err)
	send(4, Action{Op: "close", ID: 900})
	b.Revision = 1
	b.Value = "card"
	send(4, b)
	b.Revision = 2
	b.Value = "transfer"
	send(4, b)
	verify("select count(*)=2 and sum(paid)=170000 and count(payment)=0 from visits where ended is not null")
	verify("select shift_totals(901)->>'card'='56667' and shift_totals(901)->>'transfer'='56666' and shift_totals(901)->>'bills'='1'")
	verify("select sum((totals->>'paid')::bigint)=170000 from shift_report")
	if a.perform(4, Action{Op: "pay", ID: 1, Value: "cash"}) == nil {
		t.Fatal("closed twice")
	}
}

func TestLiveHandoverAccrual(t *testing.T) {
	a, send, verify := scenario(t)
	_, err := a.db.Exec(`insert into member(id,name,role,registered,per_item) values(6,'New','staff',now(),13000);
 insert into orders(visit,item,shift_id,served_shift,state,tea,hookah_price,tea_price,tier,promo,worker)
 values(1,'hookah',900,900,'served','',90000,0,'base',false,4),
 (1,'set',900,null,'accepted','green',90000,15000,'base',false,4)`)
	check(t, err)
	offer := Action{Op: "handover", ID: 900, UID: 6}
	if a.perform(4, offer) == nil {
		t.Fatal("staff initiated assignment")
	}
	send(1, offer)
	verify("select worker=4 from shifts")
	accept := Action{Op: "acceptHandover", ID: 1}
	if a.perform(1, accept) == nil {
		t.Fatal("third party accepted")
	}
	send(6, accept)
	verify("select worker=6 and confirmed_at is not null from shifts")
	if a.perform(4, Action{Op: "advance", ID: 2, Value: "ready"}) == nil {
		t.Fatal("old duty rights")
	}
	send(6, Action{Op: "advance", ID: 2, Value: "ready"})
	send(6, Action{Op: "advance", ID: 2, Value: "served"})
	verify("select earned=13000 from payroll where worker=6")
	send(6, Action{Op: "pay", ID: 1, Value: "card"})
	send(6, Action{Op: "close", ID: 900})
	_, err = a.db.Exec("update member set fixed=0,per_item=0,per_tea=0")
	check(t, err)
	verify("select earned=20000 and hookahs=1 from payroll where worker=4")
	verify("select earned=15500 and paid_teas=1 from payroll where worker=6")
	verify("select sum(earned)=35500 from payroll")
	verify("select count(*)=1 and sum((totals->>'paid')::bigint)=195000 from shift_report")
}

func TestCopyWeekTransaction(t *testing.T) {
	a := testApp(t)
	now := time.Now().In(a.loc)
	monday := now.AddDate(0, 0, 7)
	for monday.Weekday() != time.Monday {
		monday = monday.AddDate(0, 0, 1)
	}
	b := Action{Op: "copyWeek", Date: monday.Format(time.DateOnly), Key: "copy"}
	for _, offset := range []int{0, 7, 1, 8} {
		for slot := 1; slot <= 2; slot++ {
			var pick ShiftPick
			check(t, a.db.QueryRow("select id,revision from shifts where day=$1 and slot=$2", monday.AddDate(0, 0, offset).Format(time.DateOnly), slot).Scan(&pick.ID, &pick.Revision))
			if offset < 7 {
				_, err := a.db.Exec("update shifts set worker=4 where id=$1", pick.ID)
				check(t, err)
			}
			b.Shifts = append(b.Shifts, pick)
		}
	}
	if a.perform(4, b) == nil {
		t.Fatal("staff copy")
	}
	b.Shifts[7].Revision++
	if a.perform(1, b) == nil {
		t.Fatal("stale preview")
	}
	var n int
	check(t, a.db.QueryRow("select count(*) from shifts where worker=4").Scan(&n))
	if n != 4 {
		t.Fatal("partial copy")
	}
	b.Shifts[7].Revision--
	check(t, a.perform(1, b))
	check(t, a.db.QueryRow("select count(*) from jobs where key like 'assignment:%' and recipient=4").Scan(&n))
	if n != 4 {
		t.Fatal("missing confirmations", n)
	}
	b.Key = "again"
	if a.perform(1, b) == nil {
		t.Fatal("overwrote existing shifts")
	}
}

func TestMusicConsole(t *testing.T) {
	a, send, verify := scenario(t)
	send(2, Action{Op: "link", Link: "https://music.yandex.ru/album/1/track/1", Text: "link"})
	if a.perform(2, Action{Op: "attach", ID: 1, File: "a.mp3"}) == nil {
		t.Fatal("guest attached to moderation queue")
	}
	send(5, Action{Op: "attach", ID: 1, File: "a.mp3"})
	send(2, Action{Op: "like", ID: 1})
	send(5, Action{Op: "mode", Value: "yandex", Text: "radio"})
	if a.perform(5, Action{Op: "play", ID: 1}) == nil {
		t.Fatal("guest playback in background-only mode")
	}
	send(5, Action{Op: "mode", Value: "mixed", Text: "music"})
	send(5, Action{Op: "play", ID: 1})
	send(5, Action{Op: "skip", ID: 1})
	send(2, Action{Op: "track", File: "a.mp3", Text: "repeat"})
	if a.perform(2, Action{Op: "like", ID: 2}) == nil {
		t.Fatal("double vote")
	}
	verify("select count(*)=1 and sum(votes)=1 from music_rating")
	send(5, Action{Op: "play", ID: 2})
	_, err := a.db.Exec("insert into sessions values($1,5,'web',now()+interval '1 hour')", digest("dj-session"))
	check(t, err)
	for _, req := range []struct {
		tab  string
		ms   int
		want int
	}{{"a", 0, 200}, {"a", 4500, 200}, {"b", 5000, 409}} {
		r := httptest.NewRequest("POST", fmt.Sprintf("/api/lease?id=2&ms=%d", req.ms), nil)
		r.Header.Set("Cookie", "__Host-club=dj-session")
		r.Header.Set("X-Club", "1")
		r.Header.Set("X-Device", strings.Repeat(req.tab, 36))
		w := httptest.NewRecorder()
		a.router().ServeHTTP(w, r)
		if w.Code != req.want {
			t.Fatal(w.Code)
		}
	}
	verify("select position_ms=4500 from tracks where id=2")
	for _, u := range []User{{ID: 5, Role: "dj"}, {ID: 2, Role: "guest"}} {
		w := httptest.NewRecorder()
		a.state(w, httptest.NewRequest("GET", "/api/state", nil), u)
		var data struct {
			Queue []struct {
				Votes      int
				PositionMS int `json:"position_ms"`
			}
		}
		check(t, json.Unmarshal(w.Body.Bytes(), &data))
		if len(data.Queue) != 1 || data.Queue[0].Votes != 1 || (data.Queue[0].PositionMS == 4500) != u.dj() {
			t.Fatal("queue", data)
		}
	}
}

func TestExtensionDownload(t *testing.T) {
	w := httptest.NewRecorder()
	(&App{}).router().ServeHTTP(w, httptest.NewRequest("GET", "/2k-dj.zip", nil))
	z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	check(t, err)
	if len(z.File) != 2 || z.File[0].Name != "manifest.json" || z.File[1].Name != "mixer.js" {
		t.Fatal("package")
	}
}

func TestTargetedPrices(t *testing.T) {
	a, send, verify := scenario(t)
	now := time.Now().In(a.loc).Add(-12 * time.Hour)
	hookah, tea := 72000, 6000
	b := Action{Op: "offer", Date: now.Format(time.DateOnly), End: now.AddDate(0, 0, 1).Format(time.DateOnly), Amount: &hookah, Rate: &tea}
	if a.perform(4, b) == nil {
		t.Fatal("unauthorized offer")
	}
	send(1, b)
	if a.perform(1, b) == nil {
		t.Fatal("overlapping offers")
	}
	send(2, Action{Op: "order", Value: "hookah"})
	send(1, Action{Op: "tier", UID: 2, Value: "top"})
	send(2, Action{Op: "order", Value: "hookah"})
	send(1, Action{Op: "tier", UID: 2, Value: "vip"})
	send(2, Action{Op: "order", Value: "hookah"})
	b.UID = 2
	hookah = 60000
	tea = 0
	send(1, b)
	send(2, Action{Op: "order", Value: "hookah"})
	send(2, Action{Op: "withdraw"})
	verify("select cancelled is not null from offers where vip=2")
	verify("select string_agg(hookah_price::text,',' order by id)='90000,72000,70000,60000' from orders")
}

func TestRetryAndCancelBooking(t *testing.T) {
	a, send, verify := scenario(t)
	_, err := a.db.Exec(`insert into bookings(uid,desk,guests,starts,ends) values(3,5,1,now()+interval '1h',now()+interval '3h')`)
	check(t, err)
	send(4, Action{Op: "retryBooking", ID: 1})
	verify("select retry_at>now()+interval '14 minutes' from bookings where id=1")
	if a.perform(4, Action{Op: "retryBooking", ID: 1}) == nil {
		t.Fatal("duplicate callback")
	}
	_, err = a.db.Exec("update bookings set retry_at=now()-interval '1 minute'")
	check(t, err)
	check(t, a.schedule(time.Now()))
	check(t, a.schedule(time.Now()))
	verify("select count(*)=1 from jobs where key like 'booking:1:retry:%' and recipient=4 and state='pending'")
	send(3, Action{Op: "cancel", ID: 1})
	verify("select count(*)=0 from jobs where key like 'booking:1:%' and state='pending'")
}
