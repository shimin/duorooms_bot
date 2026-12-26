package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shimin/tbot"
)

func TestMenuRoleGrid(t *testing.T) {
	a := &App{}
	a.cfg.Club.URL = "https://example.test"
	for _, tc := range []struct {
		role      string
		buttons   int
		staff, dj bool
	}{
		{"guest", 6, false, false}, {"staff", 8, true, false}, {"admin", 8, true, false}, {"owner", 8, true, true}, {"dj", 8, false, true},
	} {
		b := a.menuPage(User{Role: tc.role}, 0, false)
		rows := b["reply_markup"].(object)["inline_keyboard"].([][]object)
		if len(rows) != 3 || len(rows[0])+len(rows[1])+len(rows[2]) != tc.buttons || b["photo"] != "menu:home" {
			t.Fatal(tc.role, rows)
		}
		for _, r := range rows {
			if len(r) < 2 || len(r) > 3 {
				t.Fatal(tc.role, r)
			}
			for _, b := range r {
				label := []rune(b["text"].(string))
				if len(label) > 15 || label[0] < 0x2000 {
					t.Fatal("unbalanced label", b)
				}
			}
		}
		raw, _ := json.Marshal(b)
		if strings.Contains(string(raw), "/staff") != tc.staff || strings.Contains(string(raw), "/music") != tc.dj || !strings.Contains(string(raw), "menu:help:0") {
			t.Fatal(tc.role, rows)
		}
	}
	for _, cmd := range []string{"/id", "/login", "/stop", "/revoke", "/start"} {
		if strings.Contains(homeText, cmd) || strings.Contains(helpText, cmd) {
			t.Fatal(cmd)
		}
	}
}

func TestMenuArtwork(t *testing.T) {
	seen := map[string]bool{}
	for _, name := range strings.Fields("home help number login signup consent phone order music shift profile") {
		data, err := files.ReadFile("menus/" + name + ".jpg")
		check(t, err)
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
		check(t, err)
		if cfg.Width != 1200 || cfg.Height != 400 || seen[digest(string(data))] {
			t.Fatal("wrong size or repeated header", name)
		}
		seen[digest(string(data))] = true
	}
	w := httptest.NewRecorder()
	(&App{}).router().ServeHTTP(w, httptest.NewRequest("GET", "/lounge.webp", nil))
	if w.Code != 200 || http.DetectContentType(w.Body.Bytes()) != "image/webp" || w.Header().Get("Content-Type") != "image/webp" {
		t.Fatal("missing cover photo", w.Code)
	}
}

