package main

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shimin/tbot"
)

func TestReservationTask(t *testing.T) {
	a := testApp(t)
	_, err := a.db.Exec("update shifts set worker=4")
	check(t, err)
	b := Action{Op: "book", Key: "first", Desk: 4, Seats: 2, Date: time.Now().In(a.loc).AddDate(0, 0, 1).Format(time.DateOnly) + "T14:30"}
	check(t, a.perform(2, b))
	var ok bool
	check(t, a.db.QueryRow("select exists(select from jobs where key='booking:1:4' and recipient=4) and exists(select from bookings where id=1 and confirmed is null)").Scan(&ok))
	if !ok {
		t.Fatal("task missing")
	}
	b.Op = "rebook"
	b.ID = 1
	b.Key = "rescheduled"
	check(t, a.perform(2, b))
	decision := Action{Op: "bookingDecision", ID: 1, PS: true, Key: "decision"}
	if a.perform(1, decision) == nil {
		t.Fatal("stale decision")
	}
	decision.ID = 2
	if a.perform(2, decision) == nil {
		t.Fatal("self-confirmed")
	}
	check(t, a.perform(1, decision))
	decision.Key = "second"
	decision.PS = false
	if a.perform(1, decision) == nil {
		t.Fatal("re-decided")
	}
	check(t, a.db.QueryRow("select exists(select from jobs where key='booking-decision:2' and recipient=2) and exists(select from bookings where id=2 and confirmed is not null)").Scan(&ok))
	if !ok {
		t.Fatal("decision missing")
	}
}

func TestBookingComment(t *testing.T) {
	a := testApp(t)
	_, err := a.db.Exec("update shifts set worker=4")
	check(t, err)
	start := time.Now().In(a.loc).AddDate(0, 0, 1).Format(time.DateOnly) + "T14:15"
	const note = "Приготовьте кальян к 14:15 💨"
	body := fmt.Sprintf(`{"op":"book","key":"booking-comment","desk":4,"seats":2,"date":%q,"comment":"  %s  "}`, start, note)
	w := httptest.NewRecorder()
	a.action(w, httptest.NewRequest("POST", "/api/action", strings.NewReader(body)), User{ID: 2})
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	verify := func(id int64, want string) {
		t.Helper()
		var comment, msg string
		check(t, a.db.QueryRow(`select b.comment,j.body->>'text' from bookings b
			join jobs j on j.key='booking:'||b.id||':4' where b.id=$1 and b.status='booked'`, id).Scan(&comment, &msg))
		if comment != want || strings.Contains(msg, "Пожелание гостя") != (want != "") || !strings.Contains(msg, want) {
			t.Fatalf("unexpected comment %q or staff message %q", comment, msg)
		}
	}
	verify(1, note)
	for _, u := range []User{{ID: 2, Role: "guest"}, {ID: 3, Role: "guest"}, {ID: 4, Role: "staff"}} {
		w := httptest.NewRecorder()
		a.state(w, httptest.NewRequest("GET", "/api/state", nil), u)
		if w.Code != 200 || strings.Contains(w.Body.String(), note) != (u.ID != 3) {
			t.Fatalf("wrong comment visibility for member %d", u.ID)
		}
	}
	var clean bool
	check(t, a.db.QueryRow("select not exists(select from orders) and not exists(select from audit where data->>'comment' is not null)").Scan(&clean))
	if !clean {
		t.Fatal("comment unexpectedly created an order or appeared in the audit log")
	}
	move := Action{Op: "rebook", Key: secret(), ID: 1, Desk: 5, Seats: 2, Date: start}
	check(t, a.perform(2, move))
	verify(2, note) // Legacy requests without a comment preserve the original.
	changed := strings.Repeat("я", 300)
	move.ID, move.Key, move.Comment = 2, secret(), &changed
	check(t, a.perform(2, move))
	verify(3, changed)
	tooLong := changed + "я"
	move.ID, move.Key, move.Comment = 3, secret(), &tooLong
	if a.perform(2, move) == nil {
		t.Fatal("accepted oversized comment")
	}
	verify(3, changed)
	empty := "  "
	move.Key, move.Comment = secret(), &empty
	check(t, a.perform(2, move))
	verify(4, "")
	check(t, a.perform(2, Action{Op: "withdraw", Key: secret()}))
	check(t, a.db.QueryRow("select not exists(select from bookings where uid=2 and comment<>'')").Scan(&clean))
	if !clean {
		t.Fatal("retained comments after membership withdrawal")
	}
}

