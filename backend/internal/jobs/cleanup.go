package jobs

import (
	"context"
	"database/sql"
	"fmt"
	"minikanban/backend/internal/config"
	"minikanban/backend/internal/db"
	"minikanban/backend/internal/db/sqlc"
	"minikanban/backend/internal/timeutil"
	"time"
)

func instant(value time.Time) sql.NullTime { return sql.NullTime{Time: value.UTC(), Valid: true} }

func Cleanup(ctx context.Context, pool db.Connection, c config.Operations, apply bool) error {
	var familyCount, emailCount, logCount int64
	now := timeutil.Now()
	err := pool.Transaction(ctx, func(q sqlc.Querier) error {
		_ = q
		_ = c
		_ = apply
		var families, emails, logs []string
		var err error
		families, err = q.CleanupFamilies(ctx, sqlc.CleanupFamiliesParams{Cutoff: instant(now.Add(-time.Duration(c.SessionDays) * 24 * time.Hour)), BatchSize: int32(c.BatchSize)})
		if err != nil {
			return err
		}
		if c.AuditEnabled {
			logs, err = q.CleanupAudit(ctx, sqlc.CleanupAuditParams{Cutoff: instant(now.Add(-time.Duration(c.AuditDays) * 24 * time.Hour)), BatchSize: int32(c.BatchSize)})
			if err != nil {
				return err
			}
		}
		if apply {
			for _, id := range families {
				if err = q.DeleteFamily(ctx, id); err != nil {
					return err
				}
			}
			for _, id := range logs {
				if err = q.DeleteAudit(ctx, id); err != nil {
					return err
				}
			}
		}
		familyCount, emailCount, logCount = int64(len(families)), int64(len(emails)), int64(len(logs))
		fmt.Printf("apply=%t families=%d outbox=%d audit=%d\n", apply, len(families), len(emails), len(logs))
		return nil
	})
	if err == nil {
		_, _, _ = familyCount, emailCount, logCount
	}
	return err
}
