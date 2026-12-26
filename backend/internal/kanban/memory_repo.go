package kanban

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"minikanban/backend/internal/fault"
)

var taskCodeMentionPattern = regexp.MustCompile(`(?i)\bTASK-[0-9]{1,6}\b`)

type memUser struct {
	ID    string
	Email string
}

type projectState struct {
	project       Project
	nextTaskSeq   int
	nextAdrSeq    int
	nextEpicSeq   int
	nextSprintSeq int
	members       map[string]ProjectMember
	syncedCommits map[string]struct{}
	docs          map[string]SpecDocument
	reqs          map[string]RequirementNode
	adrs          map[string]ADR
	mockups       map[string]MockupArtifact
	epics         map[string]Epic
	sprints       map[string]Sprint
	erdEntities   map[string]ERDEntity
	apiContracts  map[string]APIContract
	tasks         map[string]Task
	impactByIdem  map[string]ADRAcceptOutcome
	audits        []AgentAuditEntry
}

type MemoryRepository struct {
	mu           sync.Mutex
	projects     map[string]*projectState
	apiKeys      map[string]StoredAPIKey
	usersByEmail map[string]memUser
	auditSeq     int64
}

func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		projects:     map[string]*projectState{},
		apiKeys:      map[string]StoredAPIKey{},
		usersByEmail: map[string]memUser{},
	}
}

// RegisterUser seeds a known user account into the in-memory repository for team tests.
func (m *MemoryRepository) RegisterUser(id string, email string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	clean := strings.ToLower(strings.TrimSpace(email))
	m.usersByEmail[clean] = memUser{ID: id, Email: clean}
}

func (m *MemoryRepository) ListProjects(_ context.Context, userID string) ([]Project, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Project{}
	for _, st := range m.projects {
		if _, ok := st.members[userID]; !ok && st.project.OwnerUserID != userID {
			continue
		}
		p := m.enrichCountsLocked(st)
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (m *MemoryRepository) CreateProject(_ context.Context, ownerUserID string, in CreateProjectInput) (Project, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, st := range m.projects {
		if st.project.OwnerUserID == ownerUserID && st.project.Code == in.Code {
			return Project{}, fault.New(fault.Duplicate, "Project code already exists")
		}
	}
	now := time.Now().UTC()
	id := uuid.NewString()
	reqUI := true
	if in.RequireFigcraftOnUI != nil {
		reqUI = *in.RequireFigcraftOnUI
	}
	dodTpl := append([]string{}, in.DefaultDodTemplate...)
	if dodTpl == nil {
		dodTpl = []string{}
	}
	labels := append([]string{}, in.CustomLabels...)
	if labels == nil {
		labels = []string{}
	}
	p := Project{
		ID:                  id,
		OwnerUserID:         ownerUserID,
		Code:                in.Code,
		Name:                in.Name,
		Description:         in.Description,
		WipLimit:            in.WipLimit,
		FigcraftDir:         in.FigcraftDir,
		RequireFigcraftOnUI: reqUI,
		RepoURL:             in.RepoURL,
		DefaultBranch:       in.DefaultBranch,
		DefaultDodTemplate:  dodTpl,
		LeaseTTLMinutes:     in.LeaseTTLMinutes,
		CustomLabels:        labels,
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	prdID := uuid.NewString()
	srsID := uuid.NewString()
	ownerEmail := ""
	for _, u := range m.usersByEmail {
		if u.ID == ownerUserID {
			ownerEmail = u.Email
			break
		}
	}
	st := &projectState{
		project:       p,
		nextTaskSeq:   1,
		nextAdrSeq:    1,
		nextEpicSeq:   1,
		nextSprintSeq: 1,
		members: map[string]ProjectMember{
			ownerUserID: {
				ProjectID:  id,
				UserID:     ownerUserID,
				Email:      ownerEmail,
				MemberRole: MemberRoleOwner,
				CreatedAt:  now,
				UpdatedAt:  now,
			},
		},
		syncedCommits: map[string]struct{}{},
		docs: map[string]SpecDocument{
			"prd": {
				ID:             prdID,
				ProjectID:      id,
				DocType:        "PRD",
				Slug:           "prd",
				Title:          "Product Requirements Document — " + in.Name,
				CurrentVersion: 1,
				ContentMd:      "# PRD — " + in.Name + "\n\nDefinisikan masalah, batas MVP, dan metrik keberhasilan proyek di sini.",
				UpdatedAt:      now,
			},
			"srs": {
				ID:             srsID,
				ProjectID:      id,
				DocType:        "SRS",
				Slug:           "srs",
				Title:          "Software Requirements Specification — " + in.Name,
				CurrentVersion: 1,
				ContentMd:      "# SRS — " + in.Name + "\n\nDaftar kebutuhan fungsional atomik (FR-*) dan kriteria Gherkin.",
				UpdatedAt:      now,
			},
		},
		reqs:         map[string]RequirementNode{},
		adrs:         map[string]ADR{},
		mockups:      map[string]MockupArtifact{},
		epics:        map[string]Epic{},
		sprints:      map[string]Sprint{},
		erdEntities:  map[string]ERDEntity{},
		apiContracts: map[string]APIContract{},
		tasks:        map[string]Task{},
		impactByIdem: map[string]ADRAcceptOutcome{},
		audits:       []AgentAuditEntry{},
	}
	m.projects[id] = st
	return m.enrichCountsLocked(st), nil
}

func (m *MemoryRepository) UpdateProjectSettings(_ context.Context, projectID string, in UpdateProjectSettingsInput) (Project, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return Project{}, fault.New(fault.Missing, "Project not found")
	}
	if in.UpdateName {
		st.project.Name = in.Name
	}
	if in.UpdateDescription {
		st.project.Description = in.Description
	}
	if in.UpdateWipLimit {
		st.project.WipLimit = in.WipLimit
	}
	if in.UpdateFigcraftDir {
		st.project.FigcraftDir = in.FigcraftDir
	}
	if in.UpdateRequireFigcraftOnUI {
		st.project.RequireFigcraftOnUI = in.RequireFigcraftOnUI
	}
	if in.UpdateRepoURL {
		st.project.RepoURL = in.RepoURL
	}
	if in.UpdateDefaultBranch {
		st.project.DefaultBranch = in.DefaultBranch
	}
	if in.UpdateDefaultDodTemplate {
		dod := append([]string{}, in.DefaultDodTemplate...)
		if dod == nil {
			dod = []string{}
		}
		st.project.DefaultDodTemplate = dod
	}
	if in.UpdateLeaseTTLMinutes {
		st.project.LeaseTTLMinutes = in.LeaseTTLMinutes
	}
	if in.UpdateCustomLabels {
		lbl := append([]string{}, in.CustomLabels...)
		if lbl == nil {
			lbl = []string{}
		}
		st.project.CustomLabels = lbl
	}
	st.project.UpdatedAt = time.Now().UTC()
	m.appendAuditLocked(st, in.APIKeyPrefix, in.ActorLabel, "project.updateSettings", st.project.Code, "UPDATED", "Updated per-project settings")
	return m.enrichCountsLocked(st), nil
}

func (m *MemoryRepository) GetWorkbench(_ context.Context, userID string, projectID string) (ProjectWorkbench, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return ProjectWorkbench{}, fault.New(fault.Missing, "Project not found")
	}
	member, isMember := st.members[userID]
	if !isMember {
		return ProjectWorkbench{}, fault.New(fault.Missing, "Project not found")
	}
	wb := m.snapshotLocked(st)
	wb.ViewerRole = member.MemberRole
	return wb, nil
}

func (m *MemoryRepository) GetWorkbenchForProject(_ context.Context, projectID string) (ProjectWorkbench, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return ProjectWorkbench{}, fault.New(fault.Missing, "Project not found")
	}
	return m.snapshotLocked(st), nil
}

