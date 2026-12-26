package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"strings"
	"time"
)

func validLink(link string) bool {
	if link == "" {
		return true
	}
	x, e := url.Parse(link)
	return e == nil && x.Scheme == "https" && x.User == nil && (x.Host == "t.me" || x.Host == "instagram.com" || x.Host == "www.instagram.com")
}
func (a *App) team(tx *sql.Tx, u User, b Action, now time.Time) error {
	switch b.Op {
	case "channel":
		if !u.manager() {
			return denied
		}
		if b.PS {
			if a.tg == nil {
				return problem("Демо без Telegram")
			}
			me, e := a.tg.GetMe()
			if e != nil {
				return denied
			}
			var rights struct {
				Post bool `json:"can_post_messages"`
				Edit bool `json:"can_edit_messages"`
			}
			if a.tg.Do("getChatMember", object{"chat_id": "@komnatyroom", "user_id": me.ID}, &rights) != nil || !rights.Post || !rights.Edit {
				return problem("Дайте боту права публиковать и редактировать сообщения в @komnatyroom")
			}
		}
		return exec(tx, "insert into settings values('channel',$1) on conflict(key) do update set val=$1", fmt.Sprint(b.PS))
	case "pause", "resume", "hire":
		return a.roster(tx, u, b)
	case "confirmShift":
		return confirmShift(tx, u, b)
	case "role":
		if u.Role != "owner" || b.UID == u.ID {
			return denied
		}
		if b.Value == "staff" {
			var role string
			if tx.QueryRow("select role from member where id=$1", b.UID).Scan(&role) != nil {
				return denied
			}
			if role == "guest" {
				b.Op = "hire"
				return a.roster(tx, u, b)
			}
		}
		if b.Value == "guest" || b.Value == "dj" {
			var scheduled bool
			if e := tx.QueryRow("select exists(select from shifts where worker=$1 and ends>now() and closed is null)", b.UID).Scan(&scheduled); e != nil {
				return e
			}
			if scheduled {
				return problem("Сначала освободите будущие смены и завершите текущую")
			}
			if _, e := tx.Exec("update shifts set swap_to=null, swap_shift=null where swap_to=$1", b.UID); e != nil {
				return e
			}
		}
		return exec(tx, "update member set role=$1,paused=case when $1 in ('guest','dj') then false else paused end where id=$2 and registered is not null", b.Value, b.UID)
	case "offer", "stopOffer":
		return a.offer(tx, u, b, now)
	case "tier", "rates":
		if !u.manager() {
			return denied
		}
		if b.Op == "tier" {
			if b.Value != "vip" {
				b.Amount, b.Rate = nil, nil
				if _, err := tx.Exec("update offers set cancelled=now() where vip=$1 and cancelled is null", b.UID); err != nil {
					return err
				}
			}
			return exec(tx, "update member set tier=$1,hookah=$2,tea=$3 where id=$4 and registered is not null", b.Value, b.Amount, b.Rate, b.UID)
		}
		if b.Amount == nil || b.Rate == nil || b.TeaRate == nil {
			return denied
		}
		return exec(tx, "update member set fixed=$1,per_item=$2,per_tea=$4 where id=$3 and role in ('staff','admin','owner')", b.Amount, b.Rate, b.UID, b.TeaRate)
	case "scheduleDay":
		if !u.manager() || b.UID <= 0 || b.Other <= 0 || len(b.Shifts) != 2 {
			return denied
		}
		var day string
		for i, pick := range b.Shifts {
			var date string
			if err := tx.QueryRow(`select day::text from shifts where id=$1 and revision=$2 and slot=$3
                and worker is null and starts>now() and closed is null for update`, pick.ID, pick.Revision, i+1).Scan(&date); err != nil || i == 1 && day != date {
				return staleRoster
			}
			day = date
		}
		if err := a.assign(tx, b.Shifts[0].ID, b.UID, false); err != nil {
			return err
		}
		return a.assign(tx, b.Shifts[1].ID, b.Other, false)
	case "schedule":
		if !u.manager() {
			return denied
		}
		if b.UID <= 0 {
			return denied
		}
		var revision int64
		if err := tx.QueryRow("select revision from shifts where id=$1", b.ID).Scan(&revision); err != nil || b.Revision != revision {
			return staleRoster
		}
		return a.assign(tx, b.ID, b.UID, false)
	case "swap":
		if !u.staff() || u.Paused || b.UID == u.ID {
			return denied
		}
		return exec(tx, `update shifts set swap_to=$2,swap_shift=nullif($4::bigint,0) where id=$1 and worker=$3 and starts>now()
 and ($4=0 or exists(select from shifts where id=$4 and worker=$2 and starts>now()))
 and exists(select from member where id=$2 and registered is not null and not paused and role in ('admin','owner','staff'))`, b.ID, b.UID, u.ID, b.Other)
	case "take":
		if !u.staff() || u.Paused {
			return denied
		}
		var id, other, original int64
		if tx.QueryRow("select swap_to,coalesce(swap_shift,0),worker from shifts where id=$1 and swap_to=$2 and starts>now()", b.ID, u.ID).Scan(&id, &other, &original) != nil {
			return denied
		}
		if other != 0 {
			var valid bool
			if tx.QueryRow("select worker=$1 from shifts where id=$2", id, other).Scan(&valid) != nil || !valid {
				return denied
			}
			if e := a.assign(tx, other, original, true); e != nil {
				return e
			}
		}
		return a.assign(tx, b.ID, id, true)
	case "publishDemo":
		return a.demoPublication(tx, u, b)
	case "intro":
		return savePost(tx, u, b)
	case "close":
		if !u.staff() && u.Role != "staff" {
			return denied
		}
		var slot int
		var owner int64
		var end time.Time
		e := tx.QueryRow("select slot,coalesce(worker,0),ends from shifts where id=$1 and starts<=now() and closed is null", b.ID).Scan(&slot, &owner, &end)
		if e != nil || (!u.manager() && owner != u.ID) {
			return denied
		}
		if now.Before(end) && slot == 1 {
			return problem("Дневную смену можно закрыть с 18:00")
		}
		if slot == 2 {
			var open bool
			if e = tx.QueryRow("select exists(select from visits where ended is null and started<$1)", end).Scan(&open); e != nil {
				return e
			}
			if open {
				return problem("Сначала закройте счета")
			}
		}
		if e = exec(tx, `update shifts s set worker=m.id,closed=now(),fixed=m.fixed,per_item=m.per_item,per_tea=m.per_tea,summary=shift_totals(s.id)
 from member m where s.id=$1 and m.id=coalesce(s.worker,$2)`, b.ID, u.ID); e != nil {
			return e
		}
		if _, err := tx.Exec("update handovers set cancelled=now() where shift_id=$1 and accepted is null and cancelled is null", b.ID); err != nil {
			return err
		}
		return expireMusic(tx, b.ID)
	case "need":
		if !u.staff() || b.Text == "" {
			return denied
		}
		return exec(tx, "insert into supplies(employee,label,qty) values($1,$2,$3)", u.ID, b.Text, b.Qty)
	case "ledger", "correct":
		if !u.manager() || b.Amount == nil || b.Text == "" {
			return denied
		}
		if b.Op == "correct" {
			var prev []byte
			if e := tx.QueryRow("select to_jsonb(l) from ledger l where id=$1", b.ID).Scan(&prev); e != nil {
				return e
			}
			if _, e := tx.Exec("insert into audit(uid,action,data) values($1,'before-correction',$2)", u.ID, prev); e != nil {
				return e
			}
			return exec(tx, "update ledger set label=$2,qty=$3,amount=$4 where id=$1 and clock_timestamp()<created+interval '10 minutes'", b.ID, b.Text, b.Qty, b.Amount)
		}
		var entry int64
		e := tx.QueryRow(`insert into ledger(kind,employee,label,qty,amount,author) select $1,id,$3,$4,$5,$6 from member where id=$2 and role in ('owner','admin','staff') returning id`, b.Value, b.UID, b.Text, b.Qty, b.Amount, u.ID).Scan(&entry)
		if e != nil {
			return e
		}
		if b.ID > 0 && b.Value == "purchase" {
			return exec(tx, "update supplies set purchased=$2 where id=$1 and employee=$3 and purchased is null", b.ID, entry, b.UID)
		}
		return nil
	case "notify":
		if !u.manager() || !a.cfg.Club.Promotions || b.Text == "" {
			return denied
		}
		_, e := tx.Exec(`insert into jobs(key,recipient,body) select 'promo:'||$1::text||':'||id,id,jsonb_build_object('text',$2::text) from member where marketing and registered is not null`, b.Key, b.Text)
		return e
	}
	return denied
}
func job(tx *sql.Tx, key string, to int64, body any, due time.Time) error {
	data, e := json.Marshal(body)
	if e != nil {
		return e
	}
	_, e = tx.Exec("insert into jobs(key,recipient,body,due) values($1,$2,$3,$4) on conflict do nothing", key, to, data, due)
	return e
}
func plainCaption(name, intro string) string {
	return intro + "\n\n" + strings.TrimSpace(name) + "\nБронь: 37-62-18\nСтрого 18+"
}
func caption(name, intro, link string) string {
	name = html.EscapeString(strings.TrimSpace(name))
	if name != "" && link != "" && validLink(link) {
		name = `<a href="` + html.EscapeString(link) + `">` + name + `</a>`
	}
	return plainCaption(name, html.EscapeString(intro))
}
