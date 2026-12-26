package main

import (
	"database/sql"
	"fmt"
	"time"
)

const staleRoster = problem("График изменился. Обновите страницу и проверьте смены ещё раз")

// Called under the same transaction lock as schedule, swap and take. A stale
// selection rolls back the status change together with every assignment.
func (a *App) roster(tx *sql.Tx, u User, b Action) error {
	if !u.manager() {
		return denied
	}
	var role string
	var paused bool
	if err := tx.QueryRow("select role,paused from member where id=$1 and registered is not null for update", b.UID).Scan(&role, &paused); err != nil {
		return denied
	}
	if role != "staff" && u.Role != "owner" {
		return denied
	}
	if b.Op == "hire" {
		if role != "guest" {
			return denied
		}
		if err := exec(tx, "update member set role='staff',paused=false where id=$1", b.UID); err != nil {
			return err
		}
	} else {
		if role != "staff" && role != "admin" && role != "owner" {
			return denied
		}
		if paused == (b.Op == "pause") {
			return problem("Статус сотрудника уже изменился. Обновите страницу")
		}
		if err := exec(tx, "update member set paused=$1 where id=$2", b.Op == "pause", b.UID); err != nil {
			return err
		}
	}
	target := b.UID
	if b.Op == "pause" {
		target = b.Other
		if target == b.UID || target < 0 {
			return denied
		}
		var n int
		if err := tx.QueryRow("select count(*) from shifts where worker=$1 and starts>now() and closed is null", b.UID).Scan(&n); err != nil {
			return err
		}
		if n != len(b.Shifts) {
			return staleRoster
		}
		if _, err := tx.Exec("update shifts set swap_to=null,swap_shift=null where swap_to=$1", b.UID); err != nil {
			return err
		}
	}
	for _, pick := range b.Shifts {
		var worker int64
		if err := tx.QueryRow("select coalesce(worker,0) from shifts where id=$1 and revision=$2 and starts>now() and closed is null for update", pick.ID, pick.Revision).Scan(&worker); err != nil {
			return staleRoster
		}
		if (b.Op == "pause" && worker != b.UID) || worker == target {
			return staleRoster
		}
		if err := a.assign(tx, pick.ID, target, false); err != nil {
			return err
		}
	}
	return nil
}

// Zero leaves a position open. Assignment and announcement approval are independent.
func (a *App) assign(tx *sql.Tx, id, worker int64, accepted bool) error {
	var old int64
	var starts, ends time.Time
	if err := tx.QueryRow("select coalesce(worker,0),starts,ends from shifts where id=$1 and starts>now() and closed is null for update", id).Scan(&old, &starts, &ends); err != nil {
		return staleRoster
	}
	if worker != 0 {
		var active bool
		if err := tx.QueryRow("select exists(select from member where id=$1 and role in ('staff','admin','owner') and not paused and registered is not null)", worker).Scan(&active); err != nil {
			return err
		}
		if !active {
			return problem("Сотрудник недоступен для назначения")
		}
	}
	if old == worker {
		return nil
	}
	if _, err := tx.Exec("update jobs set state='cancelled' where state='pending' and (key like $1 or key like $2)", fmt.Sprintf("post:%d:%%", id), fmt.Sprintf("assignment:%d:%%", id)); err != nil {
		return err
	}
	if _, err := tx.Exec("update shifts set swap_to=null,swap_shift=null where swap_shift=$1", id); err != nil {
		return err
	}
	if _, err := tx.Exec("delete from calendar_posts where shift_id=$1", id); err != nil {
		return err
	}
	var rev int64
	if err := tx.QueryRow(`update shifts set worker=nullif($2::bigint,0),swap_to=null,swap_shift=null,
   revision=revision+1,confirmed_at=case when $3 then now() end,
   custom_post=false,approved=false,photo='',intro='',link=''
   where id=$1 returning revision`, id, worker, accepted).Scan(&rev); err != nil {
		return err
	}
	if worker == 0 || accepted {
		return nil
	}
	callback := fmt.Sprintf("assignment:%d:%d", id, rev)
	caption := fmt.Sprintf("📅 Новая смена\n\n%s–%s по Москве.\nПодтвердите, что сможете выйти.", starts.In(a.loc).Format("02.01.2006 с 15:04"), ends.In(a.loc).Format("15:04"))
	return job(tx, callback, worker, object{"text": caption, "reply_markup": inline(
		[]object{{"text": "✅ Подтвердить смену", "callback_data": callback, "style": "success"}},
		[]object{appButton("📅 График смен", a.cfg.Club.URL+"/staff?view=shifts")},
	)}, time.Now())
}

func confirmShift(tx *sql.Tx, u User, b Action) error {
	if !u.staff() || u.Paused || b.Revision <= 0 {
		return denied
	}
	if err := exec(tx, `update shifts set confirmed_at=coalesce(confirmed_at,now()) where worker=$1 and id=$2 and revision=$3 and starts>now() and closed is null`, u.ID, b.ID, b.Revision); err != nil {
		return problem("Назначение больше не действует")
	}
	_, err := tx.Exec("update jobs set state='cancelled' where key=$1 and state='pending'", fmt.Sprintf("assignment:%d:%d", b.ID, b.Revision))
	return err
}