func (m *MemoryRepository) UpsertDocument(_ context.Context, projectID string, in UpsertDocInput) (SpecDocument, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return SpecDocument{}, fault.New(fault.Missing, "Project not found")
	}
	now := time.Now().UTC()
	existing, exists := st.docs[in.Slug]
	if exists {
		if in.ExpectedVersion > 0 && existing.CurrentVersion != in.ExpectedVersion {
			return SpecDocument{}, fault.New(fault.Duplicate, fmt.Sprintf("Version conflict: server is at v%d", existing.CurrentVersion))
		}
		existing.Title = in.Title
		existing.DocType = in.DocType
		existing.ContentMd = in.ContentMd
		existing.CurrentVersion++
		existing.UpdatedAt = now
		st.docs[in.Slug] = existing
		m.appendAuditLocked(st, "", in.ActorLabel, "spec.upsertDoc", in.Slug, "OK", in.ChangeSummary)
		return existing, nil
	}
	doc := SpecDocument{
		ID:             uuid.NewString(),
		ProjectID:      projectID,
		DocType:        in.DocType,
		Slug:           in.Slug,
		Title:          in.Title,
		CurrentVersion: 1,
		ContentMd:      in.ContentMd,
		UpdatedAt:      now,
	}
	st.docs[in.Slug] = doc
	m.appendAuditLocked(st, "", in.ActorLabel, "spec.upsertDoc", in.Slug, "CREATED", in.ChangeSummary)
	return doc, nil
}

func (m *MemoryRepository) UpsertRequirement(_ context.Context, projectID string, in UpsertRequirementInput) (RequirementNode, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return RequirementNode{}, fault.New(fault.Missing, "Project not found")
	}
	now := time.Now().UTC()
	existing, exists := st.reqs[in.Code]
	if exists {
		existing.Title = in.Title
		existing.Priority = in.Priority
		existing.InvariantsMd = in.InvariantsMd
		existing.GherkinAc = in.GherkinAc
		existing.Version++
		existing.UpdatedAt = now
		st.reqs[in.Code] = existing
		for id, task := range st.tasks {
			if slices.Contains(task.FrCodes, in.Code) && task.Status == "DONE" && task.DriftStatus == "CLEAN" {
				task.DriftStatus = "SPEC_UPDATED"
				st.tasks[id] = task
			}
		}
		return existing, nil
	}
	req := RequirementNode{
		ID:           uuid.NewString(),
		ProjectID:    projectID,
		Code:         in.Code,
		Title:        in.Title,
		Priority:     in.Priority,
		Status:       "ACTIVE",
		InvariantsMd: in.InvariantsMd,
		GherkinAc:    in.GherkinAc,
		Version:      1,
		UpdatedAt:    now,
	}
	st.reqs[in.Code] = req
	return req, nil
}

func (m *MemoryRepository) UpsertMockup(_ context.Context, projectID string, in UpsertMockupInput) (MockupArtifact, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return MockupArtifact{}, fault.New(fault.Missing, "Project not found")
	}
	now := time.Now().UTC()
	uri := ""
	if in.FigcraftNodeID != "" {
		uri = "figcraft://node/" + in.FigcraftNodeID
	}
	existing, exists := st.mockups[in.Code]
	if exists {
		existing.Title = in.Title
		existing.AssetKind = in.AssetKind
		existing.FigcraftPath = in.FigcraftPath
		existing.FigcraftPage = in.FigcraftPage
		existing.FigcraftNodeID = in.FigcraftNodeID
		existing.FigcraftURI = uri
		existing.ExternalURL = in.ExternalURL
		existing.UIStateContract = in.UIStateContract
		existing.Version++
		existing.UpdatedAt = now
		st.mockups[in.Code] = existing
		for id, task := range st.tasks {
			if slices.Contains(task.MockupCodes, in.Code) && task.Status == "IN_PROGRESS" {
				task.DriftStatus = "MOCKUP_UPDATED"
				st.tasks[id] = task
			}
		}
		return existing, nil
	}
	mock := MockupArtifact{
		ID:              uuid.NewString(),
		ProjectID:       projectID,
		Code:            in.Code,
		Title:           in.Title,
		AssetKind:       in.AssetKind,
		FigcraftPath:    in.FigcraftPath,
		FigcraftPage:    in.FigcraftPage,
		FigcraftNodeID:  in.FigcraftNodeID,
		FigcraftURI:     uri,
		ExternalURL:     in.ExternalURL,
		UIStateContract: in.UIStateContract,
		Version:         1,
		UpdatedAt:       now,
	}
	st.mockups[in.Code] = mock
	return mock, nil
}