func TestHelpEditsOriginalMessage(t *testing.T) {
	a := testApp(t)
	a.cfg.Club.URL = "https://example.test"
	a.publicUntil.Store(time.Now().Add(time.Minute).Unix())
	calls := make(chan string, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := strings.TrimPrefix(r.URL.Path, "/bottest/")
		if method == "answerCallbackQuery" {
			calls <- method
			fmt.Fprint(w, `{"ok":true,"result":true}`)
			return
		}
		attachment := "photo"
		caption, mode := r.FormValue("caption"), r.FormValue("parse_mode")
		if method == "editMessageMedia" {
			attachment = "image"
			var media map[string]string
			if json.Unmarshal([]byte(r.FormValue("media")), &media) != nil || media["media"] != "attach://image" ||
				media["type"] != "photo" || r.FormValue("message_id") != "87" || caption != "" || mode != "" {
				t.Error("invalid edit")
			}
			caption, mode = media["caption"], media["parse_mode"]
		}
		markup := r.FormValue("reply_markup")
		var kb struct {
			Rows [][]object `json:"inline_keyboard"`
		}
		if r.FormValue("chat_id") != "2" || mode != "HTML" || strings.Contains(caption, "https:") ||
			json.Unmarshal([]byte(markup), &kb) != nil || len(kb.Rows) < 2 || len(kb.Rows) > 3 {
			t.Error("invalid photo menu")
		}
		page := ""
		switch {
		case caption == homeText:
			page = "home"
			if !strings.Contains(fmt.Sprint(kb.Rows), "table=4&view=menu") {
				t.Error("lost QR table")
			}
		case caption == helpText:
			page = "help"
			if !strings.Contains(markup, "menu:home:4") || !strings.Contains(markup, "menu:login:4") {
				t.Error("lost navigation context")
			}
		case strings.Contains(caption, "3 минуты"):
			page = "login"
			if strings.Contains(markup, "https:") || !strings.Contains(markup, "copy_text") || !strings.Contains(markup, "menu:help:4") {
				t.Error("unexpected login link or missing copy button")
			}
		case strings.Contains(caption, "номер гостя"):
			page = "number"
			if !strings.Contains(markup, "copy_text") || !strings.Contains(caption, "<code>2</code>") {
				t.Error("invalid guest number")
			}
		default:
			t.Error("unexpected caption")
		}
		calls <- method + ":" + page
		f, _, err := r.FormFile(attachment)
		if err != nil {
			t.Error(err)
			return
		}
		defer f.Close()
		data, err := io.ReadAll(f)
		want, readErr := files.ReadFile("menus/" + page + ".jpg")
		if err != nil || readErr != nil || !bytes.Equal(data, want) {
			t.Error("wrong menu banner")
		}
		fmt.Fprint(w, `{"ok":true,"result":{"message_id":87}}`)
	}))
	defer srv.Close()
	var err error
	a.tg, err = tbot.NewClient().WithEndPoint(srv.URL).WithAccessToken("test").Build()
	check(t, err)
	defer a.tg.Stop()
	m := &tbot.Message{ID: 87, From: &tbot.User{ID: 2}, Chat: &tbot.Chat{ID: 2, Type: tbot.ChatTypePrivate}, Text: "/start table_04"}
	check(t, a.ServeUpdate(&tbot.Update{ID: 9, Message: m}))
	if !a.dispatch() || len(calls) != 1 || <-calls != "sendPhoto:home" {
		t.Fatal("initial menu delivery")
	}
	for i, op := range []string{"help", "id", "help", "login", "help", "home"} {
		q := &tbot.CallbackQuery{ID: "cb", From: m.From, Message: m, Data: "menu:" + op + ":4"}
		check(t, a.ServeUpdate(&tbot.Update{ID: int64(i + 10), CallbackQuery: q}))
		if op == "id" {
			op = "number"
		}
		if !a.dispatch() || len(calls) != 2 || <-calls != "answerCallbackQuery" || <-calls != "editMessageMedia:"+op {
			t.Fatal("wrong callback delivery", op)
		}
	}
}

func TestSignupInlineButtons(t *testing.T) {
	a := testApp(t)
	a.cfg.Club.URL = "https://example.test"
	a.cfg.Club.PhoneRegistration = true
	a.cfg.Club.Policy = "Policy"
	a.cfg.Club.Consent = "Consent"
	q := &tbot.CallbackQuery{ID: "cb", From: &tbot.User{ID: 99, FirstName: "Test"}, Message: &tbot.Message{ID: 87, Chat: &tbot.Chat{ID: 99, Type: tbot.ChatTypePrivate}}}
	var n int64
	click := func(op string) string {
		t.Helper()
		n++
		q.Data = op
		check(t, a.ServeUpdate(&tbot.Update{ID: n, CallbackQuery: q}))
		var body string
		check(t, a.db.QueryRow("select body::text from jobs where key=$1", fmt.Sprintf("reply:%d", n)).Scan(&body))
		return body
	}
	version := a.cfg.documentVersion()[:12]
	b := click("signup:age")
	if !strings.Contains(b, "signup:agree:"+version) || strings.Count(b, version) != 1 || !strings.Contains(b, "/consent") || !strings.Contains(b, "/policy") {
		t.Fatal(b)
	}
	a.cfg.Club.Policy += " v2"
	if strings.Contains(click("signup:agree:"+version), "request_contact") {
		t.Fatal("expired consent")
	}
	click("signup:age")
	if !strings.Contains(click("signup:agree:"+a.cfg.documentVersion()[:12]), "request_contact") {
		t.Fatal("missing contact button")
	}
	if !strings.Contains(click("menu:login"), "signup:age") {
		t.Fatal("unregistered account got code")
	}
}
