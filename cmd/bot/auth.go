package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

func postgresURL(user, pass, addr, name string) string {
	return (&url.URL{Scheme: "postgres", Host: addr, User: url.UserPassword(user, pass), Path: "/" + name}).String()
}

type User struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Role       string `json:"role"`
	Tier       string `json:"tier"`
	Marketing  bool   `json:"marketing"`
	Paused     bool   `json:"paused"`
	OfferUntil string `json:"offerUntil,omitempty"`
	finishing  bool
	Hookah     int `json:"hookah"`
	Tea        int `json:"tea"`
}

func (u User) manager() bool { return u.Role == "owner" || u.Role == "admin" }
func (u User) staff() bool   { return u.manager() || u.Role == "staff" && (!u.Paused || u.finishing) }
func (u User) dj() bool      { return u.Role == "dj" || u.Role == "owner" }
func (u *User) prices() {
	switch u.Tier {
	case "base":
		u.Hookah, u.Tea = 90000, 15000
	case "top":
		u.Hookah, u.Tea = 80000, 10000
	case "vip":
		if u.Hookah < 0 {
			u.Hookah = 70000
		}
		if u.Tea < 0 {
			u.Tea = 0
		}
	}
}
func user(row *sql.Row) (User, error) {
	var u User
	var hookah, tea int
	err := row.Scan(&u.ID, &u.Name, &u.Role, &u.Tier, &u.Marketing, &u.Hookah, &u.Tea, &u.Paused, &u.finishing, &hookah, &tea, &u.OfferUntil)
	u.prices()
	if u.OfferUntil != "" {
		u.Hookah = min(u.Hookah, hookah)
		u.Tea = min(u.Tea, tea)
	}
	return u, err
}

const memberSQL = `select m.id,m.name,m.role,m.tier,m.marketing,coalesce(m.hookah,-1),coalesce(m.tea,-1),m.paused,
 m.paused and exists(select from shifts where worker=m.id and starts<=now() and ends>now() and closed is null),
 coalesce(o.h,0),coalesce(o.t,0),coalesce(o.last_day::text,'')
 from member m left join lateral (
 select hookah as h,tea as t,last_day from offers
 where cancelled is null and ((m.tier='top' and vip is null) or (m.tier='vip' and vip=m.id))
 and ((now() at time zone 'Europe/Moscow')-interval '12 hours')::date between first_day and last_day
 limit 1) o on true `

func digest(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func mac(key []byte, s string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(s))
	return h.Sum(nil)
}
func telegramID(raw, token string, now time.Time) int64 {
	v, e := url.ParseQuery(raw)
	if e != nil || token == "" {
		return 0
	}
	got, e := hex.DecodeString(v.Get("hash"))
	if e != nil || len(v["hash"]) != 1 {
		return 0
	}
	v.Del("hash")
	var keys []string
	for k, vals := range v {
		if len(vals) != 1 {
			return 0
		}
		keys = append(keys, k+"="+vals[0])
	}
	sort.Strings(keys)
	if !hmac.Equal(got, mac(mac([]byte("WebAppData"), token), strings.Join(keys, "\n"))) {
		return 0
	}
	ts, e := strconv.ParseInt(v.Get("auth_date"), 10, 64)
	if e != nil || ts < now.Unix()-300 || ts > now.Unix()+30 {
		return 0
	}
	var u struct{ ID int64 }
	if json.Unmarshal([]byte(v.Get("user")), &u) != nil {
		return 0
	}
	return u.ID
}
func secret() string { var b [24]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func (a *App) login(w http.ResponseWriter, r *http.Request) {
	var req struct{ InitData, Code string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req) != nil {
		http.Error(w, "Запрос отклонён", 400)
		return
	}
	uid := telegramID(req.InitData, a.cfg.Bot.Token, time.Now())
	if req.Code != "" {
		uid = 0
		if a.db.QueryRow("delete from sessions where purpose='code' and digest=$1 and expires>now() returning uid", digest(req.Code)).Scan(&uid) != nil {
			uid = 0
		}
	}
	tok := secret()
	var n int
	if uid <= 0 || a.db.QueryRow("insert into sessions select $1,id,'web',now()+interval '12 hours' from member where id=$2 and registered is not null for share returning 1", digest(tok), uid).Scan(&n) != nil {
		http.Error(w, "Откройте бота и завершите регистрацию или запросите новый код входа", 401)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "__Host-club", Value: tok, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, MaxAge: 43200})
	reply(w, true)
}
func (a *App) auth(h func(http.ResponseWriter, *http.Request, User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(a.cookie())
		if err == nil {
			u, e := user(a.db.QueryRow(memberSQL+"join sessions s on s.uid=m.id where s.digest=$1 and s.purpose='web' and s.expires>now() and m.registered is not null", digest(cookie.Value)))
			if e == nil {
				h(w, r, u)
				return
			}
		}
		http.Error(w, "Войдите через Telegram", 401)
	}
}

func (a *App) cookie() string {
	if a.cfg.Club.URL == "http://127.0.0.1:12550" {
		return "club-demo"
	}
	return "__Host-club"
}