func (m *MemoryRepository) CreateADR(_ context.Context, projectID string, in CreateADRInput) (ADR, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return ADR{}, fault.New(fault.Missing, "Project not found")
	}
	if in.SupersedesAdrID != "" {
		old, found := st.adrs[in.SupersedesAdrID]
		if !found {
			return ADR{}, fault.New(fault.Missing, "Target superseded ADR not found")
		}
		if old.Status != "ACCEPTED" {
			return ADR{}, fault.New(fault.Duplicate, "Only an ACCEPTED ADR can be superseded")
		}
	}
	code := fmt.Sprintf("ADR-%03d", st.nextAdrSeq)
	st.nextAdrSeq++
	now := time.Now().UTC()
	id := uuid.NewString()
	adr := ADR{
		ID:                id,
		ProjectID:         projectID,
		Code:              code,
		Title:             in.Title,
		Status:            in.Status,
		Version:           1,
		SupersedesAdrID:   in.SupersedesAdrID,
		ContextMd:         in.ContextMd,
		OptionsConsidered: in.OptionsConsidered,
		DecisionMd:        in.DecisionMd,
		ConsequencesMd:    in.ConsequencesMd,
		UpdatedAt:         now,
	}
	st.adrs[id] = adr
	return adr, nil
}

func (m *MemoryRepository) AcceptADRAndApplyImpact(_ context.Context, projectID string, adrID string, _ string, idempotencyKey string, actorLabel string, apiKeyPrefix string) (ADRAcceptOutcome, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return ADRAcceptOutcome{}, fault.New(fault.Missing, "Project not found")
	}
	if idempotencyKey != "" {
		if replayed, found := st.impactByIdem[idempotencyKey]; found {
			return replayed, nil
		}
	}
	adr, found := st.adrs[adrID]
	if !found {
		for _, candidate := range st.adrs {
			if candidate.Code == adrID {
				adr = candidate
				found = true
				break
			}
		}
	}
	if !found {
		return ADRAcceptOutcome{}, fault.New(fault.Missing, "ADR not found")
	}
	if adr.Status == "ACCEPTED" || adr.Status == "SUPERSEDED" {
		return ADRAcceptOutcome{}, fault.New(fault.Duplicate, "ADR is already finalized")
	}
	now := time.Now().UTC()
	outcome := ADRAcceptOutcome{
		SpawnedTaskCodes: []string{},
		BlockedTaskCodes: []string{},
	}
	if adr.SupersedesAdrID != "" {
		oldADR, exists := st.adrs[adr.SupersedesAdrID]
		if !exists {
			return ADRAcceptOutcome{}, fault.New(fault.Missing, "Superseded ADR not found")
		}
		if oldADR.Status != "ACCEPTED" {
			return ADRAcceptOutcome{}, fault.New(fault.Duplicate, "Old ADR is already superseded or inactive")
		}
		preview := computeImpactPreview(adr, oldADR, m.sortedTasksLocked(st))
		outcome.Impact = preview
		outcome.SupersededADRCode = oldADR.Code
		oldADR.Status = "SUPERSEDED"
		oldADR.SupersededByAdrID = adr.ID
		oldADR.Version++
		oldADR.UpdatedAt = now
		st.adrs[oldADR.ID] = oldADR

		for _, existingTask := range m.sortedTasksLocked(st) {
			if !slices.Contains(existingTask.AdrCodes, oldADR.Code) {
				continue
			}
			switch existingTask.Status {
			case "DONE", "IN_REVIEW":
				existingTask.DriftStatus = "ADR_OUTDATED"
				existingTask.Version++
				existingTask.UpdatedAt = now
				st.tasks[existingTask.ID] = existingTask

				refCode := fmt.Sprintf("TASK-%d", st.nextTaskSeq)
				st.nextTaskSeq++
				newAdrs := replaceCode(existingTask.AdrCodes, oldADR.Code, adr.Code)
				refID := uuid.NewString()
				refactorTask := Task{
					ID:        refID,
					ProjectID: projectID,
					Code:      refCode,
					TaskType:  "REFACTOR",
					Title:     fmt.Sprintf("Refactor %s: migrasi %s ke %s (%s)", existingTask.Code, oldADR.Code, adr.Code, adr.Title),
					DescriptionMd: fmt.Sprintf(
						"Tiket REFACTOR otomatis akibat perubahan keputusan arsitektur.\n- Keputusan Lama (%s — SUPERSEDED): %s\n- Keputusan Baru (%s — ACCEPTED): %s\n- Sumber Tiket Terdampak: %s (%s)",
						oldADR.Code, oldADR.Title, adr.Code, adr.DecisionMd, existingTask.Code, existingTask.Title,
					),
					AcceptanceCriteriaMd: fmt.Sprintf("Given kode dari %s sebelumnya mematuhi %s\nWhen direfactor mengikuti %s\nThen seluruh file terdampak bebas dari pola %s dan lulus verifikasi tes.", existingTask.Code, oldADR.Code, adr.Code, oldADR.Code),
					Status:               "BACKLOG",
					Priority:             "P0",
					DriftStatus:          "CLEAN",
					Version:              1,
					FrCodes:              append([]string{}, existingTask.FrCodes...),
					AdrCodes:             newAdrs,
					MockupCodes:          append([]string{}, existingTask.MockupCodes...),
					Labels:               []string{},
					TouchedFiles:         append([]string{}, existingTask.TouchedFiles...),
					UpdatedAt:            now,
				}
				st.tasks[refID] = refactorTask
				outcome.SpawnedTaskCodes = append(outcome.SpawnedTaskCodes, refCode)
			case "IN_PROGRESS":
				existingTask.Status = "BLOCKED"
				existingTask.DriftStatus = "ADR_OUTDATED"
				existingTask.BlockedReason = fmt.Sprintf("BLOCKED_BY_ADR_SUPERSESSION: %s digantikan oleh %s", oldADR.Code, adr.Code)
				existingTask.ClaimedByAgent = ""
				existingTask.LeaseExpiresAt = nil
				existingTask.Version++
				existingTask.UpdatedAt = now
				st.tasks[existingTask.ID] = existingTask
				outcome.BlockedTaskCodes = append(outcome.BlockedTaskCodes, existingTask.Code)
			case "BACKLOG", "READY":
				existingTask.AdrCodes = replaceCode(existingTask.AdrCodes, oldADR.Code, adr.Code)
				existingTask.DriftStatus = "SPEC_UPDATED"
				existingTask.Version++
				existingTask.UpdatedAt = now
				st.tasks[existingTask.ID] = existingTask
			}
		}
	}
	adr.Status = "ACCEPTED"
	adr.Version++
	adr.UpdatedAt = now
	st.adrs[adr.ID] = adr
	outcome.ADR = adr
	if idempotencyKey != "" {
		st.impactByIdem[idempotencyKey] = outcome
	}
	summary := fmt.Sprintf("Accepted %s (spawned %d REFACTOR tasks, blocked %d WIP tasks)", adr.Code, len(outcome.SpawnedTaskCodes), len(outcome.BlockedTaskCodes))
	m.appendAuditLocked(st, apiKeyPrefix, actorLabel, "adr.accept", adr.Code, "ACCEPTED", summary)
	return outcome, nil
}

