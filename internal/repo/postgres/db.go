package postgres

import (
	"context"
	"embed"
	"time"

	"github.com/pkg/errors"

	"gitlab.com/tehidev/go/std/postgres"

	"github.com/shimin/duorooms_bot/internal"
	"github.com/shimin/duorooms_bot/internal/repo"
)

type (
	PK      = repo.PK
	Context = context.Context

	Tx = postgres.Tx
)

var (
	ErrNoRows = postgres.ErrNoRows

	ErrTxClosed         = postgres.ErrTxClosed
	ErrTxCommitRollback = postgres.ErrTxCommitRollback
)

type DB struct {
	*postgres.Conn
}

func Connect(ctx Context, conf internal.PostgresConfig, migrations *embed.FS) (*DB, error) {
	conn, err := postgres.New().
		WithAddress(conf.Address).
		WithDatabase(conf.Database).
		WithCredentials(conf.Username, conf.Password).
		WithEmbeddedMigrations(migrations).
		Connect(ctx)
	if err != nil {
		return nil, stack(err)
	}
	return &DB{Conn: conn}, nil
}

func stack(err error) error {
	if err == nil {
		return nil
	}
	return errors.WithStack(err)
}

func nowUnixTime() int64 {
	return time.Now().Unix()
}
