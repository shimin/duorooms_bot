package main

import (
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/skip2/go-qrcode"
)

// Prefer the employee on shift. A missing assignment must not lose requests.
func (a *App) serviceTask(tx *sql.Tx, worker int64, key, text string, buttons []object) error {
	var recipients []int64
	rows, err := tx.Query(`with active as (select id,role from member where registered is not null and role in ('staff','admin','owner'))
 select id from active where id=$1 or (role in ('admin','owner') and not exists(select from active where id=$1))`, worker)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			return err
		}
		recipients = append(recipients, id)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	hall := appButton("🛎️ Открыть зал", a.cfg.Club.URL+"/staff")
	var kb object
	if len(buttons) == 0 {
		kb = notificationButtons(hall)
	} else {
		kb = inline(buttons, []object{hall, actionButton("🏠 Главное меню", "menu:open")})
	}
	for _, id := range recipients {
		if err = job(tx, fmt.Sprintf("%s:%d", key, id), id, object{"text": text, "reply_markup": kb}, time.Now()); err != nil {
			return err
		}
	}
	return nil
}
func callback(title, op string, id int64) object {
	button := actionButton(title, fmt.Sprintf("%s:%d", op, id))
	if op == "seatNo" {
		button["style"] = "danger"
	} else {
		button["style"] = "success"
	}
	return button
}
func (a *App) bookingDecision(tx *sql.Tx, b Action) error {
	var uid int64
	var desk int
	var start time.Time
	if err := tx.QueryRow(`update bookings set confirmed=case when $2 then now() end,
 status=case when $2 then 'booked' else 'cancelled' end where id=$1 and status='booked' and confirmed is null and ends>now()
 returning uid,desk,starts`, b.ID, b.PS).Scan(&uid, &desk, &start); err != nil {
		return err
	}
	msg := "Бронь отклонена. Подберите другое время."
	if b.PS {
		msg = "Бронь подтверждена!"
	}
	return job(tx, fmt.Sprintf("booking-decision:%d", b.ID), uid, object{"text": fmt.Sprintf("%s\n\n🪑 Стол №%d\n📅 %s", msg, desk, start.In(a.loc).Format("02.01 в 15:04")),
		"reply_markup": notificationButtons(appButton("🛋️ Мои брони", a.cfg.Club.URL+"/app?view=book"))}, time.Now())
}

func (a *App) requestSeat(tx *sql.Tx, u User, b Action, worker int64) error {
	var id int64
	err := tx.QueryRow(`insert into seating(uid,desk,shared,expires)
 select $1,d.id,$3,now()+interval '20 minutes' from desks d where id=$2 and active
 and not exists(select from visits where uid=$1 and ended is null)
 and (select count(*) from visits where desk=d.id and ended is null)<d.seats
 and not exists(select from bookings where desk=d.id and status='booked' and starts<=now() and ends>now())
 and (not $3 or exists(select from visits where desk=d.id and ended is null))
 on conflict(uid) do update set desk=excluded.desk,shared=excluded.shared,expires=excluded.expires,id=excluded.id where seating.expires<=now()
 returning id`, u.ID, b.Desk, b.PS).Scan(&id)
	if err == sql.ErrNoRows {
		return problem("Стол недоступен или заявка уже отправлена. Если у вас бронь, обратитесь к сотруднику.")
	}
	if err != nil {
		return err
	}
	scope := "отдельный счёт"
	if b.PS {
		scope = "общий счёт"
	}
	return a.serviceTask(tx, worker, fmt.Sprintf("seat:%d", id), fmt.Sprintf("🪑 Посадка · стол №%d\n\n%s · %s\nУбедитесь, что гостю исполнилось 18 лет.", b.Desk, u.Name, scope), []object{callback("✅ Посадить", "seatOK", id), callback("✖️ Отклонить", "seatNo", id)})
}
func (a *App) seat(tx *sql.Tx, b Action) error {
	var req int64
	shared := false
	if b.Op == "seatOK" || b.Op == "seatNo" {
		req = b.ID
		if e := tx.QueryRow("delete from seating where id=$1 and expires>now() returning uid,desk,shared", req).Scan(&b.UID, &b.Desk, &shared); e != nil {
			return e
		}
		if b.Op == "seatNo" {
			return job(tx, fmt.Sprintf("seat-result:%d", req), b.UID, object{"text": "Посадку не подтвердили. Уточните стол у сотрудника."}, time.Now())
		}
		b.ID = 0
	} else if b.ID > 0 {
		if e := tx.QueryRow(`update bookings set status='seated' where id=$1 and status='booked' and confirmed is not null and starts<=now()+interval '15 minutes' and ends>now() returning uid,desk`, b.ID).Scan(&b.UID, &b.Desk); e != nil {
			return e
		}
	}
	var group int64
	if shared {
		if err := tx.QueryRow("select coalesce(party,id) from visits where desk=$1 and ended is null order by party nulls last,id limit 1", b.Desk).Scan(&group); err != nil {
			return problem("Компания уже закрыла счёт. Запросите новую посадку")
		}
		if err := exec(tx, "update visits set party=$1 where id=$1 and ended is null and not exists(select from instalments where bill=$1)", group); err != nil {
			return err
		}
	}
	if e := exec(tx, `insert into visits(uid,desk,booking,party) select m.id,d.id,nullif($3::bigint,0),nullif($4::bigint,0) from member m,desks d
 where m.id=$1 and m.registered is not null and d.id=$2 and d.active
 and (select count(*) from visits where desk=d.id and ended is null)<d.seats
 and not exists(select from visits where desk=d.id and ended is null and $3>0)
 and not exists(select from bookings where desk=d.id and status='booked' and starts<=now() and ends>now())`, b.UID, b.Desk, b.ID, group); e != nil {
		return e
	}
	if _, err := tx.Exec("delete from seating where uid=$1", b.UID); err != nil {
		return err
	}
	if req == 0 {
		return nil
	}
	return job(tx, fmt.Sprintf("seat-result:%d", req), b.UID, object{"text": fmt.Sprintf("🪑 Стол №%d · вы на месте\n\nМожно заказывать.", b.Desk),
		"reply_markup": inline([]object{primary(appButton("🍵 Меню", a.cfg.Club.URL+"/app?view=menu"))}, []object{appButton("🎵 Музыка", a.cfg.Club.URL+"/app?view=songs")})}, time.Now())
}