func (m *MemoryRepository) CreateTask(_ context.Context, projectID string, in CreateTaskInput, actorLabel string, apiKeyPrefix string) (Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return Task{}, fault.New(fault.Missing, "Project not found")
	}
	code := fmt.Sprintf("TASK-%d", st.nextTaskSeq)
	st.nextTaskSeq++
	now := time.Now().UTC()
	id := uuid.NewString()
	task := Task{
		ID:                   id,
		ProjectID:            projectID,
		Code:                 code,
		TaskType:             in.TaskType,
		Title:                in.Title,
		DescriptionMd:        in.DescriptionMd,
		AcceptanceCriteriaMd: in.AcceptanceCriteriaMd,
		Status:               in.Status,
		Priority:             in.Priority,
		DriftStatus:          "CLEAN",
		Version:              1,
		AssigneeUserID:       in.AssigneeUserID,
		AssigneeLabel:        in.AssigneeLabel,
		EpicCode:             in.EpicCode,
		SprintCode:           in.SprintCode,
		StoryPoints:          in.StoryPoints,
		DependsOnCodes:       dedupStrings(in.DependsOnCodes),
		ErdCodes:             dedupStrings(in.ErdCodes),
		ApiCodes:             dedupStrings(in.ApiCodes),
		DodChecklist:         cloneChecklist(in.DodChecklist),
		FrCodes:              dedupStrings(in.FrCodes),
		AdrCodes:             dedupStrings(in.AdrCodes),
		MockupCodes:          dedupStrings(in.MockupCodes),
		Labels:               dedupStrings(in.Labels),
		TouchedFiles:         []string{},
		UpdatedAt:            now,
	}
	st.tasks[id] = task
	m.appendAuditLocked(st, apiKeyPrefix, actorLabel, "task.create", code, in.Status, in.Title)
	return task, nil
}

func (m *MemoryRepository) ClaimTaskLease(_ context.Context, projectID string, taskCodeOrID string, agentLabel string, _ string, apiKeyPrefix string, leaseUntil time.Time) (Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return Task{}, fault.New(fault.Missing, "Project not found")
	}
	task, found := findTaskLocked(st, taskCodeOrID)
	if !found {
		return Task{}, fault.New(fault.Missing, "Task not found")
	}
	now := time.Now().UTC()
	if task.Status == "BLOCKED" {
		return Task{}, fault.New(fault.Duplicate, "Task is BLOCKED: "+task.BlockedReason)
	}
	if task.Status == "DONE" || task.Status == "CANCELLED" {
		return Task{}, fault.New(fault.Duplicate, "Task is already completed")
	}
	if task.LeaseExpiresAt != nil && task.LeaseExpiresAt.After(now) && task.ClaimedByAgent != "" && task.ClaimedByAgent != agentLabel {
		return Task{}, fault.New(fault.Duplicate, fmt.Sprintf("Task lease active by %s until %s", task.ClaimedByAgent, task.LeaseExpiresAt.Format(time.RFC3339)))
	}
	exp := leaseUntil.UTC()
	task.Status = "IN_PROGRESS"
	task.ClaimedByAgent = agentLabel
	task.LeaseExpiresAt = &exp
	if task.StartedAt == nil {
		task.StartedAt = &now
	}
	task.Version++
	task.UpdatedAt = now
	st.tasks[task.ID] = task
	m.appendAuditLocked(st, apiKeyPrefix, agentLabel, "claim_and_get_task_capsule", task.Code, "IN_PROGRESS", "Claimed 30m agent execution lease")
	return task, nil
}

