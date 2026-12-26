package main

import (
	"fmt"
	"image/png"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shimin/tbot"
	"gopkg.in/yaml.v3"
)

func TestSiteArtwork(t *testing.T) {
	a := &App{}
	a.cfg.Club.Policy = "Политика"
	a.cfg.Club.Consent = "Согласие"
	router := a.router()
	get := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 {
			t.Fatalf("%s returned %d", path, w.Code)
		}
		return w
	}
	for _, path := range []string{"/", "/app", "/staff", "/music", "/policy", "/consent"} {
		w := get(path)
		for _, icon := range []string{"/favicon.svg", "/favicon.ico", "/apple-touch-icon.png"} {
			if !strings.Contains(w.Body.String(), `href="`+icon+`"`) {
				t.Errorf("%s missing %s", path, icon)
			}
		}
		if csp := w.Header().Get("Content-Security-Policy"); csp != "" && !strings.Contains(csp, "img-src 'self'") {
			t.Errorf("%s blocks its own icon", path)
		}
	}
	for path, want := range map[string]string{
		"/favicon.svg": "image/svg+xml", "/favicon.ico": "image/x-icon",
		"/apple-touch-icon.png": "image/png", "/lounge.webp?v=2": "image/webp",
	} {
		w := get(path)
		if w.Header().Get("Content-Type") != want || w.Body.Len() == 0 {
			t.Errorf("%s missing or unexpected content type", path)
		}
	}
	cfg, err := png.DecodeConfig(get("/apple-touch-icon.png").Body)
	check(t, err)
	if cfg.Width != 180 || cfg.Height != 180 {
		t.Fatal("invalid touch icon size")
	}
}

func TestDocumentPublication(t *testing.T) {
	a := &App{}
	check(t, yaml.Unmarshal([]byte("club:\n  policy: |\n    Первая строка\n    <script>markup</script>\n  consent: '  '\n  phone_registration: true\n"), &a.cfg))
	if a.cfg.canRegister() {
		t.Fatal("empty consent accepted")
	}
	get := func(path string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		a.router().ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != status {
			t.Fatalf("%s returned %d", path, w.Code)
		}
		return w.Body.String()
	}
	get("/consent", 503)
	if strings.Contains(get("/", 200), `href="/consent"`) {
		t.Fatal("unpublished consent linked")
	}
	a.cfg.Club.Consent = "Тест согласия"
	if !a.cfg.canRegister() {
		t.Fatal("explicit enable ignored")
	}
	a.cfg.Club.PhoneRegistration = false
	if a.cfg.canRegister() {
		t.Fatal("publication enabled phone collection")
	}
	policy := get("/policy", 200)
	if !strings.Contains(policy, "Первая строка\n&lt;script&gt;markup&lt;/script&gt;") || strings.Contains(policy, "<script>") || strings.Contains(policy, "Тест согласия") {
		t.Fatal("unsafe or mixed content")
	}
	if !strings.Contains(get("/consent", 200), "Тест согласия") {
		t.Fatal("missing consent")
	}
	for _, p := range []string{"/", "/app", "/staff", "/music"} {
		body := get(p, 200)
		if !strings.Contains(body, `href="/policy"`) || !strings.Contains(body, `href="/consent"`) || strings.Contains(body, "__DOCUMENTS__") {
			t.Fatalf("missing links at %s", p)
		}
	}
}

func TestPublishedDocumentsWithRegistrationClosed(t *testing.T) {
	a := testApp(t)
	c := &a.cfg.Club
	c.URL = "https://example.test"
	c.Policy = "Политика"
	c.Consent = "Согласие"
	m := &tbot.Message{Chat: &tbot.Chat{ID: 99, Type: tbot.ChatTypePrivate}, From: &tbot.User{ID: 99, FirstName: "Test"}}
	send := func(n int64, txt string) string {
		t.Helper()
		m.Text = txt
		check(t, a.ServeUpdate(&tbot.Update{ID: n, Message: m}))
		var body string
		check(t, a.db.QueryRow("select body::text from jobs where key=$1", fmt.Sprintf("reply:%d", n)).Scan(&body))
		return body
	}
	old := "Согласен · " + a.cfg.documentVersion()[:12]
	if body := send(41, old); strings.Contains(body, "request_contact") || !strings.Contains(body, "/policy") || !strings.Contains(body, "/consent") {
		t.Fatal("published-only flow", body)
	}
	m.Contact = &tbot.Contact{UserID: 99, PhoneNumber: "00000000000"}
	send(42, "")
	var ok bool
	check(t, a.db.QueryRow("select not exists(select from member where id=99)").Scan(&ok))
	if !ok {
		t.Fatal("account created while closed")
	}
	m.Contact = nil
	c.PhoneRegistration = true
	send(420, "Мне есть 18 лет")
	if !strings.Contains(send(43, old), "request_contact") {
		t.Fatal("explicit enable failed")
	}
	c.Policy += " новая редакция"
	m.Contact = &tbot.Contact{UserID: 99, PhoneNumber: "00000000000"}
	send(44, "")
	check(t, a.db.QueryRow("select phone is null and registered is null from member where id=99").Scan(&ok))
	if !ok {
		t.Fatal("stale policy accepted")
	}
}
