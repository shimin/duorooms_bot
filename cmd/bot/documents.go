package main

import (
	"fmt"
	"html"
	"net/http"
	"strings"
)

func (c Config) canRegister() bool {
	return c.Club.PhoneRegistration && strings.TrimSpace(c.Club.Policy) != "" && strings.TrimSpace(c.Club.Consent) != ""
}

// A contact can only finish the registration started with the same documents.
func (c Config) documentVersion() string {
	return digest(digest(c.Club.Policy) + digest(c.Club.Consent))
}

func (c Config) documentLinks() string {
	var links []string
	if strings.TrimSpace(c.Club.Policy) != "" {
		links = append(links, `<a href="/policy">Политика</a>`)
	}
	if strings.TrimSpace(c.Club.Consent) != "" {
		links = append(links, `<a href="/consent">Согласие</a>`)
	}
	if !c.canRegister() {
		links = append(links, "Тестовый доступ · без сбора телефонов")
	}
	return strings.Join(links, " · ")
}

func (a *App) document(title, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if strings.TrimSpace(body) == "" {
			http.Error(w, "Документ пока не опубликован", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'self'; base-uri 'none'; form-action 'none'")
		fmt.Fprintf(w, `<!doctype html>
<html lang="ru"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>%s · Две комнаты</title><link rel="stylesheet" href="/club.css">
<link rel="icon" href="/favicon.ico" sizes="16x16 32x32 48x48">
<link rel="icon" href="/favicon.svg" type="image/svg+xml" sizes="any">
<link rel="apple-touch-icon" href="/apple-touch-icon.png"></head>
<body><main class="wrap document">
<header><a class="brand" href="/">Две комнаты</a><span>Чебоксары · 18+</span></header>
<h1>%s</h1>
<article>%s</article>
<footer>%s</footer>
</main></body></html>`, html.EscapeString(title), html.EscapeString(title), html.EscapeString(body), a.cfg.documentLinks())
	}
}