func (m *MemoryRepository) TransitionTask(_ context.Context, projectID string, taskCodeOrID string, in TransitionTaskInput) (Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return Task{}, fault.New(fault.Missing, "Project not found")
	}
	task, found := findTaskLocked(st, taskCodeOrID)
	if !found {
		return Task{}, fault.New(fault.Missing, "Task not found")
	}
	if task.Status == "BLOCKED" && (in.Status == "IN_REVIEW" || in.Status == "DONE") {
		return Task{}, fault.New(fault.Duplicate, "Task is BLOCKED by upstream ADR change: "+task.BlockedReason)
	}
	if in.ExpectedVersion > 0 && task.Version != in.ExpectedVersion {
		return Task{}, fault.New(fault.Duplicate, fmt.Sprintf("Version conflict: task is at v%d", task.Version))
	}
	for _, code := range in.CompliedAdrCodes {
		for _, adr := range st.adrs {
			if adr.Code == code && adr.Status != "ACCEPTED" {
				return Task{}, fault.New(fault.Invalid, fmt.Sprintf("Receipt cites non-active ADR %s (%s)", adr.Code, adr.Status))
			}
		}
	}
	now := time.Now().UTC()
	task.Status = in.Status
	if in.Status == "BLOCKED" {
		task.BlockedReason = in.BlockedReason
	} else {
		task.BlockedReason = ""
	}
	if len(in.TouchedFiles) > 0 {
		task.TouchedFiles = dedupStrings(in.TouchedFiles)
	}
	if len(in.CompliedAdrCodes) > 0 {
		task.AdrCodes = dedupStrings(append(task.AdrCodes, in.CompliedAdrCodes...))
	}
	if in.VerificationSummary != "" {
		task.VerificationSummary = in.VerificationSummary
	}
	if in.GitCommitSha != "" {
		task.GitCommitSha = in.GitCommitSha
	}
	if in.ClearAssignee {
		task.AssigneeUserID = ""
		task.AssigneeLabel = ""
	} else {
		if in.AssigneeUserID != "" {
			task.AssigneeUserID = in.AssigneeUserID
		}
		if in.AssigneeLabel != "" {
			task.AssigneeLabel = in.AssigneeLabel
		}
	}
	if in.UpdateEpicCode {
		task.EpicCode = in.EpicCode
	}
	if in.UpdateSprintCode {
		task.SprintCode = in.SprintCode
	}
	if in.UpdateStoryPoints {
		task.StoryPoints = in.StoryPoints
	}
	if in.UpdateDependsOn {
		task.DependsOnCodes = dedupStrings(in.DependsOnCodes)
	}
	if in.UpdateErdCodes {
		task.ErdCodes = dedupStrings(in.ErdCodes)
	}
	if in.UpdateApiCodes {
		task.ApiCodes = dedupStrings(in.ApiCodes)
	}
	if in.UpdateDodChecklist {
		task.DodChecklist = cloneChecklist(in.DodChecklist)
	}
	if in.UpdateTitle {
		task.Title = in.Title
	}
	if in.UpdateDescriptionMd {
		task.DescriptionMd = in.DescriptionMd
	}
	if in.UpdateAcceptanceCriteriaMd {
		task.AcceptanceCriteriaMd = in.AcceptanceCriteriaMd
	}
	if in.UpdateLabels {
		task.Labels = dedupStrings(in.Labels)
	}
	if in.Status == "IN_PROGRESS" && task.StartedAt == nil {
		task.StartedAt = &now
	}
	if in.Status == "DONE" {
		if task.StartedAt == nil {
			task.StartedAt = &now
		}
		task.CompletedAt = &now
	}
	if in.Status == "DONE" || in.Status == "IN_REVIEW" || in.Status == "READY" {
		task.LeaseExpiresAt = nil
		if in.Status == "READY" {
			task.ClaimedByAgent = ""
		}
		if in.Status == "DONE" {
			task.DriftStatus = "CLEAN"
		}
	}
	task.Version++
	task.UpdatedAt = now
	st.tasks[task.ID] = task
	m.appendAuditLocked(st, in.APIKeyPrefix, in.ActorLabel, "update_task_progress", task.Code, in.Status, in.VerificationSummary)
	return task, nil
}

func (m *MemoryRepository) CreateAPIKey(_ context.Context, projectID string, _ string, name string, prefix string, secretHash string, scopes []string, expiresAt *time.Time) (APIKeyView, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return APIKeyView{}, fault.New(fault.Missing, "Project not found")
	}
	now := time.Now().UTC()
	view := APIKeyView{
		ID:        uuid.NewString(),
		ProjectID: projectID,
		Name:      name,
		KeyPrefix: prefix,
		Scopes:    append([]string{}, scopes...),
		ExpiresAt: expiresAt,
		CreatedAt: now,
	}
	m.apiKeys[prefix] = StoredAPIKey{View: view, SecretHash: secretHash}
	m.appendAuditLocked(st, prefix, "owner", "apikey.create", prefix, "CREATED", name)
	return view, nil
}

func (m *MemoryRepository) RevokeAPIKey(_ context.Context, projectID string, keyID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return fault.New(fault.Missing, "Project not found")
	}
	now := time.Now().UTC()
	for prefix, item := range m.apiKeys {
		if item.View.ProjectID == projectID && item.View.ID == keyID {
			if item.View.RevokedAt == nil {
				item.View.RevokedAt = &now
				m.apiKeys[prefix] = item
				m.appendAuditLocked(st, prefix, "owner", "apikey.revoke", prefix, "REVOKED", item.View.Name)
			}
			return nil
		}
	}
	return fault.New(fault.Missing, "API key not found")
}

func (m *MemoryRepository) FindAPIKeyByPrefix(_ context.Context, prefix string) (*StoredAPIKey, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, ok := m.apiKeys[prefix]
	if !ok {
		return nil, fault.New(fault.Unauthorized, "Invalid or revoked MCP API key")
	}
	copied := item
	return &copied, nil
}

func (m *MemoryRepository) TouchAPIKeyUsage(_ context.Context, keyID string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for prefix, item := range m.apiKeys {
		if item.View.ID == keyID {
			ts := now.UTC()
			item.View.LastUsedAt = &ts
			m.apiKeys[prefix] = item
			break
		}
	}
	return nil
}

func (m *MemoryRepository) AppendAudit(_ context.Context, entry AgentAuditEntry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[entry.ProjectID]
	if !ok {
		return nil
	}
	m.appendAuditLocked(st, entry.APIKeyPrefix, entry.ActorLabel, entry.ActionOrTool, entry.EntityCode, entry.OutcomeStatus, entry.Summary)
	return nil
}

func (m *MemoryRepository) GetMemberRole(_ context.Context, projectID string, userID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return "", fault.New(fault.Missing, "Project not found")
	}
	member, found := st.members[userID]
	if !found {
		return "", fault.New(fault.Missing, "Project not found")
	}
	return member.MemberRole, nil
}