func TestSharedOrder(t *testing.T) {
	a := testApp(t)
	_, err := a.db.Exec(`delete from shifts;insert into shifts(id,day,slot,starts,ends,worker) values(900,current_date,2,now()-interval '1 hour',now()+interval '1 hour',4);
 update member set tier='top' where id=3`)
	check(t, err)
	send := func(id int64, b Action) { t.Helper(); b.Key = secret(); check(t, a.perform(id, b)) }
	verify := func(q string) {
		t.Helper()
		var ok bool
		check(t, a.db.QueryRow(q).Scan(&ok))
		if !ok {
			t.Fatal(q)
		}
	}
	send(2, Action{Op: "requestSeat", Desk: 11})
	if a.perform(2, Action{Op: "order", Value: "hookah"}) == nil {
		t.Fatal("order before seating")
	}
	send(4, Action{Op: "seatOK", ID: 1})
	send(3, Action{Op: "requestSeat", Desk: 11, PS: true})
	send(4, Action{Op: "seatOK", ID: 2})
	verify("select count(*)=2 from visits where party=1 and ended is null")
	if a.perform(1, Action{Op: "requestSeat", Desk: 11}) == nil {
		t.Fatal("table full")
	}
	price := 5
	b := Action{Op: "cart", ID: 1, Lines: []OrderItem{{Value: "hookah", Qty: 2}}, Amount: &price, Key: "one-cart"}
	if a.perform(2, b) == nil {
		t.Fatal("wrong amount accepted")
	}
	verify("select count(*)=0 from orders")
	price = 180000
	check(t, a.perform(2, b))
	check(t, a.perform(2, b))
	verify("select count(*)=2 from orders")
	var batch int64
	check(t, a.db.QueryRow("select min(batch) from order_batch").Scan(&batch))
	verify("select count(*)=1 from jobs where key like 'order:%' and recipient=4")
	for _, id := range []int64{2, 3} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/api/order-qr/1", nil)
		r.SetPathValue("id", fmt.Sprint(batch))
		a.orderQR(w, r, User{ID: id})
		if id == 2 && (w.Code != 200 || w.Header().Get("Content-Type") != "image/png") || id == 3 && w.Code != 404 {
			t.Fatal("QR access", id, w.Code)
		}
	}
	send(3, Action{Op: "order", Value: "hookah"})
	if a.perform(3, Action{Op: "acceptBatch", ID: batch}) == nil {
		t.Fatal("guest accepted batch")
	}
	m := &tbot.Message{Chat: &tbot.Chat{ID: 4, Type: tbot.ChatTypePrivate}}
	q := &tbot.CallbackQuery{Message: m, From: &tbot.User{ID: 4}, Data: fmt.Sprintf("acceptBatch:%d", batch)}
	check(t, a.ServeUpdate(&tbot.Update{ID: 91, CallbackQuery: q}))
	verify("select count(*)=2 from orders where state='accepted' and worker=4")
	amount := 260000
	pay := Action{Op: "pay", Qty: 7, Amount: &amount, Value: "card", ID: 1}
	if a.perform(4, pay) == nil {
		t.Fatal("unserved group payment")
	}
	send(4, Action{Op: "advance", ID: batch + 2, Value: "accepted"})
	for i := range int64(3) {
		for _, state := range []string{"ready", "served"} {
			send(4, Action{Op: "advance", ID: batch + i, Value: state})
		}
	}
	pay.ID = 2
	if a.perform(4, pay) == nil {
		t.Fatal("paid subordinate bill")
	}
	pay.ID = 1
	send(4, pay)
	if a.perform(4, pay) == nil {
		t.Fatal("duplicate pay")
	}
	verify("select count(*)=2 and sum(paid)=260000 and min(parts)=7 from visits where ended is not null")
	verify("select shift_totals(900)->>'bills'='1' and shift_totals(900)->>'paid'='260000'")
	verify("select paid=80000 from visits where uid=3")
}

func TestTableHintAndReadiness(t *testing.T) {
	a := testApp(t)
	m := &tbot.Message{Chat: &tbot.Chat{ID: 2, Type: tbot.ChatTypePrivate}, From: &tbot.User{ID: 2}, Text: "/start table_04"}
	check(t, a.ServeUpdate(&tbot.Update{ID: 321, Message: m}))
	var body string
	check(t, a.db.QueryRow("select body::text from jobs where key='reply:321'").Scan(&body))
	if !strings.Contains(body, "table=4&view=menu") {
		t.Fatal(body)
	}
	s := httptest.NewTLSServer(a.router())
	defer s.Close()
	a.cfg.Club.URL = s.URL
	if !a.probe(t.Context(), s.Client()) {
		t.Fatal("TLS probe")
	}
	a.cfg.Club.URL = s.URL + "/wrong"
	if a.probe(t.Context(), s.Client()) {
		t.Fatal("wrong site")
	}
	a.tg = new(tbot.Client)
	m.Text = "/login"
	check(t, a.ServeUpdate(&tbot.Update{ID: 322, Message: m}))
	check(t, a.db.QueryRow("select body::text from jobs where key='reply:322'").Scan(&body))
	if strings.Contains(body, "https:") || strings.Contains(body, "код") {
		t.Fatal("login released before site was ready")
	}
}
