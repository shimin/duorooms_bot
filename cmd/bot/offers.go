package main

import (
	"database/sql"
	"time"
)

func (a *App) offer(tx *sql.Tx, u User, b Action, now time.Time) error {
	if !u.manager() {
		return denied
	}
	if b.Op == "stopOffer" {
		return exec(tx, "update offers set cancelled=now() where id=$1 and cancelled is null", b.ID)
	}
	first, e1 := time.ParseInLocation(time.DateOnly, b.Date, a.loc)
	last, e2 := time.ParseInLocation(time.DateOnly, b.End, a.loc)
	if e1 != nil || e2 != nil || last.Before(first) || b.End < now.Add(-12*time.Hour).Format(time.DateOnly) || b.UID < 0 ||
		b.Amount == nil || b.Rate == nil || *b.Amount < 0 || *b.Rate < 0 {
		return problem("Укажите период и две цены")
	}
	hookah, tea := 80000, 10000
	if b.UID > 0 {
		if err := tx.QueryRow("select coalesce(hookah,70000),coalesce(tea,0) from member where id=$1 and registered is not null and tier='vip'", b.UID).Scan(&hookah, &tea); err != nil {
			return denied
		}
	}
	if *b.Amount > hookah || *b.Rate > tea || (*b.Amount == hookah && *b.Rate == tea) {
		return problem("Снизьте хотя бы одну цену. Повышение цен через скидку недоступно")
	}
	err := exec(tx, `insert into offers(vip,first_day,last_day,hookah,tea,author)
 select nullif($1::bigint,0),$2::date,$3::date,$4,$5,$6
 where not exists(select from offers where coalesce(vip,0)=$1 and cancelled is null and first_day<=$3::date and last_day>=$2::date)`, b.UID, b.Date, b.End, b.Amount, b.Rate, u.ID)
	if err == denied {
		return problem("Для этого периода уже есть скидка. Завершите её или выберите другие даты")
	}
	return err
}