func (m *MemoryRepository) AddProjectMember(_ context.Context, projectID string, email string, memberRole string) (ProjectMember, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return ProjectMember{}, fault.New(fault.Missing, "Project not found")
	}
	cleanEmail := strings.ToLower(strings.TrimSpace(email))
	u, found := m.usersByEmail[cleanEmail]
	if !found {
		return ProjectMember{}, fault.New(fault.Missing, "User account not found for email: "+cleanEmail)
	}
	now := time.Now().UTC()
	if existing, exists := st.members[u.ID]; exists {
		if existing.MemberRole == MemberRoleOwner && memberRole != MemberRoleOwner {
			return ProjectMember{}, fault.New(fault.Invalid, "Cannot demote project OWNER")
		}
		existing.MemberRole = memberRole
		existing.UpdatedAt = now
		st.members[u.ID] = existing
		return existing, nil
	}
	member := ProjectMember{
		ProjectID:  projectID,
		UserID:     u.ID,
		Email:      u.Email,
		MemberRole: memberRole,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	st.members[u.ID] = member
	m.appendAuditLocked(st, "", "owner", "member.add", u.Email, memberRole, "Added member "+u.Email)
	return member, nil
}

func (m *MemoryRepository) RemoveProjectMember(_ context.Context, projectID string, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return fault.New(fault.Missing, "Project not found")
	}
	target, exists := st.members[userID]
	if !exists {
		return fault.New(fault.Missing, "Project member not found")
	}
	if target.MemberRole == MemberRoleOwner {
		owners := 0
		for _, mem := range st.members {
			if mem.MemberRole == MemberRoleOwner {
				owners++
			}
		}
		if owners <= 1 {
			return fault.New(fault.Duplicate, "Cannot remove the last OWNER of the project")
		}
	}
	delete(st.members, userID)
	m.appendAuditLocked(st, "", "owner", "member.remove", target.Email, "REMOVED", "Removed member")
	return nil
}

func (m *MemoryRepository) SyncGitCommits(_ context.Context, projectID string, commits []GitCommitInput, actorLabel string, apiKeyPrefix string) (GitSyncResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return GitSyncResult{}, fault.New(fault.Missing, "Project not found")
	}
	res := GitSyncResult{
		MatchedTaskCodes:    []string{},
		ADRComplianceAlerts: []GitADRAlert{},
		UpdatedTasks:        []Task{},
	}
	matchedSet := map[string]struct{}{}
	updatedByID := map[string]Task{}
	now := time.Now().UTC()

	for _, c := range commits {
		sha := strings.ToLower(strings.TrimSpace(c.SHA))
		if _, seen := st.syncedCommits[sha]; seen {
			res.SkippedDuplicates++
			continue
		}
		st.syncedCommits[sha] = struct{}{}
		res.SyncedCommits++
		cleanFiles := dedupStrings(c.ChangedFiles)
		matches := taskCodeMentionPattern.FindAllString(c.Message, -1)
		for _, rawCode := range matches {
			code := strings.ToUpper(rawCode)
			task, found := findTaskLocked(st, code)
			if !found {
				continue
			}
			matchedSet[task.Code] = struct{}{}
			if task.Status == "BLOCKED" {
				res.ADRComplianceAlerts = append(res.ADRComplianceAlerts, GitADRAlert{
					TaskCode:     task.Code,
					CommitSHA:    sha,
					ADRCode:      strings.Join(task.AdrCodes, ","),
					MatchedFiles: cleanFiles,
					Message:      "Commit references BLOCKED task: " + task.BlockedReason,
				})
				continue
			}
			task.GitCommitSha = sha
			if len(cleanFiles) > 0 {
				task.TouchedFiles = dedupStrings(append(task.TouchedFiles, cleanFiles...))
			}
			if task.AssigneeLabel == "" && strings.TrimSpace(c.Author) != "" {
				task.AssigneeLabel = strings.TrimSpace(c.Author)
			}
			task.Version++
			task.UpdatedAt = now
			st.tasks[task.ID] = task
			updatedByID[task.ID] = task
		}
		for _, task := range st.tasks {
			if len(cleanFiles) == 0 || (task.Status != "DONE" && task.Status != "IN_REVIEW") {
				continue
			}
			if task.DriftStatus != "ADR_OUTDATED" && !hasSupersededADR(st.adrs, task.AdrCodes) {
				continue
			}
			overlap := intersectStrings(task.TouchedFiles, cleanFiles)
			if len(overlap) > 0 {
				res.ADRComplianceAlerts = append(res.ADRComplianceAlerts, GitADRAlert{
					TaskCode:     task.Code,
					CommitSHA:    sha,
					ADRCode:      firstSupersededADR(st.adrs, task.AdrCodes),
					MatchedFiles: overlap,
					Message:      fmt.Sprintf("Commit %s touches files from outdated task %s", sha[:min(7, len(sha))], task.Code),
				})
			}
		}
	}
	for code := range matchedSet {
		res.MatchedTaskCodes = append(res.MatchedTaskCodes, code)
	}
	sort.Strings(res.MatchedTaskCodes)
	for _, t := range updatedByID {
		res.UpdatedTasks = append(res.UpdatedTasks, t)
	}
	sort.Slice(res.UpdatedTasks, func(i, j int) bool { return res.UpdatedTasks[i].Code < res.UpdatedTasks[j].Code })
	m.appendAuditLocked(st, apiKeyPrefix, actorLabel, "sync_git_commits", fmt.Sprintf("%d commits", res.SyncedCommits), "SYNCED", fmt.Sprintf("matched %d tasks, %d alerts", len(res.MatchedTaskCodes), len(res.ADRComplianceAlerts)))
	return res, nil
}

func (m *MemoryRepository) appendAuditLocked(st *projectState, prefix string, actor string, action string, entity string, outcome string, summary string) {
	m.auditSeq++
	entry := AgentAuditEntry{
		ID:            m.auditSeq,
		ProjectID:     st.project.ID,
		APIKeyPrefix:  prefix,
		ActorLabel:    actor,
		ActionOrTool:  action,
		EntityCode:    entity,
		OutcomeStatus: outcome,
		Summary:       summary,
		CreatedAt:     time.Now().UTC(),
	}
	st.audits = append([]AgentAuditEntry{entry}, st.audits...)
	if len(st.audits) > 50 {
		st.audits = st.audits[:50]
	}
}

func (m *MemoryRepository) enrichCountsLocked(st *projectState) Project {
	p := st.project
	p.TaskCount = len(st.tasks)
	active := 0
	for _, a := range st.adrs {
		if a.Status == "ACCEPTED" {
			active++
		}
	}
	drift := 0
	for _, t := range st.tasks {
		if t.DriftStatus != "CLEAN" || t.Status == "BLOCKED" {
			drift++
		}
	}
	p.ActiveADRs = active
	p.DriftCount = drift
	return p
}

