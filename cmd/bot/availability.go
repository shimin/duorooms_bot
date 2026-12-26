package main

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

// Telegram passes signed user data to Web Apps. Do not send launch links or
// login codes while DNS, TLS or the reverse proxy points at another service.
func (a *App) publicReady() bool { return a.publicUntil.Load() > time.Now().Unix() }
func (a *App) checkPublicSite(ctx context.Context) {
	client := http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	ready := false
	for {
		if a.probe(ctx, &client) {
			a.publicUntil.Store(time.Now().Add(90 * time.Second).Unix())
		}
		if ready != a.publicReady() {
			ready = a.publicReady()
			log.Printf("Mini App reachable: %t", ready)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
func (a *App) probe(ctx context.Context, client *http.Client) bool {
	req, err := http.NewRequestWithContext(ctx, "GET", a.cfg.Club.URL+"/build-info", nil)
	if err != nil || req.URL.Scheme != "https" {
		return false
	}
	req.Close = true
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	var info map[string]string
	return res.StatusCode == 200 && json.NewDecoder(io.LimitReader(res.Body, 1024)).Decode(&info) == nil && info["git_hash"] == GitHash && info["build_date"] == BuildDate && len(info) == 2
}

// Observe the running poller without making a competing getUpdates request.
// The token-containing request URL must never enter logs or the health response.
type pollTransport struct{ app *App }

func (p pollTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := http.DefaultTransport.RoundTrip(req)
	if strings.HasSuffix(req.URL.Path, "/getUpdates") {
		if err == nil && res.StatusCode == http.StatusOK {
			p.app.pollUntil.Store(time.Now().Add(time.Minute).Unix())
		} else {
			p.app.pollUntil.Store(0)
		}
	}
	return res, err
}

func (a *App) readiness(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	db := a.db.PingContext(ctx) == nil
	poll := a.pollUntil.Load() > time.Now().Unix()
	site := a.publicReady()
	w.Header().Set("Content-Type", "application/json")
	if !db || !poll || !site {
		w.WriteHeader(http.StatusServiceUnavailable)
	}
	json.NewEncoder(w).Encode(map[string]bool{"database": db, "telegram": poll, "https": site})
}
