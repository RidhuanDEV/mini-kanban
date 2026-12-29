package kanban

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"minikanban/backend/internal/fault"
)

func approvalKey(kind string, code string) string {
	k := strings.ToUpper(strings.TrimSpace(kind))
	c := strings.TrimSpace(code)
	if k == ApprovalKindDocument {
		c = strings.ToLower(c)
	} else {
		c = strings.ToUpper(c)
	}
	return k + ":" + c
}

func (m *MemoryRepository) markApprovalStaleLocked(st *projectState, kind string, code string, newVersion int, now time.Time) {
	if st.approvals == nil {
		return
	}
	key := approvalKey(kind, code)
	ap, ok := st.approvals[key]
	if !ok {
		return
	}
	ap.CurrentVersion = newVersion
	if ap.Status == ApprovalStatusApproved && newVersion > ap.ApprovedVersion {
		ap.Status = ApprovalStatusStale
	}
	ap.UpdatedAt = now
	st.approvals[key] = ap
}

func (m *MemoryRepository) sortedApprovalsLocked(st *projectState) []ArtifactApproval {
	out := make([]ArtifactApproval, 0, len(st.approvals))
	for _, ap := range st.approvals {
		out = append(out, ap)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ArtifactKind != out[j].ArtifactKind {
			return out[i].ArtifactKind < out[j].ArtifactKind
		}
		return out[i].ArtifactCode < out[j].ArtifactCode
	})
	return out
}

func (m *MemoryRepository) SetMockupLifecycle(_ context.Context, projectID string, code string, lifecycleStatus string) (MockupArtifact, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return MockupArtifact{}, fault.New(fault.Missing, "Project not found")
	}
	mk, exists := st.mockups[code]
	if !exists {
		return MockupArtifact{}, fault.New(fault.Missing, "Mockup not found: "+code)
	}
	now := time.Now().UTC()
	mk.LifecycleStatus = lifecycleStatus
	mk.Version++
	mk.UpdatedAt = now
	st.mockups[code] = mk
	m.markApprovalStaleLocked(st, ApprovalKindMockup, code, mk.Version, now)
	m.appendAuditLocked(st, "", "member", "mockup.lifecycle", code, lifecycleStatus, "Updated mockup lifecycle to "+lifecycleStatus)
	return mk, nil
}

