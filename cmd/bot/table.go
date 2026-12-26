package main

import (
	"html/template"
	"log"
	"net/http"
	"regexp"
	"strconv"
)

var (
	tablePage = template.Must(template.ParseFS(files, "web/table.html"))
	botName   = regexp.MustCompile(`^[A-Za-z0-9_]+$`)
)

// This public URL is printed on the table. Opening it never starts a visit.
func (a *App) tableLanding(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	n, err := strconv.ParseUint(code, 10, 8)
	if err != nil || len(code) != 2 || n < 1 || n > 11 {
		http.NotFound(w, r)
		return
	}
	c := a.cfg.Club
	if !botName.MatchString(c.Username) {
		http.Error(w, "Вход временно недоступен. Обратитесь к сотруднику.", http.StatusServiceUnavailable)
		return
	}
	data := struct {
		Desk          int
		Telegram, Max string
		Documents     template.HTML
	}{
		Desk:      int(n),
		Telegram:  "https://t.me/" + c.Username + "?start=table_" + code,
		Documents: template.HTML(a.cfg.documentLinks()), // Only fixed, local links.
	}
	if botName.MatchString(c.MaxUsername) {
		data.Max = "https://max.ru/" + c.MaxUsername + "?start=table_" + code
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'self'; base-uri 'none'; frame-ancestors 'none'")
	w.Header().Set("X-Robots-Tag", "noindex")
	if err := tablePage.Execute(w, data); err != nil {
		log.Printf("Render table page: %v", err)
	}
}
