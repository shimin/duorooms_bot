package main

import (
	"database/sql"
	"fmt"
	"time"
)

// Each day in the preview contains a source pair followed by a destination
// pair. A changed assignment invalidates the entire preview.
func (a *App) copyWeek(tx *sql.Tx, u User, b Action) error {
	if !u.manager() || len(b.Shifts) == 0 || len(b.Shifts) > 28 || len(b.Shifts)%4 != 0 {
		return denied
	}
	monday, err := time.Parse(time.DateOnly, b.Date)
	if err != nil || monday.Weekday() != time.Monday {
		return denied
	}
	seen := map[time.Time]bool{}
	for i := 0; i < len(b.Shifts); i += 4 {
		var start time.Time
		var workers [2]int64
		for j, p := range b.Shifts[i : i+4] {
			var worker int64
			var d string
			if err = tx.QueryRow(`select day::text,coalesce(worker,0) from shifts
    where id=$1 and revision=$2 and slot=$3 and ($4 or (starts>now() and closed is null and worker is null))
    for update`, p.ID, p.Revision, j%2+1, j < 2).Scan(&d, &worker); err != nil {
				return staleRoster
			}
			if j == 0 {
				start, err = time.Parse(time.DateOnly, d)
				if err != nil || start.Before(monday) || !start.Before(monday.AddDate(0, 0, 7)) || seen[start] {
					return staleRoster
				}
				seen[start] = true
			}
			if d != start.AddDate(0, 0, 7*(j/2)).Format(time.DateOnly) {
				return staleRoster
			}
			if j < 2 {
				if worker == 0 {
					return staleRoster
				}
				workers[j] = worker
			} else if err = a.assign(tx, p.ID, workers[j-2], false); err != nil {
				return err
			}
		}
	}
	return nil
}

func (a *App) handover(tx *sql.Tx, u User, b Action, shift int64) error {
	if shift == 0 || !u.staff() {
		return denied
	}
	if b.Op == "handover" {
		if !u.manager() || b.ID != shift {
			return denied
		}
		var id int64
		if err := tx.QueryRow(`insert into handovers(shift_id,revision,outgoing,incoming,requested_by)
  select s.id,s.revision,s.worker,m.id,$4 from shifts s,member m
  where s.id=$1 and s.revision=$2 and m.id=$3 and m.registered is not null and not m.paused
  and m.role in ('staff','owner','admin') and s.worker is distinct from m.id returning id`,
			shift, b.Revision, b.UID, u.ID).Scan(&id); err != nil {
			return staleRoster
		}
		return job(tx, fmt.Sprintf("handover:%d", id), b.UID, object{"text": "🛎️ Передача смены\n\nВам предлагают принять текущую смену. Проверьте зал и открытые счета.",
			"reply_markup": inline(
				[]object{primary(appButton("📅 График смен", a.cfg.Club.URL+"/staff?view=shifts"))},
				[]object{appButton("🛎️ Открыть зал", a.cfg.Club.URL+"/staff")},
			)}, time.Now())
	}
	var outgoing, incoming int64
	if err := tx.QueryRow(`select coalesce(h.outgoing,0),h.incoming from handovers h join shifts s on s.id=h.shift_id
 where h.id=$1 and s.id=$2 and h.revision=s.revision and h.outgoing is not distinct from s.worker
 and h.accepted is null and h.cancelled is null for update`, b.ID, shift).Scan(&outgoing, &incoming); err != nil {
		return staleRoster
	}
	if _, err := tx.Exec("update jobs set state='cancelled' where key=$1 and state='pending'", fmt.Sprintf("handover:%d", b.ID)); err != nil {
		return err
	}
	if b.Op == "cancelHandover" {
		if !u.manager() && u.ID != incoming {
			return denied
		}
		return exec(tx, "update handovers set cancelled=now() where id=$1", b.ID)
	}
	if u.ID != incoming || u.Paused {
		return denied
	}
	if outgoing != 0 {
		if err := exec(tx, `update handovers h set accepted=now(),per_item=m.per_item,per_tea=m.per_tea,
  fixed=case when exists(select from handovers old where old.shift_id=h.shift_id and old.accepted is not null and old.outgoing is not null) then 0 else m.fixed end
  from member m where h.id=$1 and m.id=h.outgoing`, b.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(`insert into served_before_transfer select id,$2 from orders
   where served_shift=$1 and state='served' on conflict do nothing`, shift, b.ID); err != nil {
			return err
		}
	} else if err := exec(tx, "update handovers set accepted=now() where id=$1", b.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(`update orders set worker=$1 where state in ('accepted','ready') and visit in (select id from visits where ended is null)`, incoming); err != nil {
		return err
	}
	if err := exec(tx, `update shifts set worker=$1,revision=revision+1,confirmed_at=now(),swap_to=null,swap_shift=null,
 intro='',link='',photo='',approved=false,custom_post=true where id=$2`, incoming, shift); err != nil {
		return err
	}
	if outgoing != 0 {
		return job(tx, fmt.Sprintf("transferred:%d", b.ID), outgoing, object{"text": "Смена передана. Ваши поданные позиции сохранены в отчёте."}, time.Now())
	}
	return nil
}
