package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

type ShiftPick struct {
	ID       int64 `json:"id"`
	Revision int64 `json:"revision"`
}

type Action struct {
	Lines                                            []OrderItem `json:",omitempty"`
	Shifts                                           []ShiftPick `json:",omitempty"`
	Comment                                          *string     `json:"comment,omitempty"`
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
	if (b.Op == "play" || b.Op == "skip" || b.Op == "mode") && !a.controls(r, r.Header.Get("X-Device")) {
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
	// Store guest notes on the reservation only, outside the permanent audit log.
	audit := b
	audit.Comment = nil
	payload, _ := json.Marshal(audit)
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
	if shift == 0 && (b.Op == "pay" || b.Op == "payPart" || b.Op == "acceptBatch" || b.Op == "advance" || b.Op == "reject") {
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
	case "handover", "acceptHandover", "cancelHandover":
		return a.handover(tx, u, b, shift)
	case "copyWeek":
		return a.copyWeek(tx, u, b)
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
		var comment string
		if b.Op == "rebook" {
			e = tx.QueryRow("update bookings set status='cancelled' where id=$1 and uid=$2 and status='booked' returning comment", b.ID, u.ID).Scan(&comment)
			if e == sql.ErrNoRows {
				return denied
			}
			if e != nil {
				return e
			}
		}
		// Older clients omit the field. An explicit empty string clears the note.
		if b.Comment != nil {
			comment = strings.TrimSpace(*b.Comment)
			if utf8.RuneCountInString(comment) > 300 || strings.ContainsRune(comment, 0) {
				return problem("Проверьте комментарий к брони. Максимум 300 символов")
			}
		}
		var booking int64
		e = tx.QueryRow(`insert into bookings(uid,desk,guests,starts,ends,comment)
 select $1,d.id,$2,$3,$4,$7 from desks d where id=$5 and active and seats>=$2 and ps=$6
 and exists(select from shifts s join shifts t using(day) where s.slot=1 and t.slot=2 and $3>=s.starts and $4<=t.ends and t.closed is null)
 and not exists(select from bookings where (desk=d.id or uid=$1) and status in ('booked','seated') and starts<$4 and ends>$3) returning id`, u.ID, b.Seats, start, end, b.Desk, b.PS, comment).Scan(&booking)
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
		msg := fmt.Sprintf("🛋️ Новая бронь · стол №%d\n\n📅 %s\n👥 Гостей — %d", b.Desk, start.Format("02.01 в 15:04"), b.Seats)
		if comment != "" {
			msg += "\n💬 Пожелание гостя — " + strings.Join(strings.Fields(comment), " ")
		}
		return a.serviceTask(tx, worker, fmt.Sprintf("booking:%d", booking), msg+"\n\nПозвоните гостю и подтвердите бронь в зале.", nil)
	case "retryBooking", "missed":
		if !u.manager() && !onDuty {
			return denied
		}
		if b.Op == "missed" {
			return exec(tx, `update bookings set status='missed' where id=$1 and status='booked' and confirmed is not null and starts<=now()`, b.ID)
		}
		return exec(tx, `update bookings set retry_at=now()+interval '15 minutes',attempts=attempts+1
  where id=$1 and status='booked' and confirmed is null and retry_at is null and ends>now()+interval '15 minutes'`, b.ID)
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
		if b.PS && !a.cfg.Club.Promotions {
			return denied
		}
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
		return exec(tx, `update visits set desk=$2 where id=$1 and party is null and ended is null and not exists(select from instalments where bill=$1) and exists(select from desks where id=$2 and active and seats>(select count(*) from visits where desk=$2 and ended is null)) and not exists(select from bookings where desk=$2 and status='booked' and starts<=now() and ends>now())`, b.ID, b.Desk)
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
	case "pay", "payPart":
		if !onDuty {
			return denied
		}
		return settle(tx, u, b, shift)
	case "link", "attach", "track", "like", "play", "skip", "raise", "mode", "dismiss", "fulfilled":
		return a.music(tx, u, b, shift)
	}
	return a.team(tx, u, b, now)
}
