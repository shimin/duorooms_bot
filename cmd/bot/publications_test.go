package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shimin/tbot"
)

func TestCalendarPublication(t *testing.T) {
	a := testApp(t)
	var img bytes.Buffer
	check(t, png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 20, 20))))
	_, err := a.db.Exec("insert into shift_photos values('local:4:original',4,$1)", img.Bytes())
	check(t, err)
	_, err = a.db.Exec(`update shifts set worker=4,starts=now()+interval '30 min',intro='Первая ☀️',photo='local:4:original',approved=true,link='https://t.me/test' where id=7;
 update member set announcements=true where id=3`)
	check(t, err)
	_, err = a.db.Exec("insert into sessions values($1,2,'web',now()+interval '1 hour')", digest("client"))
	check(t, err)
	var month string
	check(t, a.db.QueryRow("select to_char(day,'YYYY-MM') from shifts where id=7").Scan(&month))
	handler := a.router()
	get := func(path string, auth bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		if auth {
			r.Header.Set("Cookie", "__Host-club=client")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	published := func(want string) string {
		t.Helper()
		w := get("/api/state?month="+month, true)
		var s struct{ Announcements []map[string]any }
		check(t, json.Unmarshal(w.Body.Bytes(), &s))
		if want == "" {
			if len(s.Announcements) != 0 {
				t.Fatal("unpublished post visible")
			}
			return ""
		}
		if len(s.Announcements) != 1 || s.Announcements[0]["intro"] != want || s.Announcements[0]["author"] != "Staff" || s.Announcements[0]["link"] != "https://t.me/test" {
			t.Fatal("wrong post", s.Announcements)
		}
		for _, secret := range []string{"local:4:original", "private-file", "private draft", "secret-token", "fingerprint", "photo_key"} {
			if strings.Contains(w.Body.String(), secret) {
				t.Fatal("leaked internal fields")
			}
		}
		return s.Announcements[0]["photo"].(string)
	}
	if a.perform(4, Action{Op: "publishDemo", ID: 7, Key: "demo"}) == nil {
		t.Fatal("demo action allowed outside demo")
	}
	check(t, a.schedule(time.Now()))
	published("")
	var oldKey string
	check(t, a.db.QueryRow("select photo_key::text from calendar_posts where shift_id=7").Scan(&oldKey))
	if get("/api/calendar-photo/"+oldKey, true).Code != 404 {
		t.Fatal("pending photo visible")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/botsecret-token/sendPhoto", "/botsecret-token/editMessageMedia":
			fmt.Fprint(w, `{"ok":true,"result":{"message_id":111}}`)
		case "/botsecret-token/getFile":
			fmt.Fprint(w, `{"ok":true,"result":{"file_path":"photo.png"}}`)
		case "/file/botsecret-token/photo.png":
			w.Write(img.Bytes())
		default:
			t.Error("unexpected Telegram request")
		}
	}))
	defer server.Close()
	a.tg, err = tbot.NewClient().WithEndPoint(server.URL).WithAccessToken("secret-token").Build()
	check(t, err)
	defer a.tg.Stop()
	deliver := func() {
		t.Helper()
		_, e := a.db.Exec("update jobs set due=now()+interval '1 day' where key<>'post:7:3'")
		check(t, e)
		if !a.dispatch() {
			t.Fatal("no post to dispatch")
		}
	}
	deliver()
	url := published("Первая ☀️")
	if get(url, false).Code != 401 || !bytes.Equal(get(url, true).Body.Bytes(), img.Bytes()) {
		t.Fatal("published photo access")
	}
	_, err = a.db.Exec("update shifts set approved=false,intro='private draft',photo='private-file' where id=7")
	check(t, err)
	check(t, a.schedule(time.Now()))
	if published("Первая ☀️") != url || get(url, true).Code != 200 {
		t.Fatal("draft replaced published content")
	}
	_, err = a.db.Exec("update shifts set approved=true,intro='Вторая' where id=7")
	check(t, err)
	check(t, a.schedule(time.Now()))
	published("Первая ☀️")
	deliver()
	next := published("Вторая")
	if url == next || get(url, true).Code != 404 || !bytes.Equal(get(next, true).Body.Bytes(), img.Bytes()) {
		t.Fatal("version or Telegram image proxy")
	}
	check(t, a.perform(1, Action{Op: "schedule", ID: 7, UID: 1, Key: "assign"}))
	published("")
	if get(next, true).Code != 404 {
		t.Fatal("previous worker's photo still visible")
	}
}

func TestDemoPublication(t *testing.T) {
	a := testApp(t)
	a.demo = true
	_, err := a.db.Exec("update shifts set worker=4,photo='test',intro='text' where id=7")
	check(t, err)
	cmd := Action{Op: "publishDemo", ID: 7, Key: "preview"}
	if a.perform(4, cmd) == nil {
		t.Fatal("draft published")
	}
	_, err = a.db.Exec("update shifts set approved=true where id=7")
	check(t, err)
	if a.perform(1, cmd) == nil || a.perform(2, cmd) == nil {
		t.Fatal("only the assigned worker can simulate publication")
	}
	check(t, a.perform(4, cmd))
	var ok bool
	check(t, a.db.QueryRow("select exists(select from published_posts where id=7) and not exists(select from jobs where key like 'post:%')").Scan(&ok))
	if !ok {
		t.Fatal("demo preview missing or queued for Telegram")
	}
}
