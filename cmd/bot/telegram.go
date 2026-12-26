package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/shimin/tbot"
)

func (a *App) GetLastUpdate() (int64, error) {
	var offset int64
	e := a.db.QueryRow("select coalesce((select val::bigint from settings where key='offset'),0)").Scan(&offset)
	return offset, e
}
func (a *App) PutLastUpdate(n int64) error {
	_, e := a.db.Exec("insert into settings values('offset',$1) on conflict(key) do update set val=excluded.val", strconv.FormatInt(n, 10))
	return e
}
func (a *App) OnTBotError(e error) {
	var api *tbot.ErrClient
	if errors.As(e, &api) {
		log.Printf("Telegram %s status %d", api.Method, api.Code)
	} else {
		log.Print("Telegram update failed")
	}
}

type object = map[string]any

func keyboard(rows ...[]object) object { return object{"keyboard": rows, "resize_keyboard": true} }
func appButton(s, url string) object   { return object{"text": s, "web_app": object{"url": url}} }

var phoneFormat = regexp.MustCompile(`^\+?[0-9]{7,15}$`)

func (a *App) ServeUpdate(up *tbot.Update) error {
	if q := up.CallbackQuery; q != nil {
		if q.From == nil || q.Message == nil || q.Message.Chat == nil || q.Message.Chat.Type != tbot.ChatTypePrivate || q.Message.Chat.ID != q.From.ID {
			return nil
		}
		if strings.HasPrefix(q.Data, "menu:") || strings.HasPrefix(q.Data, "signup:") {
			return a.menuCallback(up.ID, q)
		}
		if op, raw, ok := strings.Cut(q.Data, ":"); ok && (op == "seatOK" || op == "seatNo" || op == "acceptBatch") {
			id, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || id <= 0 {
				return nil
			}
			msg := map[string]string{"seatOK": "Посадка подтверждена", "seatNo": "Заявка отклонена", "acceptBatch": "Заказ принят"}[op]
			if e := a.perform(q.From.ID, Action{Op: op, ID: id, Key: fmt.Sprintf("tg-service-%d", up.ID)}); e != nil {
				msg = "Заявка уже обработана или недоступна. Проверьте зал."
			}
			if a.tg != nil {
				if err := a.tg.Do("answerCallbackQuery", object{"callback_query_id": q.ID, "text": msg}, nil); err != nil {
					a.OnTBotError(err)
				}
			}
			return nil
		}
		var id, rev int64
		if n, e := fmt.Sscanf(q.Data, "assignment:%d:%d", &id, &rev); e != nil || n != 2 || q.Data != fmt.Sprintf("assignment:%d:%d", id, rev) {
			return nil
		}
		message := "Смена подтверждена"
		err := a.perform(q.From.ID, Action{Op: "confirmShift", ID: id, Revision: rev, Key: fmt.Sprintf("tg-assignment-%d", up.ID)})
		if err != nil {
			message = "Это назначение уже недоступно. Проверьте график."
		}
		if a.tg != nil {
			if err := a.tg.Do("answerCallbackQuery", object{"callback_query_id": q.ID, "text": message}, nil); err != nil {
				a.OnTBotError(err)
			}
		}
		return nil
	}
	return a.telegramMessage(up.ID, up.Message, 0, 0)
}

