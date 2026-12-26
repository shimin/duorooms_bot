package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shimin/tbot"
)

func testDonation(t *testing.T) *donation {
	t.Helper()
	for _, name := range []string{"DONATIONS_ENABLED", "DONATION_PHONE", "DONATION_URL"} {
		t.Setenv(name, "")
		check(t, os.Unsetenv(name))
	}
	path := filepath.Join(t.TempDir(), ".env")
	check(t, os.WriteFile(path, []byte("DONATIONS_ENABLED=true\nDONATION_PHONE=+70000000000\nDONATION_URL=https://t.tb.ru/pm_short/test_123\n"), 0600))
	d := loadDonation(path)
	if d == nil || d.Phone != "+70000000000" || d.URL != "https://t.tb.ru/pm_short/test_123" {
		t.Fatal("expected donation settings")
	}
	return d
}

func TestDonationSettings(t *testing.T) {
	d := testDonation(t)
	img, err := png.DecodeConfig(bytes.NewReader(d.QR))
	check(t, err)
	if img.Width != 440 || img.Height != img.Width {
		t.Fatal("unexpected QR size")
	}
	missing := filepath.Join(t.TempDir(), ".env")
	if loadDonation(missing) != nil {
		t.Fatal("missing configuration must disable donations")
	}
	t.Setenv("DONATIONS_ENABLED", "true")
	t.Setenv("DONATION_PHONE", d.Phone)
	t.Setenv("DONATION_URL", d.URL)
	if loadDonation(missing) == nil {
		t.Fatal("valid process settings must work")
	}
	for _, tc := range [][2]string{
		{"DONATIONS_ENABLED", "false"}, {"DONATIONS_ENABLED", "invalid"},
		{"DONATION_PHONE", "+7123"}, {"DONATION_PHONE", ""},
		{"DONATION_URL", "https://t.tb.ru.example.com/pm_short/test"},
		{"DONATION_URL", "https://t.tb.ru/pm_short/test?redirect=other"},
		{"DONATION_URL", "http://t.tb.ru/pm_short/test"},
	} {
		t.Run(tc[0], func(t *testing.T) {
			t.Setenv(tc[0], tc[1])
			if loadDonation(missing) != nil {
				t.Fatal("unexpected donation configuration")
			}
		})
	}
}

func TestDonationMenu(t *testing.T) {
	a := App{donation: testDonation(t)}
	a.cfg.Club.URL = "https://example.test"
	for _, tc := range []struct {
		role, tier string
		want       bool
	}{
		{"owner", "base", true}, {"admin", "base", true}, {"staff", "base", true},
		{"guest", "top", true}, {"guest", "vip", true}, {"guest", "base", false},
		{"dj", "vip", false}, {"dj", "top", false}, {"dj", "base", false}, {"", "vip", false},
	} {
		u := User{Role: tc.role, Tier: tc.tier}
		menu := a.menuPage(u, 5, false)
		rows := menu["reply_markup"].(object)["inline_keyboard"].([][]object)
		raw, _ := json.Marshal(rows)
		if strings.Contains(string(raw), "view=donate") != tc.want || strings.Contains(string(raw), a.donation.Phone) || strings.Contains(string(raw), a.donation.URL) {
			t.Fatal("wrong donation visibility", tc)
		}
		if tc.want && (len(rows) != 4 || len(rows[3]) != 1 || rows[3][0]["text"] != "🍜 Подать разработчику на еду" || rows[3][0]["web_app"].(object)["url"] != "https://example.test/app?view=donate") {
			t.Fatal("donation must be the last full-width button", tc)
		}
	}
}

func TestDonationRechecksAccess(t *testing.T) {
	a := testApp(t)
	a.donation = testDonation(t)
	_, err := a.db.Exec(`update member set tier='top' where id=2;
	update member set tier='vip' where id=5;
	insert into member(id,name,role,tier,registered) values
	(6,'Admin','admin','base',now()),(7,'VIP','guest','vip',now()),(8,'Pending','guest','vip',null)`)
	check(t, err)
	h := a.router()
	for _, uid := range []int64{1, 2, 3, 4, 5, 6, 7, 8} {
		_, err := a.db.Exec("insert into sessions values($1,$2,'web',now()+interval '10 minutes')", digest(fmt.Sprint(uid)), uid)
		check(t, err)
	}
	get := func(uid int64, path string, want bool) {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Cookie", "__Host-club="+fmt.Sprint(uid))
		h.ServeHTTP(w, req)
		if uid == 8 {
			if w.Code != 401 {
				t.Fatal("unregistered member", w.Code)
			}
			return
		}
		var payload struct {
			Donation *donation `json:"donation"`
		}
		check(t, json.Unmarshal(w.Body.Bytes(), &payload))
		if w.Code != 200 || (payload.Donation != nil) != want {
			t.Fatalf("wrong donation access for %d on %s, status %d", uid, path, w.Code)
		}
		if want && (payload.Donation.Phone != a.donation.Phone || payload.Donation.URL != a.donation.URL || !bytes.Equal(payload.Donation.QR, a.donation.QR)) {
			t.Fatal("invalid donation payload")
		}
	}
	const path = "/api/state?donate=1"
	for uid, want := range map[int64]bool{1: true, 2: true, 3: false, 4: true, 5: false, 6: true, 7: true, 8: false} {
		get(uid, path, want)
	}
	get(2, "/api/state", false)
	home := func(update int64, want bool) {
		t.Helper()
		m := &tbot.Message{From: &tbot.User{ID: 2}, Chat: &tbot.Chat{ID: 2, Type: tbot.ChatTypePrivate}, Text: "/start"}
		check(t, a.telegramMessage(update, m, 0, 0))
		var content string
		check(t, a.db.QueryRow("select body::text from jobs where key=$1", fmt.Sprintf("reply:%d", update)).Scan(&content))
		if strings.Contains(content, "view=donate") != want {
			t.Fatal("wrong home menu after tier change")
		}
	}
	home(81, true)
	_, err = a.db.Exec("update member set tier='base' where id=2")
	check(t, err)
	get(2, path, false)
	home(82, false)
	a.donation = nil
	get(1, path, false)
}
