package app

import (
	"time"

	"log/slog"
	"minikanban/backend/internal/audit"
	"minikanban/backend/internal/auth"
	"minikanban/backend/internal/config"
	"minikanban/backend/internal/db"
	"minikanban/backend/internal/db/sqlc"
	"minikanban/backend/internal/kanban"
	"minikanban/backend/internal/permission"
	"minikanban/backend/internal/role"
	"minikanban/backend/internal/user"
)

type Services struct {
	Auth        *auth.Service
	Users       *user.Service
	Roles       *role.Service
	Permissions *permission.Service
	Kanban      *kanban.Service
	Audit       *audit.Writer
}

func New(
	c config.Config,
	pool db.Connection,
	logger *slog.Logger,
) Services {
	_, _, _ = c, pool, logger
	var q sqlc.Querier = sqlc.New(nil)
	if pool != nil {
		q = pool.Queries()
	}
	a := &audit.Writer{Pool: pool, Log: logger}
	r := &role.Service{
		Pool:    pool,
		Queries: q,
		Audit:   a,
	}
	var kanbanRepo kanban.Repository
	if pool != nil && pool.PGPool() != nil {
		kanbanRepo = kanban.NewPostgresRepository(pool.PGPool())
	} else {
		kanbanRepo = kanban.NewMemoryRepository()
	}
	return Services{
		Auth: &auth.Service{
			Pool:            pool,
			Queries:         q,
			Audit:           a,
			Secret:          []byte(c.JWTSecret),
			Issuer:          c.JWTIssuer,
			Audience:        c.JWTAudience,
			RefreshIdle:     days(c.RefreshIdleDays),
			RefreshAbsolute: days(c.RefreshAbsoluteDays),
		},
		Users: &user.Service{
			Pool:    pool,
			Queries: q,
			Audit:   a,
			Roles:   r,
		},
		Roles: r,
		Permissions: &permission.Service{
			Pool:    pool,
			Queries: q,
			Audit:   a,
		},
		Kanban: kanban.NewService(kanbanRepo, []byte(c.JWTSecret)),
		Audit:  a,
	}
}

func days(n int) time.Duration { return time.Duration(n) * 24 * time.Hour }