func (a *App) telegramMessage(updateID int64, m *tbot.Message, editID int64, desk int) error {
	if m == nil || m.From == nil || m.Chat == nil || m.Chat.Type != tbot.ChatTypePrivate || m.Chat.ID != m.From.ID {
		return nil
	}
	id := m.From.ID
	key := fmt.Sprintf("reply:%d", updateID)
	tx, e := a.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var seen bool
	if e = tx.QueryRow("select exists(select from jobs where key=$1)", key).Scan(&seen); e != nil || seen {
		return e
	}
	queue := func(body object) error {
		if editID > 0 && body["photo"] != nil {
			body["message_id"] = editID
		}
		if e := job(tx, key, id, body, time.Now()); e != nil {
			return e
		}
		return tx.Commit()
	}
	send := func(text string, markup object) error {
		body := object{"text": text}
		if markup != nil {
			body["reply_markup"] = markup
		}
		return queue(body)
	}
	c := a.cfg.Club
	if m.Text == "/id" {
		number := strconv.FormatInt(id, 10)
		return queue(copyMenu("number", "Ваш номер гостя\n<code>"+number+"</code>", number, desk))
	}
	// Do not hold the venue lock while downloading Telegram audio. Its
	// eventual insertion goes through perform(), which rechecks membership.
	if m.Audio == nil && m.Document == nil {
		if _, e = tx.Exec("select pg_advisory_xact_lock(206212)"); e != nil {
			return e
		}
	}
	var role, tier, consent string
	var registered bool
	e = tx.QueryRow("select role,tier,coalesce(consent,''),registered is not null from member where id=$1", id).Scan(&role, &tier, &consent, &registered)
	if e != nil && e != sql.ErrNoRows {
		return e
	}
	if a.tg != nil && !a.publicReady() && m.Text != "/revoke" && m.Text != "Отозвать согласие" && m.Text != "/stop" {
		return send("2K семья · Чебоксары\n\nПриложение временно недоступно. Загляните чуть позже.\n\n☎️ Бронь по телефону 37-62-18 · 18+", nil)
	}
	if m.Text == "/revoke" || m.Text == "Отозвать согласие" {
		msg, err := withdrawMembership(tx, id)
		if err != nil {
			return err
		}
		return send(msg, object{"remove_keyboard": true})
	}
	if v, ok := strings.CutPrefix(m.Text, "/start table_"); ok && (registered || a.cfg.canRegister()) {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= 11 {
			if _, err = tx.Exec("insert into table_hint values($1,$2,now()+interval '30 minutes') on conflict(uid) do update set desk=$2,expires=excluded.expires", id, n); err != nil {
				return err
			}
		}
	}
	if !registered {
		if m.Text == "/help" {
			return queue(menuBody("help", "Для брони подтвердите возраст и поделитесь своим номером телефона.", inline(
				[]object{menuLink("🪪 Мой номер", "id", desk)},
				[]object{menuLink("⬅️ К регистрации", "home", desk)},
			)))
		}
		if !a.cfg.canRegister() {
			msg := "Две комнаты · Чебоксары\n\nРегистрация пока закрыта.\n\n☎️ Бронь по телефону 37-62-18 · 18+"
			if strings.TrimSpace(c.Policy) != "" {
				msg += "\n<a href=\"" + html.EscapeString(c.URL) + "/policy\">Политика обработки данных</a>"
			}
			if strings.TrimSpace(c.Consent) != "" {
				msg += "\n<a href=\"" + html.EscapeString(c.URL) + "/consent\">Согласие на обработку данных</a>"
			}
			return queue(object{"text": msg, "parse_mode": "HTML", "link_preview_options": object{"is_disabled": true}, "reply_markup": object{"remove_keyboard": true}})
		}
		version := a.cfg.documentVersion()
		if m.Text == "Мне есть 18 лет" {
			if _, e = tx.Exec(`insert into registration_steps values($1,$2,now()+interval '30 minutes')
 on conflict(uid) do update set version=excluded.version,expires=excluded.expires`, id, version); e != nil {
				return e
			}
			return queue(a.consentPrompt(version))
		}
		if m.Text == "Отказаться" || m.Text == "✖️ Отказаться" {
			if _, e = tx.Exec("delete from registration_steps where uid=$1", id); e != nil {
				return e
			}
			if _, e = tx.Exec("update member set consent=null,agreed=null where id=$1 and registered is null", id); e != nil {
				return e
			}
			return send("Регистрация отменена.\n\n☎️ Бронь по телефону 37-62-18", object{"remove_keyboard": true})
		}
		if m.Text == "Согласен · "+version[:12] {
			step, err := tx.Exec("delete from registration_steps where uid=$1 and version=$2 and expires>now()", id, version)
			if err != nil {
				return err
			}
			if n, _ := step.RowsAffected(); n == 0 {
				return queue(agePrompt())
			}
			if _, e = tx.Exec(`insert into member(id,name,consent,agreed) values($1,$2,$3,now()) on conflict(id) do update set name=$2,consent=$3,agreed=now()`, id, m.From.FirstName, version); e != nil {
				return e
			}
			if _, e = tx.Exec("insert into consent_log values($1,'age18-consent',$2,now())", id, version); e != nil {
				return e
			}
			// Telegram only allows a contact request on a reply keyboard.
			return queue(menuBody("phone", "Остался один шаг. Поделитесь своим номером телефона кнопкой ниже.",
				keyboard([]object{primary(object{"text": "📱 Поделиться номером", "request_contact": true})},
					[]object{{"text": "✖️ Отказаться"}})))
		}
		if m.Contact == nil || consent != version {
			return queue(agePrompt())
		}
		if m.Contact.UserID != id || !phoneFormat.MatchString(m.Contact.PhoneNumber) {
			return send("Нужен собственный контакт Telegram.", nil)
		}
		phone := "+" + strings.TrimPrefix(m.Contact.PhoneNumber, "+")
		res, e := tx.Exec("update member set phone=$1,registered=now(),tier='base',hookah=null,tea=null where id=$2 and consent=$3 and registered is null and not exists(select from member where phone=$1 and registered is not null)", phone, id, version)
		if e != nil {
			return e
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return send("Номер уже привязан. Обратитесь к администратору.", nil)
		}
	}
	if v, ok := strings.CutPrefix(m.Text, "/start order_"); ok && (role == "staff" || role == "admin" || role == "owner") {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			return queue(menuBody("order", fmt.Sprintf("Заказ №%d\nПроверьте позиции и номер стола.", n), inline(
				[]object{primary(appButton("🧾 Проверить заказ", fmt.Sprintf("%s/staff?order=%d", c.URL, n)))},
				[]object{menuLink("🏠 Главное меню", "home", 0)},
			)))
		}
	}
	if m.Text == "/login" || m.Text == "Вход на компьютере" {
		code := secret()[:16]
		if _, e = tx.Exec("delete from sessions where uid=$1 and purpose='code'", id); e != nil {
			return e
		}
		if _, e = tx.Exec("insert into sessions values($1,$2,'code',now()+interval '3 minutes')", digest(code), id); e != nil {
			return e
		}
		return queue(copyMenu("login", "<code>"+code+"</code> · 3 минуты\nВведите код в открытой вкладке на ПК. Никому его не сообщайте.", code, desk))
	}
	if m.Text == "/stop" {
		if _, e = tx.Exec("update member set marketing=false,announcements=false where id=$1", id); e != nil {
			return e
		}
		return queue(menuBody("profile", "Анонсы смен и уведомления об акциях отключены.", inline(
			[]object{appButton("⚙️ Настроить подписки", c.URL+"/app?view=profile")},
			[]object{menuLink("🏠 Главное меню", "home", 0)},
		)))
	}
	if len(m.Photo) > 0 && (role == "staff" || role == "admin" || role == "owner") {
		shiftID, _ := strconv.ParseInt(strings.TrimSpace(m.Caption), 10, 64)
		res, e := tx.Exec("update shifts set photo=$1,custom_post=true,approved=false where id=$2 and worker=$3 and starts>now()", m.Photo[len(m.Photo)-1].FileID, shiftID, id)
		if e != nil {
			return e
		}
		text := "Добавьте фото к своей смене в графике."
		if n, _ := res.RowsAffected(); n > 0 {
			text = "Фото сохранено. Проверьте и подтвердите анонс в графике."
		}
		return queue(menuBody("shift", text, inline(
			[]object{primary(appButton("📅 График смен", c.URL+"/staff?view=shifts"))},
			[]object{menuLink("🏠 Главное меню", "home", 0)},
		)))
	}
	if m.Audio != nil || m.Document != nil {
		music := func(text string) error {
			return queue(menuBody("music", text, inline(
				[]object{primary(appButton("🎵 Открыть очередь", c.URL+"/app?view=songs"))},
				[]object{menuLink("🏠 Главное меню", "home", 0)},
			)))
		}
		file, title := "", ""
		if m.Audio != nil {
			file, title = m.Audio.FileID, m.Audio.Title
		} else {
			file, title = m.Document.FileID, m.Document.FileName
		}
		if m.Caption != "Разрешаю воспроизведение" {
			return music("Добавьте подпись «Разрешаю воспроизведение» или загрузите свой MP3 до 50 МБ через приложение.")
		}
		if !a.canUpload(id) {
			return music("Добавлять треки можно во время визита.")
		}
		link, err := a.tg.GetFileLink(&tbot.RequestGetFile{FileID: file})
		if err != nil {
			return music("Файл недоступен. Загрузите MP3 через приложение.")
		}
		resp, err := (&http.Client{Timeout: 30 * time.Second}).Get(link)
		if err != nil {
			return music("Попробуйте загрузить MP3 через приложение.")
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 || a.storeMP3(id, title, key, resp.Body) != nil {
			return music("Не удалось добавить MP3. Проверьте файл и очередь.")
		}
		return music("Трек добавлен в очередь.")
	}
	if editID == 0 && m.Text != "/help" {
		if err := tx.QueryRow("delete from table_hint where uid=$1 and expires>now() returning desk", id).Scan(&desk); err != nil && err != sql.ErrNoRows {
			return err
		}
	}
	// A reply-keyboard Web App has no signed initData. Only contact
	// sharing uses that keyboard. Launch Mini Apps via inline buttons.
	if !registered {
		if e := job(tx, key+":registered", id, object{"text": "Регистрация завершена", "reply_markup": object{"remove_keyboard": true}}, time.Now()); e != nil {
			return e
		}
		tier = "base" // The contact just completed a fresh registration.
	}
	return queue(a.menuPage(User{Role: role, Tier: tier}, desk, m.Text == "/help"))
}

