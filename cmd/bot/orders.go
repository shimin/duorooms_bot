package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type ShiftPick struct {
	ID       int64 `json:"id"`
	Revision int64 `json:"revision"`
}

type Action struct {
	Lines                                            []OrderItem `json:",omitempty"`
	Shifts                                           []ShiftPick `json:",omitempty"`
	picture                                          []byte
	Op, Key, Text, Value, Date, End, Tea, Link, File string
	ID, UID, Other, Revision                         int64
	Desk, Seats, Slot, Qty                           int
	Amount, Rate, TeaRate                            *int
	PS                                               bool
}

var denied = errors.New("Действие недоступно. Проверьте права, параметры и состояние записи")

func exec(tx *sql.Tx, q string, args ...any) error {
	res, e := tx.Exec(q, args...)
	if e != nil {
		return e
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return denied
	}
	return nil
}
func (a *App) action(w http.ResponseWriter, r *http.Request, u User) {
	var b Action
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if !u.staff() {
			http.Error(w, denied.Error(), 403)
			return
		}
		if err := readPhoto(r, w, &b); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
	} else {
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 12000))
		d.DisallowUnknownFields()
		if d.Decode(&b) != nil {
			http.Error(w, "Проверьте поля", 400)
			return
		}
	}
	if len(b.Key) < 12 || len(b.Key) > 80 || len(b.Text) > 900 || len(b.Value) > 150 || len(b.Link) > 1024 || b.File != "" {
		http.Error(w, "Проверьте поля", 400)
		return
	}
	if (b.Op == "play" || b.Op == "skip") && !a.controls(r, r.Header.Get("X-Device")) {
		http.Error(w, "Сначала включите пульт", 409)
		return
	}
	if b.Op == "logout" {
		cookie, _ := r.Cookie(a.cookie())
		a.db.Exec("delete from sessions where digest=$1", digest(cookie.Value))
		reply(w, true)
		return
	}
	err := a.perform(u.ID, b)
	if err != nil {
		msg := denied.Error()
		var validation problem
		if errors.As(err, &validation) {
			msg = string(validation)
		}
		http.Error(w, msg, 409)
		return
	}
	reply(w, true)
}

type problem string

