package httpapi

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"log/slog"
	"minikanban/backend/internal/app"
	"minikanban/backend/internal/config"
	"minikanban/backend/internal/db"
)

// Nil pools are deliberate in transport-only tests: authenticated business paths
// are exercised separately against a real PostgreSQL database.
func newTestServer(
	c config.Config,
	pool *pgxpool.Pool,
	logger *slog.Logger,
) (*Server, error) {
	var connection db.Connection
	if pool != nil {
		connection = db.WrapPostgreSQL(pool)
	}
	services := app.New(
		c,
		connection,
		logger,
	)
	return NewServer(
		c,
		connection,
		services,
		logger,
	)
}
func testLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }
