package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Identity only. No stream access is implied by a successful OAuth login.
func (a *App) yandexAvailable() bool {
	return a.cfg.Yandex.ClientID != "" && a.cfg.Yandex.Secret != "" && a.tg != nil
}
func (a *App) yandexLogin(w http.ResponseWriter, r *http.Request, u User) {
	if !u.dj() || !a.yandexAvailable() {
		http.Error(w, "Яндекс ID не подключён", 403)
		return
	}
	cookie, _ := r.Cookie(a.cookie())
	state, verifier := secret(), secret()
	sum := sha256.Sum256([]byte(verifier))
	_, e := a.db.Exec("insert into oauth_requests values($1,$2,$3,now()+interval '5 minutes')", digest(state), digest(cookie.Value), verifier)
	if e != nil {
		http.Error(w, "Повторите вход", 500)
		return
	}
	params := url.Values{"client_id": {a.cfg.Yandex.ClientID}, "response_type": {"code"}, "state": {state}, "scope": {"login:info"}, "redirect_uri": {a.cfg.Club.URL + "/oauth/yandex"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}}
	reply(w, "https://oauth.yandex.ru/authorize?"+params.Encode())
}
func (a *App) yandexReturn(w http.ResponseWriter, r *http.Request, u User) {
	if !u.dj() || !a.yandexAvailable() {
		http.Error(w, "Нет доступа", 403)
		return
	}
	cookie, _ := r.Cookie(a.cookie())
	var verifier string
	q := r.URL.Query()
	key := digest(cookie.Value)
	if q.Get("code") == "" || a.db.QueryRow("delete from oauth_requests where state=$1 and session=$2 and expires>now() returning verifier", digest(q.Get("state")), key).Scan(&verifier) != nil {
		http.Error(w, "Запрос устарел", 400)
		return
	}
	client := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {q.Get("code")}, "client_id": {a.cfg.Yandex.ClientID}, "client_secret": {a.cfg.Yandex.Secret}, "code_verifier": {verifier}}
	req, _ := http.NewRequestWithContext(r.Context(), "POST", "https://oauth.yandex.ru/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var access struct {
		Token string `json:"access_token"`
	}
	if !readProvider(&client, req, &access) || access.Token == "" {
		http.Error(w, "Яндекс ID не подтвердил вход", 502)
		return
	}
	req, _ = http.NewRequestWithContext(r.Context(), "GET", "https://login.yandex.ru/info?format=json", nil)
	req.Header.Set("Authorization", "OAuth "+access.Token)
	var profile struct{ Login string }
	if !readProvider(&client, req, &profile) || profile.Login == "" {
		http.Error(w, "Профиль недоступен", 502)
		return
	}
	if _, e := a.db.Exec("insert into yandex_login values($1,$2) on conflict(session) do update set login=$2", key, profile.Login); e != nil {
		http.Error(w, "Не удалось войти", 500)
		return
	}
	http.Redirect(w, r, "/music", http.StatusSeeOther)
}
func readProvider(c *http.Client, req *http.Request, out any) bool {
	res, e := c.Do(req)
	if e != nil {
		return false
	}
	defer res.Body.Close()
	return res.StatusCode == 200 && json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(out) == nil
}