type OrderItem struct {
	Value, Tea string
	Qty        int
}

func (a *App) place(tx *sql.Tx, u User, b Action, now time.Time, shift, worker int64) error {
	if shift == 0 {
		return problem("Смена закрыта")
	}
	if b.Op == "order" {
		b.Lines = []OrderItem{{b.Value, b.Tea, 1}}
	}
	if len(b.Lines) == 0 || len(b.Lines) > 20 {
		return denied
	}
	var visit, batch int64
	var desk, count int
	if err := tx.QueryRow("select id,desk from visits where uid=$1 and ended is null", u.ID).Scan(&visit, &desk); err != nil {
		return problem("Заказ доступен после посадки. Обратитесь к сотруднику")
	}
	var settling bool
	if err := tx.QueryRow("select exists(select from visits v join instalments i on i.bill=coalesce(v.party,v.id) where v.id=$1)", visit).Scan(&settling); err != nil {
		return err
	}
	if settling {
		return problem("Уже начат расчёт по долям. Закройте счёт перед новым заказом")
	}
	if b.Op == "cart" && b.ID != visit {
		return problem("Изменился открытый счёт. Обновите меню")
	}
	var desc []string
	for _, line := range b.Lines {
		h, t := u.Hookah, u.Tea
		name := map[string]string{"hookah": "Кальян", "tea": "Чай", "set": "Кальян + чай"}[line.Value]
		if name == "" || line.Qty < 1 || line.Qty > 20 || count+line.Qty > 20 {
			return denied
		}
		count += line.Qty
		if line.Value == "hookah" {
			t = 0
			line.Tea = ""
		} else {
			if line.Tea != "black" && line.Tea != "green" {
				return denied
			}
			if line.Tea == "black" {
				name += " · чёрный"
			} else {
				name += " · зелёный"
			}
		}
		if line.Value == "tea" {
			h = 0
		}
		desc = append(desc, fmt.Sprintf("%s × %d", name, line.Qty))
		for range line.Qty {
			var id int64
			err := tx.QueryRow(`insert into orders(visit,shift_id,item,tea,hookah_price,tea_price,tier,promo)
 values($1,$2,$3,$4,$5,$6,$7,$8) returning id`, visit, shift, line.Value, line.Tea, h, t, u.Tier, now.Hour() >= 12 && now.Hour() < 18).Scan(&id)
			if err != nil {
				return err
			}
			if batch == 0 {
				batch = id
			}
			if err = exec(tx, "insert into order_batch values($1,$2)", id, batch); err != nil {
				return err
			}
		}
	}
	if b.Op == "cart" {
		var charge int64
		if err := tx.QueryRow("select sum(total) from priced join order_batch on line=id where batch=$1", batch).Scan(&charge); err != nil {
			return err
		}
		if b.Amount == nil || int64(*b.Amount) != charge {
			return problem("Цена изменилась. Обновите меню и проверьте сумму перед отправкой")
		}
	}
	return a.serviceTask(tx, worker, fmt.Sprintf("order:%d", batch), fmt.Sprintf("🧾 Заказ №%d · стол №%d\n\n%s", batch, desk, strings.Join(desc, "\n")), []object{callback("✅ Принять", "acceptBatch", batch)})
}

func (a *App) orderQR(w http.ResponseWriter, r *http.Request, u User) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var ok bool
	if err != nil || a.db.QueryRow("select exists(select from order_batch b join orders o on o.id=b.line join visits v on v.id=o.visit where b.batch=$1 and v.uid=$2 and v.ended is null)", id, u.ID).Scan(&ok) != nil || !ok {
		http.NotFound(w, r)
		return
	}
	img, err := qrcode.Encode(fmt.Sprintf("https://t.me/%s?start=order_%d", a.cfg.Club.Username, id), qrcode.Medium, 360)
	if err != nil {
		http.Error(w, "QR", 500)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Write(img)
}