func (p problem) Error() string { return string(p) }
func (a *App) perform(uid int64, b Action) error {
	tx, e := a.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	// One venue. Serialize short mutations across UI, bot and scheduled jobs.
	if _, e = tx.Exec("select pg_advisory_xact_lock(206212)"); e != nil {
		return e
	}
	u, e := user(tx.QueryRow(memberSQL+"where id=$1 and registered is not null", uid))
	if e != nil {
		return denied
	}
	payload, _ := json.Marshal(b)
	r, e := tx.Exec("insert into audit(uid,action,data,request_id) values($1,$2,$3,$4) on conflict do nothing", uid, b.Op, payload, fmt.Sprint(uid, "/", b.Key))
	if e != nil {
		return e
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return nil
	}
	var now time.Time
	if e = tx.QueryRow("select now()").Scan(&now); e != nil {
		return e
	}
	now = now.In(a.loc)
	var shift, worker int64
	e = tx.QueryRow("select id,coalesce(worker,0) from shifts where starts<=now() and ends>now() and closed is null").Scan(&shift, &worker)
	if e != nil && e != sql.ErrNoRows {
		return e
	}
	// Let the evening cashier finish open bills after closing time.
	if shift == 0 && (b.Op == "pay" || b.Op == "acceptBatch" || b.Op == "advance" || b.Op == "reject") {
		e = tx.QueryRow("select id,coalesce(worker,0) from shifts where slot=2 and ends<=now() and ends>now()-interval '6 hours' and closed is null order by ends desc limit 1").Scan(&shift, &worker)
		if e != nil {
			return denied
		}
	}
	if e = a.apply(tx, u, b, now, shift, worker); e != nil {
		return e
	}
	return tx.Commit()
}
func (a *App) apply(tx *sql.Tx, u User, b Action, now time.Time, shift, worker int64) error {
	onDuty := shift != 0 && (u.manager() || u.Role == "staff" && worker == u.ID)
	switch b.Op {
	case "withdraw":
		if u.Role != "guest" || b.UID != 0 || a.demo {
			return denied
		}
		msg, err := withdrawMembership(tx, u.ID)
		if err != nil {
			return err
		}
		return job(tx, "withdraw:"+fmt.Sprint(u.ID)+":"+b.Key, u.ID, object{"text": msg, "reply_markup": object{"remove_keyboard": true}}, now)
	case "book", "rebook":
		start, e := time.ParseInLocation("2006-01-02T15:04", b.Date, a.loc)
		if e != nil || start.Before(now) || start.After(now.AddDate(0, 0, 30)) || start.Minute()%15 != 0 || b.Seats < 1 {
			return problem("Выберите время в ближайшие 30 дней с шагом в 15 минут")
		}
		end := start.Add(2 * time.Hour)
		if b.Op == "rebook" {
			if e = exec(tx, "update bookings set status='cancelled' where id=$1 and uid=$2 and status='booked'", b.ID, u.ID); e != nil {
				return e
			}
		}
		var booking int64
		e = tx.QueryRow(`insert into bookings(uid,desk,guests,starts,ends)
 select $1,d.id,$2,$3,$4 from desks d where id=$5 and active and seats>=$2 and ps=$6
 and exists(select from shifts s join shifts t using(day) where s.slot=1 and t.slot=2 and $3>=s.starts and $4<=t.ends and t.closed is null)
 and not exists(select from bookings where (desk=d.id or uid=$1) and status in ('booked','seated') and starts<$4 and ends>$3) returning id`, u.ID, b.Seats, start, end, b.Desk, b.PS).Scan(&booking)
		if e == sql.ErrNoRows {
			return problem("Нет подходящего свободного стола в это время. Проверьте вместимость, PS и часы работы")
		}
		if e != nil {
			return e
		}
		if worker == 0 {
			if err := tx.QueryRow("select coalesce((select worker from shifts where starts<=$1 and ends>$1 limit 1),0)", start).Scan(&worker); err != nil {
				return err
			}
		}
		return a.serviceTask(tx, worker, fmt.Sprintf("booking:%d", booking), fmt.Sprintf("Заявка на бронь · стол №%d · %s · гостей %d. Свяжитесь с гостем и подтвердите бронь в зале.", b.Desk, start.Format("02.01 15:04"), b.Seats), nil)
	case "bookingDecision":
		if !u.manager() && !onDuty {
			return denied
		}
		return a.bookingDecision(tx, b)
	case "cancel":
		return exec(tx, "update bookings set status='cancelled' where id=$1 and status='booked' and (uid=$2 or $3)", b.ID, u.ID, u.manager())
	case "announcements":
		return exec(tx, "update member set announcements=$1 where id=$2", b.PS, u.ID)
	case "subscribe":
		return exec(tx, "update member set marketing=$1 where id=$2", b.PS, u.ID)
	case "order", "cart":
		return a.place(tx, u, b, now, shift, worker)
	case "acceptBatch":
		if !onDuty {
			return denied
		}
		return exec(tx, "update orders set state='accepted',worker=$2 where id in(select line from order_batch where batch=$1) and state='new'", b.ID, u.ID)
	case "requestSeat":
		if shift == 0 {
			return problem("Смена закрыта")
		}
		return a.requestSeat(tx, u, b, worker)
	case "cancelSeat":
		return exec(tx, "delete from seating where uid=$1 and id=$2", u.ID, b.ID)
	case "desk":
		if !u.manager() {
			return denied
		}
		return exec(tx, "insert into desks(id,seats,ps) values($1,$2,$3) on conflict(id) do update set seats=$2,ps=$3,active=true", b.Desk, b.Seats, b.PS)
	case "seat", "seatOK", "seatNo":
		if !onDuty {
			return denied
		}
		return a.seat(tx, b)
	case "move":
		if !onDuty {
			return denied
		}
		return exec(tx, `update visits set desk=$2 where id=$1 and party is null and ended is null and exists(select from desks where id=$2 and active and seats>(select count(*) from visits where desk=$2 and ended is null)) and not exists(select from bookings where desk=$2 and status='booked' and starts<=now() and ends>now())`, b.ID, b.Desk)
	case "advance":
		if !onDuty {
			return denied
		}
		return exec(tx, `update orders set state=$2,worker=coalesce(worker,$3),served_shift=case when $2='served' then $4 end
 where id=$1 and (worker is null or worker=$3 or $5 or shift_id<>$4) and (state,$2::text) in (('new','accepted'),('accepted','ready'),('ready','served'))`, b.ID, b.Value, u.ID, shift, u.manager())
	case "reject":
		if !onDuty || strings.TrimSpace(b.Text) == "" {
			return denied
		}
		return exec(tx, "update orders set state='cancelled',reason=$2 where id=$1 and state in ('new','accepted','ready')", b.ID, b.Text)
	case "pay":
		if !onDuty {
			return denied
		}
		if b.Qty == 0 {
			b.Qty = 1
		}
		if b.Qty < 1 || b.Qty > 100 {
			return denied
		}
		var count int
		var total int64
		if err := tx.QueryRow(`select count(*),coalesce(sum((select sum(total) from priced where visit=v.id)),0)
 from visits v where v.ended is null and (v.id=$1 or v.party=$1)
 and not exists(select from orders o join visits g on g.id=o.visit where (g.id=$1 or g.party=$1)
 and o.state not in ('served','cancelled'))`, b.ID).Scan(&count, &total); err != nil {
			return err
		}
		if count == 0 {
			return problem("Сначала подайте или отмените оставшиеся позиции")
		}
		if b.Amount != nil && int64(*b.Amount) != total {
			return problem("Сумма изменилась. Проверьте счёт ещё раз")
		}
		if count > 1 && b.Amount == nil {
			return denied
		}
		if e := exec(tx, `update visits v set ended=now(),paid_shift=$2,payment=$3,cashier=$4,parts=$5,
 paid=(select coalesce(sum(total),0) from priced where visit=v.id)
 where (v.id=$1 or v.party=$1) and ended is null and (v.party is null or v.party=$1)`, b.ID, shift, b.Value, u.ID, b.Qty); e != nil {
			return e
		}
		_, e := tx.Exec("update bookings set status='finished' where id in(select booking from visits where id=$1 or party=$1)", b.ID)
		return e
	case "link", "track", "like", "play", "skip", "raise", "mode", "dismiss":
		return a.music(tx, u, b, shift)
	}
	return a.team(tx, u, b, now)
}
