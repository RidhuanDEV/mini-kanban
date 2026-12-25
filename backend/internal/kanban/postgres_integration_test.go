package kanban

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"minikanban/backend/internal/db"
)

func TestPostgresRepositoryTeamAndIdempotency(t *testing.T) {
	connStr := os.Getenv("DATABASE_URL")
	if connStr == "" {
		t.Skip("DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	pool, err := db.Connect(ctx, connStr)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	// Create two temporary users in a role that exists after seed/migrate, clean up afterwards.
	var roleID string
	if err = pool.QueryRow(ctx, `SELECT id::text FROM roles ORDER BY created_at ASC LIMIT 1`).Scan(&roleID); err != nil {
		t.Fatalf("roles lookup (run migrate & seed first): %v", err)
	}
	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	ownerEmail := "pgtest-owner-" + suffix + "@example.test"
	memberEmail := "pgtest-member-" + suffix + "@example.test"

	var ownerID, memberID string
	if err = pool.QueryRow(ctx, `INSERT INTO users (email, password, role_id) VALUES ($1, 'hashed-not-used', $2::uuid) RETURNING id::text`, ownerEmail, roleID).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	if err = pool.QueryRow(ctx, `INSERT INTO users (email, password, role_id) VALUES ($1, 'hashed-not-used', $2::uuid) RETURNING id::text`, memberEmail, roleID).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	var projID string
	defer func() {
		cleanupCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if projID != "" {
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM mk_projects WHERE id = $1::uuid`, projID)
		}
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM users WHERE id IN ($1::uuid, $2::uuid)`, ownerID, memberID)
	}()

	svc := NewService(NewPostgresRepository(pool), []byte("pg-integration-test-pepper-32bytes!!"))
	proj, err := svc.CreateProject(ctx, ownerID, CreateProjectInput{
		Code:     "PG-" + strings.ToUpper(suffix[:6]),
		Name:     "Postgres Integration Probe",
		WipLimit: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	projID = proj.ID

	wb, err := svc.GetWorkbench(ctx, ownerID, proj.ID)
	if err != nil || wb.ViewerRole != MemberRoleOwner || len(wb.Members) != 1 {
		t.Fatalf("expected OWNER membership on project create, role=%q members=%d err=%v", wb.ViewerRole, len(wb.Members), err)
	}

	if _, err = svc.AddProjectMember(ctx, ownerID, proj.ID, memberEmail, MemberRoleMember); err != nil {
		t.Fatal(err)
	}
	if err = svc.RemoveProjectMember(ctx, ownerID, proj.ID, ownerID); err == nil {
		t.Fatal("last OWNER removal must fail in Postgres")
	}

	adr1, err := svc.CreateADR(ctx, memberID, proj.ID, CreateADRInput{
		Title:             "Initial Postgres Storage",
		ContextMd:         "Need persistence",
		DecisionMd:        "Use v1 schema",
		ConsequencesMd:    "Upgrade on ADR-002",
		OptionsConsidered: []ADROption{{Title: "v1", Summary: "Initial", Chosen: true}, {Title: "v2", Summary: "Later", Chosen: false}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.AcceptADR(ctx, ownerID, proj.ID, adr1.ID, "pg-accept-1-"+suffix); err != nil {
		t.Fatal(err)
	}

	task, err := svc.CreateTask(ctx, memberID, proj.ID, CreateTaskInput{
		Title:                "Persist schema v1",
		Status:               "READY",
		AcceptanceCriteriaMd: "Migration runs cleanly",
		AssigneeUserID:       memberID,
		AdrCodes:             []string{"ADR-001"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.TransitionTask(ctx, memberID, proj.ID, task.Code, TransitionTaskInput{
		Status:              "DONE",
		TouchedFiles:        []string{"backend/internal/db/schema.sql"},
		VerificationSummary: "pg migrate PASS",
	}); err != nil {
		t.Fatal(err)
	}

	adr2, err := svc.CreateADR(ctx, memberID, proj.ID, CreateADRInput{
		Title:             "Switch to v2 schema",
		SupersedesAdrID:   adr1.ID,
		ContextMd:         "Better indexing",
		DecisionMd:        "Use v2 schema",
		ConsequencesMd:    "Refactor schema.sql",
		OptionsConsidered: []ADROption{{Title: "v1", Summary: "Old", Chosen: false}, {Title: "v2", Summary: "New", Chosen: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	idemKey := "pg-accept-2-" + suffix
	firstOutcome, err := svc.AcceptADR(ctx, ownerID, proj.ID, adr2.ID, idemKey)
	if err != nil {
		t.Fatal(err)
	}
	replayOutcome, err := svc.AcceptADR(ctx, ownerID, proj.ID, adr2.ID, idemKey)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(firstOutcome.SpawnedTaskCodes, replayOutcome.SpawnedTaskCodes) || len(firstOutcome.SpawnedTaskCodes) != 1 {
		t.Fatalf("ADR accept idempotency replay mismatch: first=%+v replay=%+v", firstOutcome, replayOutcome)
	}

	// Sync commits dedup & ADR compliance alert against live mk_synced_commits table.
	sha := "abcdef0123456789" + suffix
	syncRes1, err := svc.SyncGitCommits(ctx, proj.ID, []GitCommitInput{
		{SHA: sha, Author: memberEmail, Message: "chore: touch " + task.Code, ChangedFiles: []string{"backend/internal/db/schema.sql"}},
	}, "pg-test", "")
	if err != nil {
		t.Fatal(err)
	}
	if syncRes1.SyncedCommits != 1 || len(syncRes1.ADRComplianceAlerts) == 0 {
		t.Fatalf("expected 1 synced commit + ADR alert, got %+v", syncRes1)
	}
	syncRes2, err := svc.SyncGitCommits(ctx, proj.ID, []GitCommitInput{
		{SHA: sha, Author: memberEmail, Message: "chore: replay " + task.Code, ChangedFiles: []string{"backend/internal/db/schema.sql"}},
	}, "pg-test", "")
	if err != nil {
		t.Fatal(err)
	}
	if syncRes2.SyncedCommits != 0 || syncRes2.SkippedDuplicates != 1 {
		t.Fatalf("expected duplicate commit skipped on replay, got %+v", syncRes2)
	}

	if err = svc.RemoveProjectMember(ctx, ownerID, proj.ID, memberID); err != nil {
		t.Fatal(err)
	}
}
