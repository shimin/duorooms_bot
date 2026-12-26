package web

import (
	"embed"
	"net/http"
	"time"

	"gitlab.com/tehidev/go/std/httpx"

	"github.com/shimin/duorooms_bot/internal"
)

func viewBuildInfo(conf *internal.Config) httpx.Handler {
	data := map[string]string{
		"git_hash":   conf.GitHash,
		"build_date": conf.BuildDate,
		"start_time": time.Now().Format(time.RFC3339),
	}
	return func(r *httpx.Request) error {
		return r.Response.JSON(http.StatusOK, data)
	}
}

func viewRobotsFile(assets *embed.FS) (httpx.Handler, error) {
	raw, err := assets.ReadFile("assets/robots.txt")
	if err != nil {
		return nil, err
	}
	txt := string(raw)
	handler := func(r *httpx.Request) error {
		return r.Response.String(http.StatusOK, txt)
	}
	return handler, nil
}

func viewAdminPage(assets *embed.FS) (httpx.Handler, error) {
	adminPage, err := assets.ReadFile("template/admin.html")
	if err != nil {
		return nil, err
	}

	view := func(r *httpx.Request) error {
		return r.Response.HTMLBytes(http.StatusOK, adminPage)
	}
	return view, nil
}
