package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shimin/duorooms_bot/internal"
	"github.com/shimin/duorooms_bot/internal/web"
)

func TestAdminRoutes(t *testing.T) {
	conf := &internal.Config{
		Media: internal.MediaConfig{DIR: t.TempDir()},
		Web:   internal.WebConfig{AdminPassword: "test-password"},
	}
	logger, closeLogger := getLogger(conf)
	defer closeLogger()
	router, err := web.GetRouter(context.Background(), logger, conf, &assets, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/admin", "/admin/", "/admin/dashboard"} {
		for _, auth := range []bool{false, true} {
			r := httptest.NewRequest(http.MethodGet, path, nil)
			want := http.StatusUnauthorized
			if auth {
				r.SetBasicAuth("admin", conf.Web.AdminPassword)
				want = http.StatusOK
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			if w.Code != want {
				t.Errorf("GET %s auth=%t: got %d, want %d", path, auth, w.Code, want)
			}
		}
	}
}