func (a *App) background(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	next := time.Time{}
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if now.After(next) {
				if err := a.schedule(now); err != nil {
					log.Print("schedule failed")
				}
				next = now.Add(30 * time.Second)
			}
			for i := 0; i < 8; i++ {
				if !a.dispatch() {
					break
				}
			}
		}
	}
}
func (a *App) schedule(now time.Time) error {
	if err := a.calendar(now); err != nil {
		return err
	}
	tx, e := a.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("select pg_advisory_xact_lock(206212)"); e != nil {
		return e
	}
	for _, q := range []string{
		"delete from sessions where expires<now()",
		"delete from registration_steps where expires<=now()",
		"delete from seating where expires<=now()",
		"delete from table_hint where expires<=now()",
		`update jobs j set state='cancelled' where state='pending' and key like 'assignment:%' and not exists(
          select from shifts s join member m on m.id=s.worker where s.id=split_part(j.key,':',2)::bigint and s.revision=split_part(j.key,':',3)::bigint
          and s.worker=j.recipient and starts>now() and s.confirmed_at is null and m.registered is not null and not m.paused)`,
		"delete from oauth_requests where expires<now()",
		`update handovers h set cancelled=now() where accepted is null and cancelled is null
    and not exists(select from shifts s join member m on m.id=h.incoming
    where s.id=h.shift_id and s.closed is null and s.ends>now() and not m.paused and m.registered is not null and m.role in ('staff','admin','owner'))`,
		`update jobs j set state='cancelled' where j.state='pending' and j.key like 'handover:%'
    and not exists(select from handovers h where 'handover:'||h.id=j.key and h.cancelled is null and h.accepted is null)`,
		`delete from calendar_posts p where not exists(select from published_posts v where v.photo_key=p.photo_key)
           and not exists(select from jobs j where j.fingerprint=p.fingerprint and j.state in ('sending','pending'))`,
		`delete from shift_photos p where not exists(select from shifts s where s.photo=p.ref)
          and not exists(select from calendar_posts c where c.photo=p.ref)
          and not exists(select from jobs j where j.state in ('sending','pending') and j.body->>'photo'=p.ref)`,
		"update jobs set state='review',body='{}' where state='sending' and claimed<now()-interval '5 minutes'",
		"update bookings set status='missed' where status='booked' and ends<=now()",

		`insert into jobs(key,recipient,body) select 'remind:'||b.id,uid,jsonb_build_object('text','Ждём вас в «Двух комнатах» в '||to_char(starts at time zone 'Europe/Moscow','HH24:MI')||'. Стол №'||desk) from bookings b where status='booked' and confirmed is not null and starts between now() and now()+interval '1 hour' and exists(select from member where id=b.uid and registered is not null) on conflict do nothing`,
		`update jobs set state='cancelled' where state='pending' and key like 'promo:%' and not exists(select from member where id=recipient and marketing)`,
	} {
		if _, e = tx.Exec(q); e != nil {
			return e
		}
	}
	hall, _ := json.Marshal(notificationButtons(appButton("🛎️ Открыть зал", a.cfg.Club.URL+"/staff")))
	if _, e = tx.Exec(`with due as (
    update bookings set retry_at=null where status='booked' and confirmed is null and retry_at<=now()
    returning id,desk,attempts
   ), duty as (
    select worker from shifts where starts<=now() and ends>now() and closed is null
   )
   insert into jobs(key,recipient,body)
   select 'booking:'||b.id||':retry:'||b.attempts||':'||m.id,m.id,
   jsonb_build_object('text','☎️ Повторный звонок'||chr(10)||chr(10)||'Стол №'||b.desk||' · свяжитесь с гостем.',
   'reply_markup',$1::jsonb)
   from due b cross join member m where m.registered is not null and (m.id in (select worker from duty)
   or (m.role in ('owner','admin') and not exists(select from duty d join member w on w.id=d.worker where w.registered is not null))) on conflict do nothing`, hall); e != nil {
		return e
	}
	if e = a.posts(tx); e != nil {
		return e
	}
	if e = a.rollups(tx, now); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	return a.cleanup()
}
func (a *App) rollups(tx *sql.Tx, now time.Time) error {
	d := now.In(a.loc).Add(-12 * time.Hour)
	links, _ := json.Marshal(notificationButtons(appButton("📊 Открыть отчёты", a.cfg.Club.URL+"/staff?view=reports")))
	for _, kind := range []string{"week", "month"} {
		end := d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
		start := end.AddDate(0, 0, -7)
		if kind == "month" {
			end = time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, a.loc)
			start = end.AddDate(0, -1, 0)
		}
		f, t := start.Format(time.DateOnly), end.Format(time.DateOnly)
		_, e := tx.Exec(`insert into reports(kind,first_day,last_day,data)
 select $1,$2::date,$3::date-1,jsonb_build_object('paid',sum((totals->>'paid')::bigint),'hookahs',sum((totals->>'hookahs')::int),'teas',sum((totals->>'teas')::int),'open',count(*) filter(where closed is null))
 from shift_report where day>=$2::date and day<$3::date having count(*)>0
 on conflict(kind,first_day) do update set data=excluded.data where reports.data<>excluded.data`, kind, f, t)
		if e != nil {
			return e
		}
		_, e = tx.Exec(`insert into jobs(key,recipient,body)
 select 'report:'||r.kind||r.first_day||':'||m.id,m.id,
 jsonb_build_object('text','📊 Готов отчёт за '||to_char(r.first_day,'DD.MM.YYYY')||' — '||to_char(r.last_day,'DD.MM.YYYY'),'reply_markup',$3::jsonb)
 from reports r,member m where m.registered is not null and role in ('admin','owner') and r.kind=$1 and r.first_day=$2 on conflict do nothing`, kind, f, links)
		if e != nil {
			return e
		}
	}
	return nil
}
func (a *App) dispatch() bool {
	var key string
	var uid int64
	var raw []byte
	e := a.db.QueryRow(`update jobs set state='sending',claimed=now() where key=(select key from jobs where state='pending' and due<=now() order by due limit 1 for update skip locked) returning key,recipient,body`).Scan(&key, &uid, &raw)
	if e != nil {
		return false
	}
	var msg object
	if json.Unmarshal(raw, &msg) != nil {
		return false
	}
	method := "sendMessage"
	if uid != 0 {
		msg["chat_id"] = uid
	}
	if msg["message_id"] != nil && msg["photo"] == nil {
		method = "editMessageText"
	} else if msg["message_id"] != nil {
		method = "editMessageMedia"
	} else if msg["photo"] != nil {
		method = "sendPhoto"
	}
	var res struct {
		ID int64 `json:"message_id"`
	}
	if e = a.sendTelegram(method, msg, &res); e != nil {
		var api *tbot.ErrClient
		if errors.As(e, &api) && api.Code == 429 {
			a.db.Exec("update jobs set state='pending',due=now()+make_interval(secs=>$2) where key=$1 and state='sending'", key, max(1, api.RetryAfter))
		} else {
			a.db.Exec("update jobs set state='review',body='{}' where key=$1 and state='sending'", key)
		}
		return true
	}
	if err := a.completeJob(key, res.ID); err != nil {
		log.Print("cannot record Telegram delivery")
	}
	return true
}

