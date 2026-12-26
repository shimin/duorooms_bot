package main

import (
	"encoding/json"
	"net/http"
	"time"
)

func (a *App) state(w http.ResponseWriter, r *http.Request, u User) {
	localDate := time.Now().In(a.loc)
	today := localDate
	if today.Hour() < 12 {
		today = today.AddDate(0, 0, -1)
	}
	from, to := today.AddDate(0, 0, -6), today
	var e error
	if s := r.URL.Query().Get("from"); s != "" {
		from, e = time.Parse(time.DateOnly, s)
		if e != nil {
			http.Error(w, "date", 400)
			return
		}
	}
	if s := r.URL.Query().Get("to"); s != "" {
		to, e = time.Parse(time.DateOnly, s)
		if e != nil {
			http.Error(w, "date", 400)
			return
		}
	}
	f, t := from.Format(time.DateOnly), to.Format(time.DateOnly)
	if f > t || to.Sub(from) > 366*24*time.Hour {
		http.Error(w, "Максимум 366 дней", 400)
		return
	}
	result := map[string]any{"me": u, "from": f, "to": t, "today": today.Format(time.DateOnly), "zone": a.loc.String(), "staff": u.staff(), "manage": u.manager(), "dj": u.dj(), "notify": a.cfg.Club.Promotions}
	if r.URL.Query().Get("donate") == "1" && a.canDonate(u) {
		result["donation"] = a.donation
	}
	list := func(key, query string, args ...any) {
		if e != nil {
			return
		}
		var data json.RawMessage
		e = a.db.QueryRowContext(r.Context(), "select coalesce(json_agg(x),'[]'::json) from ("+query+") x", args...).Scan(&data)
		result[key] = data
	}
	result["calendarToday"] = localDate.Format(time.DateOnly)
	month := localDate.Format("2006-01")
	if requested := r.URL.Query().Get("month"); requested != "" {
		if _, err := time.Parse("2006-01", requested); err != nil || requested < "0001-01" {
			http.Error(w, "Некорректный месяц", 400)
			return
		}
		month = requested
	}
	result["month"] = month
	list("calendarRange", `select to_char(min(day),'YYYY-MM') as first, to_char(max(day),'YYYY-MM') as last from shifts`)
	// Only the published rota is shared. A guest must never get the internal
	// shift IDs, Telegram IDs, drafts, approval states or exchange requests.
	list("calendar", `select s.day,s.slot,s.starts,s.ends,m.name
        from shifts s left join member m on m.id=s.worker and m.registered is not null
        where s.day>=$1::date and s.day<$1::date+interval '1 month' order by s.day,s.slot`, month+"-01")
	list("announcements", `select day,slot,author,intro,link,'/api/calendar-photo/'||photo_key::text as photo
        from published_posts where day>=$1::date and day<$1::date+interval '1 month' order by day,slot`, month+"-01")
	list("preferences", "select announcements from member where id=$1", u.ID)
	list("desks", "select * from desks where active order by id")
	list("availability", "select desk,starts,ends,case when uid=$1 then id end as mine from bookings where ends>now() and status in ('booked','seated')", u.ID)
	list("hours", "select day,min(starts) as starts,max(ends) as ends from shifts where ends>now() and closed is null group by day order by day")
	list("seating", `select r.id,r.desk,r.shared,r.expires,r.uid,m.name from seating r join member m on m.id=r.uid where r.expires>now() and (r.uid=$1 or $2) order by r.id`, u.ID, u.staff())
	list("tables", `select distinct desk from visits where ended is null`)
	list("bookings", `select b.*,m.name,case when b.confirmed is null and ($3 or exists(select from shifts where worker=$1 and starts<=now() and ends>now() and closed is null)) then m.phone end phone from bookings b join member m on m.id=uid where (uid=$1 or $2) and ends>now()-interval '6 hours' and status='booked' order by starts`, u.ID, u.staff(), u.manager())
	list("visits", `select v.*,m.name,
 (select count(*) from instalments i where i.bill=coalesce(v.party,v.id)) as received,
 (select coalesce(sum(amount),0) from instalments i where i.bill=coalesce(v.party,v.id)) as collected,
 (select max(parts) from instalments i where i.bill=coalesce(v.party,v.id)) as shares,
 (select sum(p.total) from priced p join visits g on p.visit=g.id where g.party=v.party and g.ended is null) as shared_due,coalesce((select sum(total) from priced where visit=v.id),0) as due from visits v join member m on m.id=uid where (uid=$1 or $2) and ended is null order by desk`, u.ID, u.staff())
	list("orders", `select p.*,b.batch,v.desk,v.uid,m.name from priced p left join order_batch b on b.line=p.id join visits v on v.id=p.visit join member m on m.id=v.uid where (v.uid=$1 or $2) and ended is null order by p.id`, u.ID, u.staff())
	list("history", `select v.id,desk,started,ended,paid,(select count(*) from orders where visit=v.id and state='served') as items from visits v where uid=$1 and ended is not null order by started desc limit 100`, u.ID)
	list("stats", `select count(*) as visits,coalesce(sum(paid),0) as spent,coalesce(sum(extract(epoch from coalesce(ended,now())-started)),0)::bigint as seconds,
 (select count(*) from orders o join visits v on v.id=o.visit where v.uid=$1 and o.state='served') as orders,
 (select count(*) from tracks where uid=$1) as music,(select count(*) from tracks where uid=$1 and started is not null) as played from visits where uid=$1`, u.ID)
	list("songs", "select title,created,state from tracks where uid=$1 order by id desc limit 100", u.ID)
	list("queue", `with queue as (
 select t.*,row_number() over(partition by coalesce(t.file,'request:'||t.id) order by
 (state='playing') desc,(state='queued') desc,t.started desc,t.id desc) as n
 from tracks t where state in ('queued','playing') or (state='played' and file is not null))
 select t.id,t.title,t.state,t.file is not null as playable,t.started,t.uid=$1 as mine,
 case when $2 then t.source end as source,case when $2 then m.name end as author,
 case when $2 then t.position_ms end as position_ms,coalesce(r.votes,0) as votes,
 exists(select from likes l join tracks v on v.id=l.track where v.file=t.file and l.uid=$1) as liked
 from queue t join member m on m.id=t.uid left join music_rating r on r.file=t.file where n=1
 order by (state='playing') desc,(state='queued') desc,case when state='queued' then rank end desc,
 case when state='queued' then coalesce(r.votes,0) end desc,t.started desc,t.id`, u.ID, u.dj())
	list("mode", "select coalesce((select val from settings where key='mode'),'mixed') as mode, coalesce((select val from settings where key='background'),'music') as background")
	if u.dj() {
		result["yandex"] = a.yandexAvailable()
		if c, err := r.Cookie(a.cookie()); err == nil {
			list("connected", "select login from yandex_login where session=$1", digest(c.Value))
		}
	}
	if u.staff() {
		list("people", `select id,name,role,paused,case when $1 then tier end tier,case when $1 then hookah end hookah,case when $1 then tea end tea from member where registered is not null and ($1 or role in ('owner','admin','staff') or id in(select uid from visits where ended is null)) order by name`, u.manager())
		list("handover", `select h.id,h.shift_id,h.incoming,m.name from handovers h join shifts s on s.id=h.shift_id
  join member m on m.id=h.incoming where s.starts<=now() and s.ends>now() and s.closed is null
  and h.accepted is null and h.cancelled is null and (h.incoming=$1 or h.outgoing=$1 or $2)`, u.ID, u.manager())
		list("shifts", `select s.id,s.day,s.slot,s.starts,s.ends,s.worker,m.name,s.revision,s.confirmed_at,
 case when $2 or $1 in(s.worker,s.swap_to) then s.swap_to end as swap_to,
 case when $2 or $1 in(s.worker,s.swap_to) then s.swap_shift end as swap_shift,
 p.link,p.intro,p.approved,p.photo<>'' as photo,p.photo like 'local:%' as preview,p.inherited,s.closed
 from shifts s left join shift_posts p on p.id=s.id and (s.worker=$1 or $2)
 left join member m on s.worker=m.id and m.registered is not null where ends>now()-interval '8 days' order by s.starts`, u.ID, u.manager())
	} else if u.Role == "staff" {
		list("shifts", `select id,day,slot,starts,ends,worker,closed from shifts where worker=$1 and starts<=now() and ends>now()-interval '24 hours' and closed is null order by starts`, u.ID)
	}
	if u.staff() || u.Role == "staff" {
		list("payroll", `select p.*,m.name from payroll p join member m on m.id=p.worker
  where day between $1 and $2 and starts<=now() and (p.worker=$3 or $4) order by starts desc`, f, t, u.ID, u.manager())
		list("reports", `select sr.*,m.name,
  coalesce(pay.earned,0) as earned from shift_report sr left join member m on sr.worker=m.id
  left join (select id,sum(earned) as earned from payroll where (worker=$3 or $4) and day between $1 and $2 group by id) pay on pay.id=sr.id where day between $1 and $2 and starts<=now() and (sr.worker=$3 or $4) order by starts desc`, f, t, u.ID, u.manager())
		list("payments", `select l.*,m.name,l.created+interval '10 minutes'>clock_timestamp() as editable from ledger l join member m on m.id=employee where (employee=$1 or $2) and (created at time zone $3)::date between $4 and $5 order by l.id desc`, u.ID, u.manager(), a.loc.String(), f, t)
		list("supplies", `select s.*,m.name from supplies s join member m on m.id=employee where (employee=$1 or $2) and (created at time zone $3)::date between $4 and $5 order by s.id desc`, u.ID, u.manager(), a.loc.String(), f, t)
		if u.manager() {
			list("offers", `select o.id,o.first_day,o.last_day,o.hookah,o.tea,m.name from offers o
  left join member m on m.id=o.vip where o.cancelled is null and o.last_day>=$1 order by o.first_day`, today.Format(time.DateOnly))
			list("collections", `select i.bill,i.seq,i.parts,i.amount,i.method,i.paid_at,m.name,s.slot
 from instalments i join shifts s on s.id=i.shift_id join member m on m.id=i.cashier
 where s.day between $1 and $2 order by i.paid_at desc`, f, t)
			list("channel", "select exists(select from settings where key='channel' and val='true') as enabled")
			list("rates", "select id,name,fixed,per_item,per_tea from member where role in ('owner','admin','staff')")
			list("automatic", "select * from reports order by last_day desc limit 24")
		}
	}
	if e != nil {
		http.Error(w, "Данные недоступны", 500)
		return
	}
	reply(w, result)
}
