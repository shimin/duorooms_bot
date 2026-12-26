//go:build demo

package main

import (
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"time"
)

// This entry point exists only in a local binary built with -tags demo.
// No Telegram client is created and outbound jobs are never delivered.
func init() {
	dsn := os.Getenv("DEMO_DATABASE_URL")
	u, e := url.Parse(dsn)
	if e != nil || u.Path != "/club_demo" || u.Hostname() != "localhost" || u.Query().Get("host") == "" {
		log.Fatal("use a local club_demo socket")
	}
	db, e := openDB(dsn)
	if e != nil {
		log.Fatal(e)
	}
	loc, e := time.LoadLocation("Europe/Moscow")
	if e != nil {
		log.Fatal(e)
	}
	a := App{demo: true, db: db, loc: loc, media: os.Getenv("DEMO_MEDIA"), donation: loadDonation(".env")}
	if a.media == "" {
		log.Fatal("missing DEMO_MEDIA")
	}
	if e = os.MkdirAll(a.media, 0700); e != nil {
		log.Fatal(e)
	}
	c := &a.cfg.Club
	c.Zone = "Europe/Moscow"
	c.URL = "http://127.0.0.1:12550"
	c.Username = "duorooms_bot"
	c.Closing = []string{"01:00", "01:00", "01:00", "01:00", "03:00", "03:00", "03:00"}
	c.Policy = "Тестовый контур. Только вымышленные данные. Не вводите персональные данные."
	c.Consent = "Демо. Регистрация и отправка сообщений отключены."
	if e = a.init(); e != nil {
		log.Fatal(e)
	}
	if e = a.calendar(time.Now()); e != nil {
		log.Fatal(e)
	}
	_, e = db.Exec(`insert into member(id,name,role,tier,registered) values
 (101,'Аня','guest','base',now()),(102,'Миша','guest','top',now()),(103,'Ева','guest','vip',now()),
 (104,'Лена','staff','base',now()),(105,'Дима','admin','base',now()),(106,'Саша','owner','base',now()),(107,'Алиса','dj','base',now())
 on conflict do nothing;
 with initial_roster as (insert into settings values('demo-roster-v1','1') on conflict do nothing returning key)
 update shifts set worker=104 where worker is null and closed is null and revision=0
 and exists(select from initial_roster) and exists(select from member where id=104 and not paused and role='staff');
 with first_seed as (insert into settings values('demo-trade-v1','1') on conflict do nothing returning key)
 update shifts set worker=105 where exists(select from first_seed) and id in (
 select s.id from shifts s where s.worker=104 and s.starts>now()+interval '12 hours'
 and s.slot=1 and s.photo='' and s.intro='' and not s.approved and not s.custom_post
 and s.swap_to is null and s.closed is null
 and not exists(select from shifts other where other.swap_shift=s.id)
 and not exists(select from audit a where a.action in ('schedule','swap','take','intro') and a.data->>'ID'=s.id::text)
 order by starts limit 3);
 insert into visits(uid,desk) select id,case id when 101 then 1 when 102 then 4 else 11 end from member where id in (101,102,103)
 and not exists(select from visits where uid=member.id);`)
	if e != nil {
		log.Fatal(e)
	}
	// Execute local maintenance, never dispatch Telegram jobs.
	go func() {
		for range time.Tick(time.Minute) {
			if e := a.schedule(time.Now()); e != nil {
				log.Print("demo schedule failed")
			}
		}
	}()
	router := a.router()
	log.Print("Демо · ", c.URL, "/app")
	log.Fatal(http.ListenAndServe("127.0.0.1:12550", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "127.0.0.1:12550" {
			http.Error(w, "local", 403)
			return
		}
		if r.URL.Path == "/demo" {
			if r.Method != "POST" || r.Header.Get("X-Club") != "1" || r.Header.Get("Origin") != c.URL {
				http.Error(w, "disabled", 403)
				return
			}
			tok := secret()
			res, e := db.Exec("insert into sessions select $1,id,'web',now()+interval '8 hours' from member where id=$2 and id between 101 and 107", digest(tok), r.URL.Query().Get("id"))
			if e != nil {
				http.Error(w, "role", 400)
				return
			}
			if n, _ := res.RowsAffected(); n != 1 {
				http.Error(w, "role", 400)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "club-demo", Value: tok, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			fmt.Fprint(w, "true")
			return
		}
		router.ServeHTTP(w, r)
	})))
}