func (m *MemoryRepository) MigrateDesignLinks(_ context.Context, projectID string, in MigrateDesignLinksInput) (DesignMigrationResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return DesignMigrationResult{}, fault.New(fault.Missing, "Project not found")
	}
	res := DesignMigrationResult{
		DryRun:         in.DryRun,
		Applied:        false,
		MatchedMockups: []string{},
		AffectedTasks:  []string{},
		Conflicts:      []DesignMigrationConflict{},
		UpdatedMockups: []MockupArtifact{},
	}

	candidates := make([]MockupArtifact, 0)
	for _, mk := range st.mockups {
		if mk.LifecycleStatus == MockupLifecycleArchived {
			continue
		}
		if in.OldFigcraftPath != "" {
			if strings.EqualFold(strings.TrimSpace(mk.FigcraftPath), in.OldFigcraftPath) {
				candidates = append(candidates, mk)
			}
		} else {
			if _, okCode := in.NodeMappings[mk.Code]; okCode {
				candidates = append(candidates, mk)
			} else if mk.FigcraftNodeID != "" {
				if _, okNode := in.NodeMappings[mk.FigcraftNodeID]; okNode {
					candidates = append(candidates, mk)
				}
			}
		}
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].Code < candidates[j].Code })
	if len(candidates) == 0 {
		res.Conflicts = append(res.Conflicts, DesignMigrationConflict{
			EntityType: "MOCKUP",
			EntityCode: in.OldFigcraftPath,
			Code:       "NO_MATCHING_MOCKUPS",
			Reason:     "Tidak ada mockup ACTIVE yang cocok dengan path/pemetaan yang diberikan.",
		})
		return res, nil
	}

	resolvedNode := map[string]string{}
	matchedSet := map[string]struct{}{}
	for _, mk := range candidates {
		res.MatchedMockups = append(res.MatchedMockups, mk.Code)
		matchedSet[mk.Code] = struct{}{}
		newNode := strings.TrimSpace(in.NodeMappings[mk.Code])
		if newNode == "" && mk.FigcraftNodeID != "" {
			newNode = strings.TrimSpace(in.NodeMappings[mk.FigcraftNodeID])
		}
		if newNode == "" {
			res.Conflicts = append(res.Conflicts, DesignMigrationConflict{
				EntityType: "MOCKUP",
				EntityCode: mk.Code,
				Code:       "MISSING_NODE_MAPPING",
				Reason:     fmt.Sprintf("Node tujuan FigCraft belum dipetakan untuk %s (node lama: %s).", mk.Code, orDash(mk.FigcraftNodeID)),
			})
		} else {
			resolvedNode[mk.Code] = newNode
		}
		if expVer, check := in.ExpectedMockupVersions[mk.Code]; check && expVer > 0 && mk.Version != expVer {
			res.Conflicts = append(res.Conflicts, DesignMigrationConflict{
				EntityType: "MOCKUP",
				EntityCode: mk.Code,
				Code:       "VERSION_CONFLICT",
				Reason:     fmt.Sprintf("Versi mockup %s berubah (diharapkan v%d, server v%d).", mk.Code, expVer, mk.Version),
			})
		}
	}

	affectedTasks := []string{}
	for _, t := range m.sortedTasksLocked(st) {
		linked := false
		for _, mc := range t.MockupCodes {
			if _, hit := matchedSet[mc]; hit {
				linked = true
				break
			}
		}
		if !linked {
			continue
		}
		affectedTasks = append(affectedTasks, t.Code)
		if expVer, check := in.ExpectedTaskVersions[t.Code]; check && expVer > 0 && t.Version != expVer {
			res.Conflicts = append(res.Conflicts, DesignMigrationConflict{
				EntityType: "TASK",
				EntityCode: t.Code,
				Code:       "VERSION_CONFLICT",
				Reason:     fmt.Sprintf("Versi kartu %s berubah sebelum migrasi (diharapkan v%d, server v%d).", t.Code, expVer, t.Version),
			})
		}
	}
	res.AffectedTasks = affectedTasks

	if in.DryRun || len(res.Conflicts) > 0 {
		return res, nil
	}

	now := time.Now().UTC()
	for _, mk := range candidates {
		mk.FigcraftPath = in.NewFigcraftPath
		mk.FigcraftNodeID = resolvedNode[mk.Code]
		if mk.FigcraftNodeID != "" {
			mk.FigcraftURI = "figcraft://node/" + mk.FigcraftNodeID
		}
		mk.Version++
		mk.UpdatedAt = now
		st.mockups[mk.Code] = mk
		m.markApprovalStaleLocked(st, ApprovalKindMockup, mk.Code, mk.Version, now)
		res.UpdatedMockups = append(res.UpdatedMockups, mk)
	}
	res.Applied = true
	m.appendAuditLocked(st, in.APIKeyPrefix, in.ActorLabel, "mockup.migrate", fmt.Sprintf("%d mockups", len(res.UpdatedMockups)), "MIGRATED", "Migrated FigCraft links to "+in.NewFigcraftPath)
	return res, nil
}