func (a *App) posts(tx *sql.Tx) error {
	_, e := tx.Exec(`update jobs j set state='cancelled' where state='pending' and key like 'post:%' and
 (not exists(select from shift_posts s where s.id=split_part(j.key,':',2)::bigint and s.approved and s.starts>now()) or
 (recipient<>0 and not exists(select from member where id=j.recipient and registered is not null and announcements))
 or (recipient=0 and not exists(select from settings where key='channel' and val='true')))`)
	if e != nil {
		return e
	}
	var post shiftPost
	e = post.scan(tx.QueryRow(approvedPostSQL + " and p.starts<=now()+interval '1 hour'"))
	if e == sql.ErrNoRows {
		return nil
	}
	if e != nil {
		return e
	}
	fingerprint, e := post.prepare(tx, a.demo)
	if e != nil {
		return e
	}
	body, _ := json.Marshal(object{"chat_id": "@komnatyroom", "caption": caption(post.Author, post.Intro, post.Link), "parse_mode": "HTML", "photo": post.Photo})
	_, e = tx.Exec(`insert into jobs(key,recipient,body,fingerprint)
 select 'post:'||$1::text||':'||r.id,r.id,$2::jsonb,$3 from (
 select id from member where announcements and registered is not null
 union all select 0 where exists(select from settings where key='channel' and val='true')) r
 on conflict(key) do update set state='pending',body=excluded.body||jsonb_strip_nulls(jsonb_build_object('message_id',jobs.result)),
 fingerprint=excluded.fingerprint,due=now() where jobs.state not in ('sending','review') and
 (jobs.fingerprint is distinct from excluded.fingerprint or jobs.state='cancelled')`, strconv.FormatInt(post.ID, 10), body, fingerprint)
	return e
}
