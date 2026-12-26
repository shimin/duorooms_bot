package web

import (
	"context"
	"crypto/subtle"
	"embed"

	"github.com/go-redis/redis/v9"

	"gitlab.com/tehidev/go/monolog"
	"gitlab.com/tehidev/go/std/httpx"
	"gitlab.com/tehidev/go/std/httpx/middlewares"

	"github.com/shimin/duorooms_bot/internal"
	"github.com/shimin/duorooms_bot/internal/repo"
)

func GetRouter(
	ctx context.Context, logger monolog.Logger, conf *internal.Config,
	assets *embed.FS,
	rdb *redis.Client, db repo.DB) (*httpx.Router, error) {

	r := httpx.NewRouter()

	err := r.StaticFS("/static/*", "static", assets, &httpx.Compressor{
		GzipDisable: true,
	})
	if err != nil {
		return nil, err
	}

	r.Media("/media/*", conf.Media.DIR)

	r.AddMiddleware(
		&middlewares.CSRF{},
		&middlewares.MonoLogger{Logger: logger, RequestInfo: conf.GitHash != ""},
	)

	r.GET("/build-info", viewBuildInfo(conf))

	robotsHandler, err := viewRobotsFile(assets)
	if err != nil {
		return nil, err
	}
	r.GET("/robots.txt", robotsHandler)

	r.AddMiddleware(&middlewares.BasicAuth{Resolve: func(username, password string) bool {
		return username == "admin" && conf.Web.AdminPassword != "" &&
			subtle.ConstantTimeCompare([]byte(password), []byte(conf.Web.AdminPassword)) == 1
	}})

	adminPageHandler, err := viewAdminPage(assets)
	if err != nil {
		return nil, err
	}
	r.GET("/admin", adminPageHandler)
	r.GET("/admin/", adminPageHandler)
	r.GET("/admin/*", adminPageHandler)

	r.Group("/api/v1", func() {
		r.GET("/dashboard", viewDashboard(db))
		r.Group("/users", func() {
			r.GET("", viewUsersList(db))
			r.Group("/#user-id", func() {
				r.GET("/overview", viewUserOverview(db))
				r.DELETE("/referral", viewUserClearReferral(db))
			})
		})
		r.Group("/chats", func() {
			r.GET("", viewChatsList(db))
			r.Group("/#chat-id", func() {
				r.GET("/overview", viewChatOverview(db))
			})
		})
	})

	return r, nil
}
