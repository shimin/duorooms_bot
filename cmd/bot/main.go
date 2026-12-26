package main

import (
	"bytes"
	"context"
	"embed"
	"math/rand"
	"os"
	"time"

	"github.com/go-redis/redis/v9"
	"github.com/pkg/errors"

	"gitlab.com/tehidev/go/monolog"
	"gitlab.com/tehidev/go/std/fstore"
	"gitlab.com/tehidev/go/std/helpers"
	"gitlab.com/tehidev/go/std/httpx"

	"github.com/shimin/duorooms_bot/internal"
	"github.com/shimin/duorooms_bot/internal/bot"
	"github.com/shimin/duorooms_bot/internal/content"
	"github.com/shimin/duorooms_bot/internal/repo/postgres"
	"github.com/shimin/duorooms_bot/internal/web"
)

var (
	//go:embed migrations
	migrations embed.FS

	//go:embed assets
	//go:embed template
	//go:embed static
	assets embed.FS
)

var (
	GitHash   string
	BuildDate string
)

func main() {
	rand.Seed(time.Now().Unix())

	phrasesFile := getEmbedFile(&assets, "assets/phrases.yml")
	botScriptFile := getEmbedFile(&assets, "assets/bot_script.yml")

	var conf *internal.Config
	if data, err := os.ReadFile(os.Getenv("BOT_CONFIG")); err == nil {
		conf, err = internal.LoadConfig(GitHash, BuildDate, string(data))
		check(err, "LoadConfig")
	} else {
		conf, err = internal.LoadConfig(GitHash, BuildDate, os.Getenv("BOT_CONFIG"))
		check(err, "LoadConfig")
	}

	logger, loggerClose := getLogger(conf)
	defer loggerClose()

	ctx, log := logger.Branch(context.Background(), "main")
	defer log.End()
	log.Info().Msg("app started")

	phrases, err := content.NewPhrases(phrasesFile)
	check(err, "content.NewPhrases")

	db, err := postgres.Connect(ctx, conf.Postgres, &migrations)
	check(err, "postgres.Connect")
	defer db.Close(ctx)

	err = db.Migrate(ctx)
	check(err, "db.Migrate")

	rdb := redis.NewClient(&redis.Options{
		Addr:     conf.Redis.Address,
		Password: conf.Redis.Password,
		DB:       0,
	})

	fStore, err := fstore.Open(fstore.Config{
		S3Mode:        false,
		RandPrefixLen: 4,
		LocalDir:      conf.Media.DIR,
		LocalURL:      conf.Media.URL,
	})
	check(err, "fstore.Open")

	httpRouter, err := web.GetRouter(ctx, logger, conf, &assets, rdb, db)
	check(err, "web.GetRouter")

	botStop, err := bot.Start(ctx, conf.Bot, rdb, db, botScriptFile, phrases, fStore)
	check(err, "bot.Start")
	defer botStop()

	httpServerClose, err := httpx.NewServer().
		WithHost(conf.Web.Host).
		WithPort(conf.Web.HTTPPort).
		WithHandler(httpRouter).
		WithLogger(logger).
		Start(ctx)
	check(err, "httpx.NewServer.Start")
	defer httpServerClose(ctx)

	log.Debug().Msg("wait for signal")
	helpers.WaitForExit()
	log.Info().Msg("exit by signal")
}

func check(err error, msg string) {
	if err != nil {
		err = errors.WithMessage(err, msg)
		panic(err)
	}
}

func getEmbedFile(fs *embed.FS, path string) []byte {
	data, err := fs.ReadFile(path)
	check(err, "read file: "+path)
	return data
}

func getLogger(conf *internal.Config) (logger monolog.Logger, close func() error) {
	close = func() error { return nil }

	builder := monolog.New().
		WithMinLevel(conf.Logger.Level).
		WithCaller().WithStack().
		WithLabel("duorooms-bot")

	bBotToken := []byte(conf.Bot.AccessToken)
	fillToken := bytes.Repeat([]byte{'*'}, len(bBotToken))

	builder.WithHook(func(level monolog.Level, err error, data []byte) bool {
		for len(bBotToken) > 0 {
			i := bytes.Index(data, bBotToken)
			if i < 0 {
				break
			}
			copy(data[i:], fillToken)
			data = data[i+len(bBotToken):]
		}
		return true
	})

	if conf.Logger.Stdout {
		builder.WithStdout(conf.Logger.Stdout)
	}
	if conf.Logger.File {
		fileWriter, err := monolog.NewFileWriter(conf.Logger.Filename, &monolog.FileWriterConfig{
			MaxSizeMB:  100,
			MaxBackups: 5,
		})
		check(err, "monolog.NewFileWriter")
		close = fileWriter.Close
		builder.WithWriter(fileWriter)
	}

	logger = builder.Build()
	return
}
