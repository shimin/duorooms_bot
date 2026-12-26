package main

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/shimin/tbot"
	"github.com/skip2/go-qrcode"
	"gopkg.in/yaml.v3"
)

//go:embed schema.sql web/* dj/* menus/*.jpg
var files embed.FS
var GitHash, BuildDate string

type Config struct {
	Yandex struct {
		ClientID string `yaml:"client_id"`
		Secret   string
	}
	Postgres struct{ Database, Username, Password, Address string }
	Bot      struct {
		Token string `yaml:"access_token"`
	}
	Club struct {
		Zone, URL, Username, Consent, Policy string
		MaxUsername                          string `yaml:"max_username"`
		Owners                               []int64
		Closing                              []string // Monday through Sunday
		Promotions                           bool
		PhoneRegistration                    bool `yaml:"phone_registration"`
		MediaMB                              int  `yaml:"media_mb"`
	}
}
type App struct {
	publicUntil atomic.Int64
	pollUntil   atomic.Int64
	demo        bool
	donation    *donation
	cfg         Config
	loc         *time.Location
	db          *sql.DB
	tg          *tbot.Client
	media       string
}

func openDB(dsn string) (*sql.DB, error) {
	c, e := pgx.ParseConfig(dsn)
	if e != nil {
		return nil, e
	}
	c.RuntimeParams["search_path"] = "club2,public"
	db := stdlib.OpenDB(*c)
	db.SetMaxOpenConns(10)
	return db, nil
}
func (a *App) init() error {
	tx, e := a.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("CREATE SCHEMA IF NOT EXISTS club2"); e != nil {
		return e
	}
	ddl, _ := files.ReadFile("schema.sql")
	if _, e = tx.Exec(string(ddl)); e != nil {
		return e
	}
	// Bootstrap once. Removing an owner in the UI must survive restart.
	if len(a.cfg.Club.Owners) > 0 {
		r, e := tx.Exec("insert into settings values('bootstrapped','yes') on conflict do nothing")
		if e != nil {
			return e
		}
		if n, _ := r.RowsAffected(); n == 1 {
			for _, id := range a.cfg.Club.Owners {
				if _, e = tx.Exec("insert into member(id,name,role,registered) values($1,'Хозяин','owner',now()) on conflict(id) do update set role='owner',registered=coalesce(member.registered,now())", id); e != nil {
					return e
				}
			}
		}
	}
	return tx.Commit()
}
func main() {
	var c Config
	raw, e := os.ReadFile(os.Getenv("BOT_CONFIG"))
	if e != nil || yaml.Unmarshal(raw, &c) != nil || c.Bot.Token == "" || c.Club.Zone == "" || len(c.Club.Closing) != 7 || !strings.HasPrefix(c.Club.URL, "https://") || c.Club.Username == "" {
		log.Fatal("Configure BOT_CONFIG and club settings first")
	}
	a := &App{cfg: c, media: "media", donation: loadDonation(".env")}
	a.loc, e = time.LoadLocation(c.Club.Zone)
	if e != nil {
		log.Fatal("invalid timezone")
	}
	for _, s := range c.Club.Closing {
		if _, e := closeTime(time.Now(), s); e != nil {
			log.Fatal(e)
		}
	}
	p := c.Postgres
	u := postgresURL(p.Username, p.Password, p.Address, p.Database)
	a.db, e = openDB(u)
	if e != nil {
		log.Fatal("database configuration")
	}
	defer a.db.Close()
	if e = a.init(); e != nil {
		log.Fatal("database setup failed")
	}
	if e = os.MkdirAll(a.media, 0700); e != nil {
		log.Fatal(e)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()
	a.tg, e = tbot.NewClient().WithAccessToken(c.Bot.Token).WithHTTPClient(&http.Client{Timeout: 45 * time.Second, Transport: pollTransport{a}}).Build()
	if e != nil {
		log.Fatal("Telegram config")
	}
	me, e := a.tg.GetMe()
	if e != nil || !strings.EqualFold(me.Username, c.Club.Username) {
		log.Fatal("check bot identity")
	}
	if e = a.calendar(time.Now()); e != nil {
		log.Fatal("schedule unavailable")
	}
	poll, e := tbot.NewPoller().WithHandler(a).WithClient(a.tg).WithStorage(a).Start()
	if e != nil {
		log.Fatal("poller unavailable")
	}
	defer a.tg.Stop()
	defer poll.Stop()
	go a.background(ctx)
	go a.checkPublicSite(ctx)
	srv := &http.Server{Addr: "127.0.0.1:12050", Handler: a.router(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 3 * time.Minute, IdleTimeout: 60 * time.Second}
	go func() {
		<-ctx.Done()
		stop, f := context.WithTimeout(context.Background(), 10*time.Second)
		defer f()
		srv.Shutdown(stop)
	}()
	log.Printf("DuoRooms %s @%s", GitHash, me.Username)
	if e = srv.ListenAndServe(); !errors.Is(e, http.ErrServerClosed) {
		log.Fatal(e)
	}
}
func reply(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}
func (a *App) router() http.Handler {
	m := http.NewServeMux()
	target := "https://t.me/" + a.cfg.Club.Username + "?start=home"
	m.HandleFunc("GET /qr.png", func(w http.ResponseWriter, r *http.Request) {
		img, e := qrcode.Encode(target, qrcode.Medium, 440)
		if e != nil {
			http.Error(w, "QR", 500)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(img)
	})
	m.HandleFunc("GET /readyz", a.readiness)
	m.HandleFunc("GET /t/{code}", a.tableLanding)
	for name, contentType := range map[string]string{
		"lounge.webp":          "image/webp",
		"favicon.svg":          "image/svg+xml",
		"favicon.ico":          "image/x-icon",
		"apple-touch-icon.png": "image/png",
	} {
		m.HandleFunc("GET /"+name, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", contentType)
			w.Header().Set("Cache-Control", "public, max-age=3600")
			http.ServeFileFS(w, r, files, "web/"+name)
		})
	}
	m.HandleFunc("GET /2k-dj.zip", djExtension)
	m.HandleFunc("GET /build-info", func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]string{"git_hash": GitHash, "build_date": BuildDate})
	})
	m.HandleFunc("GET /policy", a.document("Политика обработки персональных данных", a.cfg.Club.Policy))
	m.HandleFunc("GET /consent", a.document("Согласие на обработку персональных данных", a.cfg.Club.Consent))
	for _, path := range []string{"", "app", "staff", "music", "club.css", "club.js", "deck.js"} {
		route := path
		if route == "" {
			route = "{$}"
		}
		m.HandleFunc("GET /"+route, func(w http.ResponseWriter, r *http.Request) {
			name := path
			switch path {
			case "":
				name = "index.html"
			case "app", "staff", "music":
				name = "panel.html"
			}
			data, _ := files.ReadFile("web/" + name)
			if name == "club.js" {
				data = []byte(strings.ReplaceAll(string(data), "__BOT__", target))
			}
			if a.tg == nil && name == "panel.html" {
				data = []byte(strings.ReplaceAll(string(data), `<script src="https://telegram.org/js/telegram-web-app.js"></script>`, ""))
			}
			if strings.HasSuffix(name, ".html") {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				page := strings.NewReplacer("__BOT__", target, "__DOCUMENTS__", a.cfg.documentLinks()).Replace(string(data))
				fmt.Fprint(w, page)
				return
			}
			if name == "club.css" {
				w.Header().Set("Content-Type", "text/css")
			} else {
				w.Header().Set("Content-Type", "text/javascript")
			}
			w.Write(data)
		})
	}
	m.HandleFunc("POST /api/yandex", a.auth(a.yandexLogin))
	m.HandleFunc("GET /oauth/yandex", a.auth(a.yandexReturn))
	m.HandleFunc("POST /api/unlink", a.auth(func(w http.ResponseWriter, r *http.Request, u User) {
		c, _ := r.Cookie(a.cookie())
		if _, e := a.db.Exec("delete from yandex_login where session=$1", digest(c.Value)); e != nil {
			http.Error(w, "Ошибка выхода", 500)
			return
		}
		reply(w, true)
	}))
	m.HandleFunc("POST /api/login", a.login)
	m.HandleFunc("GET /api/state", a.auth(a.state))
	m.HandleFunc("GET /api/session", a.auth(func(w http.ResponseWriter, r *http.Request, u User) { reply(w, u.ID) }))
	m.HandleFunc("GET /api/order-qr/{id}", a.auth(a.orderQR))
	m.HandleFunc("GET /api/client-report", a.auth(a.clientReport))
	m.HandleFunc("POST /api/action", a.auth(a.action))
	m.HandleFunc("POST /api/lease", a.auth(a.lease))
	m.HandleFunc("GET /api/calendar-photo/{key}", a.auth(a.calendarPhoto))
	m.HandleFunc("GET /api/shift-photo/{id}", a.auth(a.postPhoto))
	m.HandleFunc("POST /api/upload", a.auth(a.upload))
	m.HandleFunc("GET /api/audio/{id}", a.auth(a.audio))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.Method == "POST" && (r.Header.Get("X-Club") != "1" || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != a.cfg.Club.URL) {
			http.Error(w, "origin", 403)
			return
		}
		m.ServeHTTP(w, r)
	})
}
func closeTime(day time.Time, s string) (time.Time, error) {
	h, m, ok := strings.Cut(s, ":")
	hh, e := strconv.Atoi(h)
	mm, e2 := strconv.Atoi(m)
	if !ok || e != nil || e2 != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 || (hh >= 12 && hh <= 18) {
		return time.Time{}, errors.New("closing time outside evening shift")
	}
	if hh < 12 {
		day = day.AddDate(0, 0, 1)
	}
	return time.Date(day.Year(), day.Month(), day.Day(), hh, mm, 0, 0, day.Location()), nil
}
func (a *App) calendar(now time.Time) error {
	now = now.In(a.loc)
	tx, e := a.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	// Finish the last month of the planning window, even across New Year.
	horizon := now.AddDate(0, 0, 35)
	last := time.Date(horizon.Year(), horizon.Month()+1, 0, 0, 0, 0, 0, a.loc)
	for i := -1; i <= 35+last.Day()-horizon.Day(); i++ {
		d := time.Date(now.Year(), now.Month(), now.Day()+i, 12, 0, 0, 0, a.loc)
		end, e := closeTime(d, a.cfg.Club.Closing[(int(d.Weekday())+6)%7])
		if e != nil {
			return e
		}
		_, e = tx.Exec("insert into shifts(day,slot,starts,ends) values($1,1,$2,$3),($1,2,$3,$4) on conflict(day,slot) do nothing", d.Format(time.DateOnly), d, d.Add(6*time.Hour), end)
		if e != nil {
			return e
		}
	}
	return tx.Commit()
}
