package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"time"
)

// Attribute the payment to its business day, including after-midnight checks.
// Each JSON receipt contains its lines exactly once. Payment totals come from
// the closed checks and never depend on the guest's current tier.
const receiptQuery = `
with checks as (
 select v.id,v.desk,v.started,v.ended,case when v.payment is null and exists(select from instalments i where i.bill=coalesce(v.party,v.id)) then 'mixed' else v.payment end as payment,v.paid,v.party,v.parts,s.slot,
 coalesce(s.day,((v.ended at time zone $2)-interval '12 hours')::date) as day
 from visits v left join shifts s on s.id=v.paid_shift
 where v.uid=$1 and v.ended is not null and v.paid is not null
), filtered as (
 select * from checks where ($3::date is null or day >= $3) and ($4::date is null or day <= $4)
), lines as (
 select p.visit,p.id,p.created,p.item,p.tea,p.tier,p.state,p.total,p.hookah_price,p.tea_price,
 case when state='served' then hookah_price::bigint+tea_price-total else 0 end as promotion,
 case when state='served' then greatest(0,
 (case item when 'tea' then 0 else 90000 end + case item when 'hookah' then 0 else 15000 end)
 -hookah_price::bigint-tea_price) else 0 end as discount
 from priced p join filtered f on f.id=p.visit
), per_visit as (
 select visit,json_agg(l order by l.id) as items,sum(promotion) as promotion,sum(discount) as discount
 from lines l group by visit
), receipts as (
 select f.*,coalesce(p.items,'[]'::json) as items,coalesce(p.promotion,0) as promotion,coalesce(p.discount,0) as discount
 from filtered f left join per_visit p on p.visit=f.id
)
select json_build_object('uid',m.id,'name',m.name,'tier',m.tier,
 'receipts',coalesce(json_agg(r order by r.ended desc,r.id desc) filter(where r.id is not null),'[]'::json),
 'count',count(r.id),'paid',coalesce(sum(r.paid),0),'average',coalesce(round(avg(r.paid)),0),
 'promotion',coalesce(sum(r.promotion),0),'discount',coalesce(sum(r.discount),0))
 from member m left join receipts r on true where m.id=$1 and m.registered is not null group by m.id`

func (a *App) clientReport(w http.ResponseWriter, r *http.Request, u User) {
	q := r.URL.Query()
	uid, err := strconv.ParseInt(q.Get("uid"), 10, 64)
	if err != nil || uid <= 0 {
		http.Error(w, "Выберите клиента", 400)
		return
	}
	if !u.manager() && uid != u.ID {
		http.Error(w, "Нет доступа", 403)
		return
	}
	from, to := q.Get("from"), q.Get("to")
	for _, v := range []string{from, to} {
		if v != "" {
			if _, err := time.Parse(time.DateOnly, v); err != nil || v < "0001-01-01" {
				http.Error(w, "Проверьте даты", 400)
				return
			}
		}
	}
	if from != "" && to != "" && from > to {
		http.Error(w, "Дата начала позже даты окончания", 400)
		return
	}
	var data json.RawMessage
	var first, last any
	if from != "" {
		first = from
	}
	if to != "" {
		last = to
	}
	err = a.db.QueryRowContext(r.Context(), receiptQuery, uid, a.loc.String(), first, last).Scan(&data)
	if err == sql.ErrNoRows {
		http.Error(w, "Клиент не найден", 404)
		return
	}
	if err != nil {
		http.Error(w, "Отчёт недоступен", 500)
		return
	}
	reply(w, data)
}