func (m *MemoryRepository) sortedTasksLocked(st *projectState) []Task {
	tasks := make([]Task, 0, len(st.tasks))
	for _, t := range st.tasks {
		tasks = append(tasks, t)
	}
	sort.Slice(tasks, func(i, j int) bool { return tasks[i].Code < tasks[j].Code })
	return tasks
}

func (m *MemoryRepository) snapshotLocked(st *projectState) ProjectWorkbench {
	docs := make([]SpecDocument, 0, len(st.docs))
	for _, d := range st.docs {
		docs = append(docs, d)
	}
	sort.Slice(docs, func(i, j int) bool { return docs[i].Slug < docs[j].Slug })

	reqs := make([]RequirementNode, 0, len(st.reqs))
	for _, r := range st.reqs {
		reqs = append(reqs, r)
	}
	sort.Slice(reqs, func(i, j int) bool { return reqs[i].Code < reqs[j].Code })

	adrs := make([]ADR, 0, len(st.adrs))
	for _, a := range st.adrs {
		adrs = append(adrs, a)
	}
	sort.Slice(adrs, func(i, j int) bool { return adrs[i].Code > adrs[j].Code })

	mockups := make([]MockupArtifact, 0, len(st.mockups))
	for _, mk := range st.mockups {
		mockups = append(mockups, mk)
	}
	sort.Slice(mockups, func(i, j int) bool { return mockups[i].Code < mockups[j].Code })

	keys := []APIKeyView{}
	for _, k := range m.apiKeys {
		if k.View.ProjectID == st.project.ID {
			keys = append(keys, k.View)
		}
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i].CreatedAt.After(keys[j].CreatedAt) })

	members := make([]ProjectMember, 0, len(st.members))
	for _, mem := range st.members {
		members = append(members, mem)
	}
	sort.Slice(members, func(i, j int) bool {
		if members[i].MemberRole != members[j].MemberRole {
			return memberRoleRank(members[i].MemberRole) < memberRoleRank(members[j].MemberRole)
		}
		return members[i].Email < members[j].Email
	})

	epics := make([]Epic, 0, len(st.epics))
	for _, ep := range st.epics {
		epics = append(epics, ep)
	}
	sort.Slice(epics, func(i, j int) bool { return epics[i].Code < epics[j].Code })

	sprints := make([]Sprint, 0, len(st.sprints))
	for _, sp := range st.sprints {
		sprints = append(sprints, sp)
	}
	sort.Slice(sprints, func(i, j int) bool { return sprints[i].Code < sprints[j].Code })

	erds := make([]ERDEntity, 0, len(st.erdEntities))
	for _, er := range st.erdEntities {
		erds = append(erds, er)
	}
	sort.Slice(erds, func(i, j int) bool { return erds[i].Code < erds[j].Code })

	apis := make([]APIContract, 0, len(st.apiContracts))
	for _, ap := range st.apiContracts {
		apis = append(apis, ap)
	}
	sort.Slice(apis, func(i, j int) bool { return apis[i].Code < apis[j].Code })

	wb := ProjectWorkbench{
		Project:      m.enrichCountsLocked(st),
		Members:      members,
		Documents:    docs,
		Requirements: reqs,
		ADRs:         adrs,
		Mockups:      mockups,
		Epics:        epics,
		Sprints:      sprints,
		ERDEntities:  erds,
		APIContracts: apis,
		Tasks:        m.sortedTasksLocked(st),
		APIKeys:      keys,
		AuditLogs:    append([]AgentAuditEntry{}, st.audits...),
	}
	wb.Metrics = computeSprintMetrics(wb)
	wb.RTM = computeRTM(wb)
	return wb
}

func cloneChecklist(items []ChecklistItem) []ChecklistItem {
	if len(items) == 0 {
		return []ChecklistItem{}
	}
	out := make([]ChecklistItem, len(items))
	copy(out, items)
	return out
}

func (m *MemoryRepository) UpsertEpic(_ context.Context, projectID string, in UpsertEpicInput) (Epic, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return Epic{}, fault.New(fault.Missing, "Project not found")
	}
	now := time.Now().UTC()
	code := strings.ToUpper(strings.TrimSpace(in.Code))
	if code != "" {
		if existing, found := st.epics[code]; found {
			existing.Title = in.Title
			existing.DescriptionMd = in.DescriptionMd
			existing.Status = in.Status
			existing.Priority = in.Priority
			existing.UpdatedAt = now
			st.epics[code] = existing
			return existing, nil
		}
	} else {
		code = fmt.Sprintf("EPIC-%d", st.nextEpicSeq)
		st.nextEpicSeq++
	}
	ep := Epic{
		ID:            uuid.NewString(),
		ProjectID:     projectID,
		Code:          code,
		Title:         in.Title,
		DescriptionMd: in.DescriptionMd,
		Status:        in.Status,
		Priority:      in.Priority,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	st.epics[code] = ep
	m.appendAuditLocked(st, "", "scrum", "epic.upsert", code, in.Status, in.Title)
	return ep, nil
}

func (m *MemoryRepository) UpsertSprint(_ context.Context, projectID string, in UpsertSprintInput) (Sprint, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return Sprint{}, fault.New(fault.Missing, "Project not found")
	}
	now := time.Now().UTC()
	code := strings.ToUpper(strings.TrimSpace(in.Code))
	if in.Status == "ACTIVE" {
		for _, other := range st.sprints {
			if other.Status == "ACTIVE" && other.Code != code {
				return Sprint{}, fault.New(fault.Duplicate, fmt.Sprintf("Another sprint (%s) is already ACTIVE", other.Code))
			}
		}
	}
	if code != "" {
		if existing, found := st.sprints[code]; found {
			existing.Name = in.Name
			existing.GoalMd = in.GoalMd
			existing.Status = in.Status
			existing.StartDate = in.StartDate
			existing.EndDate = in.EndDate
			existing.CapacityPoints = in.CapacityPoints
			existing.RetroSummaryMd = in.RetroSummaryMd
			existing.RetroActions = dedupStrings(in.RetroActions)
			existing.UpdatedAt = now
			st.sprints[code] = existing
			return existing, nil
		}
	} else {
		code = fmt.Sprintf("SPRINT-%d", st.nextSprintSeq)
		st.nextSprintSeq++
	}
	sp := Sprint{
		ID:             uuid.NewString(),
		ProjectID:      projectID,
		Code:           code,
		Name:           in.Name,
		GoalMd:         in.GoalMd,
		Status:         in.Status,
		StartDate:      in.StartDate,
		EndDate:        in.EndDate,
		CapacityPoints: in.CapacityPoints,
		RetroSummaryMd: in.RetroSummaryMd,
		RetroActions:   dedupStrings(in.RetroActions),
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	st.sprints[code] = sp
	m.appendAuditLocked(st, "", "scrum", "sprint.upsert", code, in.Status, in.Name)
	return sp, nil
}