func (m *MemoryRepository) ApproveArtifact(_ context.Context, projectID string, in ApproveArtifactInput) (ArtifactApproval, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return ArtifactApproval{}, fault.New(fault.Missing, "Project not found")
	}
	var currentVer int
	switch in.ArtifactKind {
	case ApprovalKindDocument:
		doc, found := st.docs[in.ArtifactCode]
		if !found {
			return ArtifactApproval{}, fault.New(fault.Missing, "Document not found: "+in.ArtifactCode)
		}
		currentVer = doc.CurrentVersion
	case ApprovalKindMockup:
		mk, found := st.mockups[in.ArtifactCode]
		if !found {
			return ArtifactApproval{}, fault.New(fault.Missing, "Mockup not found: "+in.ArtifactCode)
		}
		currentVer = mk.Version
	case ApprovalKindERD:
		ent, found := st.erdEntities[in.ArtifactCode]
		if !found {
			return ArtifactApproval{}, fault.New(fault.Missing, "ERD entity not found: "+in.ArtifactCode)
		}
		currentVer = ent.Version
	default:
		return ArtifactApproval{}, fault.New(fault.Invalid, "Unsupported artifact kind")
	}
	if in.ExpectedVersion > 0 && in.ExpectedVersion != currentVer {
		return ArtifactApproval{}, fault.New(fault.Duplicate, fmt.Sprintf("Artifact %s %s is at v%d, expected v%d", in.ArtifactKind, in.ArtifactCode, currentVer, in.ExpectedVersion))
	}
	now := time.Now().UTC()
	if st.approvals == nil {
		st.approvals = map[string]ArtifactApproval{}
	}
	key := approvalKey(in.ArtifactKind, in.ArtifactCode)
	existing, exists := st.approvals[key]
	ap := ArtifactApproval{
		ID:              uuid.NewString(),
		ProjectID:       projectID,
		ArtifactKind:    in.ArtifactKind,
		ArtifactCode:    in.ArtifactCode,
		ApprovedVersion: currentVer,
		CurrentVersion:  currentVer,
		Status:          ApprovalStatusApproved,
		ApproverUserID:  in.ApproverUserID,
		ApproverLabel:   in.ApproverLabel,
		Note:            in.Note,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if exists {
		ap.ID = existing.ID
		ap.CreatedAt = existing.CreatedAt
	}
	st.approvals[key] = ap
	m.appendAuditLocked(st, "", in.ApproverLabel, "artifact.approve", in.ArtifactKind+":"+in.ArtifactCode, ApprovalStatusApproved, fmt.Sprintf("Approved v%d", currentVer))
	return ap, nil
}

func (m *MemoryRepository) BulkEditTasks(_ context.Context, projectID string, in BulkEditTasksInput) (BulkEditResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return BulkEditResult{}, fault.New(fault.Missing, "Project not found")
	}
	res := BulkEditResult{
		DryRun:       in.DryRun,
		Mode:         in.Mode,
		Items:        make([]BulkEditItemResult, 0, len(in.Items)),
		UpdatedTasks: []Task{},
	}
	staged := make([]Task, 0, len(in.Items))
	seen := map[string]struct{}{}
	for _, item := range in.Items {
		code := strings.ToUpper(strings.TrimSpace(item.TaskCode))
		if _, dup := seen[code]; dup {
			res.ConflictCount++
			res.Items = append(res.Items, BulkEditItemResult{
				TaskCode: code,
				Ok:       false,
				Code:     "DUPLICATE_ITEM",
				Reason:   "Kartu muncul lebih dari satu kali dalam batch edit massal.",
			})
			continue
		}
		seen[code] = struct{}{}
		cur, found := findTaskLocked(st, code)
		next, errRes := validateBulkItem(item, cur, found)
		if errRes != nil {
			res.ConflictCount++
			res.Items = append(res.Items, *errRes)
			continue
		}
		staged = append(staged, next)
		res.Items = append(res.Items, BulkEditItemResult{
			TaskCode:      cur.Code,
			Ok:            true,
			Applied:       false,
			ServerVersion: cur.Version,
		})
	}

	if in.DryRun {
		return res, nil
	}
	if in.Mode == BulkModeAtomic && res.ConflictCount > 0 {
		res.RolledBack = true
		return res, nil
	}

	now := time.Now().UTC()
	appliedCodes := map[string]Task{}
	for _, next := range staged {
		next.Version++
		next.UpdatedAt = now
		st.tasks[next.ID] = next
		appliedCodes[next.Code] = next
		res.UpdatedTasks = append(res.UpdatedTasks, next)
		res.AppliedCount++
	}
	for i := range res.Items {
		if updated, ok := appliedCodes[res.Items[i].TaskCode]; ok {
			res.Items[i].Applied = true
			res.Items[i].ServerVersion = updated.Version
		}
	}
	slices.SortFunc(res.UpdatedTasks, func(a, b Task) int { return strings.Compare(a.Code, b.Code) })
	if res.AppliedCount > 0 {
		m.appendAuditLocked(st, in.APIKeyPrefix, in.ActorLabel, "tasks.bulk_edit", fmt.Sprintf("%d tasks", res.AppliedCount), in.Mode, fmt.Sprintf("Applied %d bulk edits (%d conflicts)", res.AppliedCount, res.ConflictCount))
	}
	return res, nil
}
