package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shimin/tbot"
)

func TestAnnouncementLink(t *testing.T) {
	text := caption("M & M <3", "Привет <b>☀️</b>", "https://t.me/person?a=1&b=2")
	if !strings.HasPrefix(text, "Привет &lt;b&gt;☀️&lt;/b&gt;") ||
		!strings.Contains(text, `<a href="https://t.me/person?a=1&amp;b=2">M &amp; M &lt;3</a>`) ||
		strings.Count(text, "https://") != 1 {
		t.Fatal(text)
	}
	if strings.Contains(caption("Ира", "Смена", "https://example.test/"), "href") {
		t.Fatal("invalid link")
	}
}

func TestShiftPhotoAndReuse(t *testing.T) {
	a := testApp(t)
	_, err := a.db.Exec(`update shifts set worker=4 where id in (7,8,9,10);
 update shifts set worker=1 where id=11;
 update member set announcements=true where id=2`)
	check(t, err)
	for _, uid := range []int{1, 2, 4} {
		_, err = a.db.Exec("insert into sessions values($1,$2,'web',now()+interval '1 hour')", digest(fmt.Sprint(uid)), uid)
		check(t, err)
	}
	handler := a.router()
	serve := func(uid int, r *http.Request) *httptest.ResponseRecorder {
		r.Header.Set("X-Club", "1")
		r.Header.Set("Cookie", fmt.Sprintf("__Host-club=%d", uid))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	var img bytes.Buffer
	check(t, png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 20, 20))))
	upload := func(uid int, data []byte, want int) {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		check(t, form.WriteField("action", `{"op":"intro","key":"demo-picture-request","id":7,"text":"Смена ☀️","link":"https://t.me/test","ps":true}`))
		file, err := form.CreateFormFile("picture", "photo.png")
		check(t, err)
		_, err = file.Write(data)
		check(t, err)
		check(t, form.Close())
		req := httptest.NewRequest("POST", "/api/action", &body)
		req.Header.Set("Content-Type", form.FormDataContentType())
		if w := serve(uid, req); w.Code != want {
			t.Fatalf("upload %d: %d %s", uid, w.Code, w.Body.String())
		}
	}
	upload(2, img.Bytes(), 403)
	upload(1, img.Bytes(), 409)
	upload(4, []byte("fake image"), 400)
	if a.perform(4, Action{Op: "intro", ID: 7, PS: true, Text: "no photo", Key: "missing"}) == nil {
		t.Fatal("approved a missing photo")
	}
	upload(4, img.Bytes(), 200)
	check(t, a.perform(1, Action{Op: "schedule", ID: 7, UID: 4, Key: "same"}))
	check(t, a.perform(4, Action{Op: "intro", ID: 9, Text: "draft", Key: "draft"}))
	preview := func(uid, id int) *httptest.ResponseRecorder {
		return serve(uid, httptest.NewRequest("GET", fmt.Sprintf("/api/shift-photo/%d", id), nil))
	}
	if w := preview(4, 8); w.Code != 200 || !bytes.Equal(w.Body.Bytes(), img.Bytes()) || w.Header().Get("Content-Type") != "image/png" {
		t.Fatal("missing preview", w.Code)
	}
	if preview(1, 8).Code != 404 || preview(2, 7).Code != 404 || preview(1, 11).Code != 404 {
		t.Fatal("another user's photo")
	}
	var ok bool
	check(t, a.db.QueryRow(`select bool_and(case when id=9 then not approved and not inherited and intro='draft'
   else approved and inherited and intro='Смена ☀️' and link='https://t.me/test' end)
   from shift_posts where id in (8,9,10)`).Scan(&ok))
	if !ok {
		t.Fatal("an explicit draft must neither auto-post nor replace the last approval")
	}
	_, err = a.db.Exec(`update shifts set starts=now()-interval '6 hours' where id=7;
   update shifts set starts=now()+interval '30 min' where id=8`)
	check(t, err)
	check(t, a.schedule(time.Now()))
	var photo, caption string
	check(t, a.db.QueryRow(`select body->>'photo',body->>'caption' from jobs where key='post:8:2' and state='pending'`).Scan(&photo, &caption))
	if !strings.HasPrefix(photo, "local:4:") || !strings.Contains(caption, "Смена ☀️") || !strings.Contains(caption, `<a href="https://t.me/test">`) {
		t.Fatal("wrong scheduled announcement")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		field := "photo"
		if r.FormValue("chat_id") != "2" {
			t.Error("wrong recipient")
		}
		if r.URL.Path == "/bottest/editMessageMedia" {
			field = "image"
			var media map[string]string
			if json.Unmarshal([]byte(r.FormValue("media")), &media) != nil || media["media"] != "attach://image" || media["caption"] != caption || media["parse_mode"] != "HTML" || r.FormValue("message_id") != "123" {
				t.Error("missing attachment")
			}
		} else if r.URL.Path != "/bottest/sendPhoto" || r.FormValue("caption") != caption || r.FormValue("parse_mode") != "HTML" {
			t.Error("initial post")
		}
		f, _, err := r.FormFile(field)
		if err != nil {
			t.Error(err)
			return
		}
		defer f.Close()
		got, err := io.ReadAll(f)
		if err != nil || !bytes.Equal(got, img.Bytes()) {
			t.Error("photo bytes")
		}
		fmt.Fprint(w, `{"ok":true,"result":{"message_id":123}}`)
	}))
	defer srv.Close()
	a.tg, err = tbot.NewClient().WithEndPoint(srv.URL).WithAccessToken("test").Build()
	check(t, err)
	defer a.tg.Stop()
	check(t, a.sendTelegram("sendPhoto", object{"chat_id": 2, "caption": caption, "parse_mode": "HTML", "photo": photo}, nil))
	check(t, a.sendTelegram("editMessageMedia", object{"chat_id": 2, "caption": caption, "parse_mode": "HTML", "photo": photo, "message_id": 123}, nil))
	check(t, a.perform(1, Action{Op: "schedule", ID: 8, UID: 1, Key: "reassign"}))
	if preview(4, 8).Code != 404 || preview(1, 8).Code != 404 {
		t.Fatal("stale photo after reassignment")
	}
	check(t, a.db.QueryRow("select state='cancelled' from jobs where key='post:8:2'").Scan(&ok))
	if !ok {
		t.Fatal("stale announcement")
	}
}
