package bot

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/go-redis/redis/v9"

	"gitlab.com/tehidev/go/monolog"
	"gitlab.com/tehidev/go/std/fstore"
	"gitlab.com/tehidev/go/tbot"
	"gitlab.com/tehidev/go/tbot/codes"

	"github.com/shimin/duorooms_bot/internal"
	"github.com/shimin/duorooms_bot/internal/content"
	"github.com/shimin/duorooms_bot/internal/repo"
)

func Start(
	ctx context.Context, conf internal.BotConfig,
	rdb *redis.Client, db repo.DB,
	scriptFile []byte, phrases *content.Phrases, fStore fstore.Client) (context.CancelFunc, error) {

	signal := make(chan error)

	go runBot(ctx, signal, conf, rdb, db, scriptFile, phrases, fStore)

	stopFunc := func() {
		signal <- nil
		<-signal
	}
	return stopFunc, <-signal
}

func runBot(
	ctx context.Context, signal chan error, conf internal.BotConfig,
	rdb *redis.Client, db repo.DB,
	scriptFile []byte, phrases *content.Phrases, fStore fstore.Client) {

	ctx, log := monolog.Branch(ctx, "bot")

	defer close(signal)

	client, err := tbot.NewClient().
		WithHTTPClient(&http.Client{Timeout: 45 * time.Second}).
		WithAccessToken(conf.AccessToken).
		Build()
	if err != nil {
		signal <- err
		return
	}

	// Transport errors can contain the bot token in the request URL.
	me, err := client.GetMe()
	if err != nil {
		client.Stop()
		signal <- errors.New("Telegram getMe failed")
		return
	}
	log.Info().Str("username", me.Username).Msg("Telegram connected")

	storage := newStorage(ctx, rdb, db)

	if err = storage.Migrate(); err != nil {
		signal <- err
		return
	}

	events := newEvents(ctx, db, client)

	errorHandler := func(err error) {
		e := log.Warn().Err(err)
		if rErr, ok := err.(*tbot.ErrRuntime); ok {
			e.JSON("cursor", rErr.Cursor)
		}
		e.Send()
	}

	builder := tbot.NewRuntime().WithContext(ctx).WithStorage(storage).WithErrorHandler(errorHandler)
	runtime, err := buildRuntime(builder, scriptFile, log, client, db, storage, events, phrases, fStore)
	if err != nil {
		signal <- err
		return
	}
	defer runtime.Wait()

	queue, err := tbot.NewQueue().
		WithHandler(runtime).
		WithStorage(storage).
		Start()
	if err != nil {
		signal <- err
		return
	}
	defer queue.Stop()

	poller, err := tbot.NewPoller().
		WithClient(client).
		WithHandler(queue).
		WithStorage(storage).
		Start()
	if err != nil {
		signal <- err
		return
	}
	defer poller.Stop()

	defer client.Stop()

	signal <- nil // start signal
	<-signal      // waiting stop signal
}

func downloadPhoto(client *tbot.Client, photos []tbot.PhotoSize) (name string, data []byte, err error) {
	photo := photos[len(photos)-1]
	link, err := client.GetFileLink(&tbot.RequestGetFile{
		FileID: photo.FileID,
	})
	if err != nil {
		return "", nil, err
	}

	res, err := http.Get(link)
	if err != nil {
		return "", nil, err
	}
	defer res.Body.Close()

	name = photo.FileUniqueID + ".jpg"
	data, err = io.ReadAll(res.Body)
	return name, data, err
}

func buildRuntime(builder *tbot.RuntimeBuilder, scriptFile []byte, log monolog.Log, client *tbot.Client,
	db repo.DB, storage *Storage, events *Events, phrases *content.Phrases, fStore fstore.Client) (*tbot.Runtime, error) {
	return builder.
		WithDescriptionData(scriptFile).
		WithDefaultLanguage(codes.Russian).
		//
		WithAction("send_message", actionSendMessage(client)).
		WithAction("typing_status", actionTypingStatus(client)).
		WithAction("standby", actionStandby).
		//
		WithAction("check_user_and_chat_type", actionCheckUserAndChatType(client, db, storage, events)).
		//
		WithAction("send_greet_message", actionSendGreetMessage(client)).
		WithAction("reset_conversation", actionResetConversation).
		WithAction("select_next_player", actionSelectNextPlayer(client)).
		WithAction("ask_question", actionAskQuestion(log, client, phrases, db, fStore, events)).
		WithAction("done_message", actionDoneMessage(client)).
		WithAction("listen", actionPrivateListen(client, db, storage)).
		//
		Build()
}