func (m *MemoryRepository) UpsertERDEntity(_ context.Context, projectID string, in UpsertERDEntityInput) (ERDEntity, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return ERDEntity{}, fault.New(fault.Missing, "Project not found")
	}
	now := time.Now().UTC()
	code := strings.ToUpper(strings.TrimSpace(in.Code))
	if existing, found := st.erdEntities[code]; found {
		if erdBreakingChange(existing, in.Columns) {
			for id, task := range st.tasks {
				if slices.Contains(task.ErdCodes, code) && task.Status == "DONE" && task.DriftStatus == "CLEAN" {
					task.DriftStatus = "SPEC_UPDATED"
					task.Version++
					task.UpdatedAt = now
					st.tasks[id] = task
				}
			}
		}
		existing.TableName = in.TableName
		existing.DescriptionMd = in.DescriptionMd
		existing.RLSEnabled = in.RLSEnabled
		existing.Columns = append([]ERDColumn{}, in.Columns...)
		existing.Indexes = append([]ERDIndex{}, in.Indexes...)
		existing.Relations = append([]ERDRelation{}, in.Relations...)
		existing.PosX = in.PosX
		existing.PosY = in.PosY
		existing.Version++
		existing.UpdatedAt = now
		st.erdEntities[code] = existing
		return existing, nil
	}
	entity := ERDEntity{
		ID:            uuid.NewString(),
		ProjectID:     projectID,
		Code:          code,
		TableName:     in.TableName,
		DescriptionMd: in.DescriptionMd,
		RLSEnabled:    in.RLSEnabled,
		Columns:       append([]ERDColumn{}, in.Columns...),
		Indexes:       append([]ERDIndex{}, in.Indexes...),
		Relations:     append([]ERDRelation{}, in.Relations...),
		PosX:          in.PosX,
		PosY:          in.PosY,
		Version:       1,
		UpdatedAt:     now,
	}
	st.erdEntities[code] = entity
	m.appendAuditLocked(st, "", "architect", "erd.upsert", code, "UPSERTED", in.TableName)
	return entity, nil
}

func (m *MemoryRepository) UpsertAPIContract(_ context.Context, projectID string, in UpsertAPIContractInput) (APIContract, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return APIContract{}, fault.New(fault.Missing, "Project not found")
	}
	now := time.Now().UTC()
	code := strings.ToUpper(strings.TrimSpace(in.Code))
	if existing, found := st.apiContracts[code]; found {
		existing.Method = in.Method
		existing.Path = in.Path
		existing.Summary = in.Summary
		existing.AuthPolicy = in.AuthPolicy
		existing.RequestSchemaMd = in.RequestSchemaMd
		existing.ResponseSchemaMd = in.ResponseSchemaMd
		existing.ErrorCodes = append([]int{}, in.ErrorCodes...)
		existing.FrCodes = dedupStrings(in.FrCodes)
		existing.ErdCodes = dedupStrings(in.ErdCodes)
		existing.Version++
		existing.UpdatedAt = now
		st.apiContracts[code] = existing
		return existing, nil
	}
	api := APIContract{
		ID:               uuid.NewString(),
		ProjectID:        projectID,
		Code:             code,
		Method:           in.Method,
		Path:             in.Path,
		Summary:          in.Summary,
		AuthPolicy:       in.AuthPolicy,
		RequestSchemaMd:  in.RequestSchemaMd,
		ResponseSchemaMd: in.ResponseSchemaMd,
		ErrorCodes:       append([]int{}, in.ErrorCodes...),
		FrCodes:          dedupStrings(in.FrCodes),
		ErdCodes:         dedupStrings(in.ErdCodes),
		Version:          1,
		UpdatedAt:        now,
	}
	st.apiContracts[code] = api
	m.appendAuditLocked(st, "", "architect", "api_contract.upsert", code, "UPSERTED", in.Method+" "+in.Path)
	return api, nil
}

func memberRoleRank(role string) int {
	switch role {
	case MemberRoleOwner:
		return 0
	case MemberRoleAdmin:
		return 1
	case MemberRoleMember:
		return 2
	default:
		return 3
	}
}

func intersectStrings(a []string, b []string) []string {
	set := map[string]struct{}{}
	for _, item := range a {
		set[strings.ReplaceAll(item, "\\", "/")] = struct{}{}
	}
	out := []string{}
	for _, item := range b {
		norm := strings.ReplaceAll(item, "\\", "/")
		if _, ok := set[norm]; ok {
			out = append(out, norm)
		}
	}
	return dedupStrings(out)
}

func hasSupersededADR(adrs map[string]ADR, codes []string) bool {
	return firstSupersededADR(adrs, codes) != ""
}

func firstSupersededADR(adrs map[string]ADR, codes []string) string {
	for _, c := range codes {
		for _, a := range adrs {
			if a.Code == c && a.Status == "SUPERSEDED" {
				return a.Code
			}
		}
	}
	return ""
}

func findTaskLocked(st *projectState, codeOrID string) (Task, bool) {
	if t, ok := st.tasks[codeOrID]; ok {
		return t, true
	}
	upper := strings.ToUpper(strings.TrimSpace(codeOrID))
	for _, t := range st.tasks {
		if t.Code == upper {
			return t, true
		}
	}
	return Task{}, false
}
