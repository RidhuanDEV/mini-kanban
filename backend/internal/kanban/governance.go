package kanban

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"minikanban/backend/internal/fault"
)

const (
	PolicyProfileGeneral        = "GENERAL"
	PolicyProfileSoloStrict     = "SOLO_STRICT"
	PolicyProfileStagedApproval = "STAGED_APPROVAL"

	MockupLifecycleActive   = "ACTIVE"
	MockupLifecycleArchived = "ARCHIVED"

	ApprovalKindDocument = "DOCUMENT"
	ApprovalKindMockup   = "MOCKUP"
	ApprovalKindERD      = "ERD"

	ApprovalStatusApproved = "APPROVED"
	ApprovalStatusStale    = "STALE"
	ApprovalStatusRevoked  = "REVOKED"

	BulkModeAtomic  = "ATOMIC"
	BulkModePartial = "PARTIAL"
)

type BatchPolicy struct {
	MaxSp            int      `json:"maxSp"`
	MaxLightTasks    int      `json:"maxLightTasks"`
	MaxHeavyTasks    int      `json:"maxHeavyTasks"`
	HeavySpThreshold int      `json:"heavySpThreshold"`
	LightLabels      []string `json:"lightLabels"`
	RequireEstimate  bool     `json:"requireEstimate"`
}

func DefaultBatchPolicy() BatchPolicy {
	return BatchPolicy{
		MaxSp:            21,
		MaxLightTasks:    4,
		MaxHeavyTasks:    1,
		HeavySpThreshold: 8,
		LightLabels:      []string{"light", "chore"},
		RequireEstimate:  false,
	}
}

func normalizeBatchPolicy(in BatchPolicy, profile string) (BatchPolicy, error) {
	if in.MaxSp == 0 {
		in.MaxSp = 21
	}
	if in.MaxSp < 1 || in.MaxSp > 200 {
		return BatchPolicy{}, fault.New(fault.Invalid, "batchPolicy.maxSp must be between 1 and 200")
	}
	if in.MaxLightTasks == 0 {
		in.MaxLightTasks = 4
	}
	if in.MaxLightTasks < 1 || in.MaxLightTasks > 50 {
		return BatchPolicy{}, fault.New(fault.Invalid, "batchPolicy.maxLightTasks must be between 1 and 50")
	}
	if in.MaxHeavyTasks == 0 {
		in.MaxHeavyTasks = 1
	}
	if in.MaxHeavyTasks < 1 || in.MaxHeavyTasks > 20 {
		return BatchPolicy{}, fault.New(fault.Invalid, "batchPolicy.maxHeavyTasks must be between 1 and 20")
	}
	if in.HeavySpThreshold == 0 {
		in.HeavySpThreshold = 8
	}
	if in.HeavySpThreshold < 1 || in.HeavySpThreshold > 100 {
		return BatchPolicy{}, fault.New(fault.Invalid, "batchPolicy.heavySpThreshold must be between 1 and 100")
	}
	labels, err := sanitizeStringList(in.LightLabels, 20, 40, "batchPolicy.lightLabels")
	if err != nil {
		return BatchPolicy{}, err
	}
	if len(labels) == 0 {
		labels = []string{"light", "chore"}
	}
	in.LightLabels = labels
	if profile == PolicyProfileSoloStrict {
		in.RequireEstimate = true
	}
	return in, nil
}

func validatePolicyProfile(profile string) (string, error) {
	clean := strings.ToUpper(strings.TrimSpace(profile))
	if clean == "" {
		return PolicyProfileGeneral, nil
	}
	if clean != PolicyProfileGeneral && clean != PolicyProfileSoloStrict && clean != PolicyProfileStagedApproval {
		return "", fault.New(fault.Invalid, "policyProfile must be GENERAL, SOLO_STRICT, or STAGED_APPROVAL")
	}
	return clean, nil
}

type ArtifactApproval struct {
	ID              string    `json:"id"`
	ProjectID       string    `json:"projectId"`
	ArtifactKind    string    `json:"artifactKind"`
	ArtifactCode    string    `json:"artifactCode"`
	ApprovedVersion int       `json:"approvedVersion"`
	CurrentVersion  int       `json:"currentVersion"`
	Status          string    `json:"status"`
	ApproverUserID  string    `json:"approverUserId"`
	ApproverLabel   string    `json:"approverLabel"`
	Note            string    `json:"note"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

type ApproveArtifactInput struct {
	ArtifactKind    string
	ArtifactCode    string
	ExpectedVersion int
	Note            string
	ApproverUserID  string
	ApproverLabel   string
}

type DesignMigrationConflict struct {
	EntityType string `json:"entityType"`
	EntityCode string `json:"entityCode"`
	Code       string `json:"code"`
	Reason     string `json:"reason"`
}

type MigrateDesignLinksInput struct {
	DryRun                 bool
	OldFigcraftPath        string
	NewFigcraftPath        string
	NodeMappings           map[string]string
	ExpectedMockupVersions map[string]int
	ExpectedTaskVersions   map[string]int
	ActorLabel             string
	APIKeyPrefix           string
}

type DesignMigrationResult struct {
	DryRun         bool                      `json:"dryRun"`
	Applied        bool                      `json:"applied"`
	MatchedMockups []string                  `json:"matchedMockups"`
	AffectedTasks  []string                  `json:"affectedTasks"`
	Conflicts      []DesignMigrationConflict `json:"conflicts"`
	UpdatedMockups []MockupArtifact          `json:"updatedMockups"`
}

type BatchViolation struct {
	Code      string   `json:"code"`
	Message   string   `json:"message"`
	TaskCodes []string `json:"taskCodes"`
}

type BatchValidationResult struct {
	Allowed          bool             `json:"allowed"`
	PolicyProfile    string           `json:"policyProfile"`
	TaskCodes        []string         `json:"taskCodes"`
	TotalSp          int              `json:"totalSp"`
	MaxSp            int              `json:"maxSp"`
	LightCount       int              `json:"lightCount"`
	HeavyCount       int              `json:"heavyCount"`
	UnestimatedCodes []string         `json:"unestimatedCodes"`
	Violations       []BatchViolation `json:"violations"`
}

type BulkTaskEditItem struct {
	TaskCode        string    `json:"taskCode"`
	ExpectedVersion int       `json:"expectedVersion"`
	Priority        *string   `json:"priority,omitempty"`
	SprintCode      *string   `json:"sprintCode,omitempty"`
	EpicCode        *string   `json:"epicCode,omitempty"`
	AssigneeLabel   *string   `json:"assigneeLabel,omitempty"`
	StoryPoints     *int      `json:"storyPoints,omitempty"`
	AddLabels       []string  `json:"addLabels,omitempty"`
	RemoveLabels    []string  `json:"removeLabels,omitempty"`
	Labels          *[]string `json:"labels,omitempty"`
}

type BulkEditTasksInput struct {
	DryRun       bool
	Mode         string
	Items        []BulkTaskEditItem
	ActorLabel   string
	APIKeyPrefix string
}

type BulkEditItemResult struct {
	TaskCode      string `json:"taskCode"`
	Ok            bool   `json:"ok"`
	Applied       bool   `json:"applied"`
	ServerVersion int    `json:"serverVersion"`
	Code          string `json:"code,omitempty"`
	Reason        string `json:"reason,omitempty"`
}

type BulkEditResult struct {
	DryRun        bool                 `json:"dryRun"`
	Mode          string               `json:"mode"`
	AppliedCount  int                  `json:"appliedCount"`
	ConflictCount int                  `json:"conflictCount"`
	RolledBack    bool                 `json:"rolledBack"`
	Items         []BulkEditItemResult `json:"items"`
	UpdatedTasks  []Task               `json:"updatedTasks"`
}

// ProjectConfigSnapshot is a strictly secret-free and local-path-free export/import contract (MK-15).
// It intentionally omits API keys, passwords, tokens, member emails, and local machine figcraftDir/repoUrl credentials.
type ProjectConfigSnapshot struct {
	SchemaVersion       string             `json:"schemaVersion"`
	ExportedAt          time.Time          `json:"exportedAt"`
	ProjectCode         string             `json:"projectCode"`
	Name                string             `json:"name"`
	Description         string             `json:"description"`
	WipLimit            int                `json:"wipLimit"`
	RequireFigcraftOnUI bool               `json:"requireFigcraftOnUi"`
	DefaultBranch       string             `json:"defaultBranch"`
	DefaultDodTemplate  []string           `json:"defaultDodTemplate"`
	LeaseTTLMinutes     int                `json:"leaseTtlMinutes"`
	CustomLabels        []string           `json:"customLabels"`
	PolicyProfile       string             `json:"policyProfile"`
	BatchPolicy         BatchPolicy        `json:"batchPolicy"`
	ColumnConfig        []ColumnConfigItem `json:"columnConfig,omitempty"`
}

func EvaluateBatchPlan(wb ProjectWorkbench, rawCodes []string) BatchValidationResult {
	profile := wb.Project.PolicyProfile
	if profile == "" {
		profile = PolicyProfileGeneral
	}
	bp := wb.Project.BatchPolicy
	if bp.MaxSp <= 0 {
		bp = DefaultBatchPolicy()
	}
	codes := normalizeUpperCodes(rawCodes)
	res := BatchValidationResult{
		Allowed:          true,
		PolicyProfile:    profile,
		TaskCodes:        codes,
		MaxSp:            bp.MaxSp,
		UnestimatedCodes: []string{},
		Violations:       []BatchViolation{},
	}
	if len(codes) == 0 {
		res.Allowed = false
		res.Violations = append(res.Violations, BatchViolation{
			Code:    "EMPTY_BATCH",
			Message: "Pilih minimal satu kartu untuk divalidasi dalam batch.",
		})
		return res
	}

	taskByCode := make(map[string]Task, len(wb.Tasks))
	for _, t := range wb.Tasks {
		taskByCode[t.Code] = t
	}
	approvalByKey := make(map[string]ArtifactApproval, len(wb.Approvals))
	for _, ap := range wb.Approvals {
		approvalByKey[ap.ArtifactKind+":"+strings.ToUpper(ap.ArtifactCode)] = ap
	}

	selected := make([]Task, 0, len(codes))
	missingCodes := []string{}
	heavyCodes := []string{}
	lightCodes := []string{}
	staleGateCodes := []string{}

	for _, c := range codes {
		t, ok := taskByCode[c]
		if !ok {
			missingCodes = append(missingCodes, c)
			continue
		}
		selected = append(selected, t)
		if t.StoryPoints <= 0 {
			res.UnestimatedCodes = append(res.UnestimatedCodes, t.Code)
		} else {
			res.TotalSp += t.StoryPoints
			if t.StoryPoints >= bp.HeavySpThreshold {
				res.HeavyCount++
				heavyCodes = append(heavyCodes, t.Code)
			} else {
				res.LightCount++
				lightCodes = append(lightCodes, t.Code)
			}
		}

		if profile == PolicyProfileStagedApproval {
			for _, mk := range t.MockupCodes {
				if ap, ok := approvalByKey[ApprovalKindMockup+":"+strings.ToUpper(mk)]; !ok || ap.Status != ApprovalStatusApproved {
					staleGateCodes = append(staleGateCodes, fmt.Sprintf("%s(%s)", t.Code, mk))
				}
			}
			for _, erd := range t.ErdCodes {
				if ap, ok := approvalByKey[ApprovalKindERD+":"+strings.ToUpper(erd)]; !ok || ap.Status != ApprovalStatusApproved {
					staleGateCodes = append(staleGateCodes, fmt.Sprintf("%s(%s)", t.Code, erd))
				}
			}
		}
	}

	if len(missingCodes) > 0 {
		res.Violations = append(res.Violations, BatchViolation{
			Code:      "TASK_NOT_FOUND",
			Message:   "Kartu tidak ditemukan: " + strings.Join(missingCodes, ", "),
			TaskCodes: missingCodes,
		})
	}

	requireEst := bp.RequireEstimate || profile == PolicyProfileSoloStrict
	if requireEst && len(res.UnestimatedCodes) > 0 {
		res.Violations = append(res.Violations, BatchViolation{
			Code:      "ESTIMATE_REQUIRED",
			Message:   "Profil ketat mewajibkan estimasi Story Points (> 0); SP kosong tidak boleh ditebak sebagai tiket ringan.",
			TaskCodes: res.UnestimatedCodes,
		})
	}

	if profile == PolicyProfileSoloStrict || bp.RequireEstimate {
		if res.TotalSp > bp.MaxSp {
			res.Violations = append(res.Violations, BatchViolation{
				Code:      "BATCH_SP_EXCEEDED",
				Message:   fmt.Sprintf("Total %d SP melebihi batas batch %d SP.", res.TotalSp, bp.MaxSp),
				TaskCodes: codes,
			})
		}
	}

	if profile == PolicyProfileSoloStrict {
		if res.HeavyCount > bp.MaxHeavyTasks || (res.HeavyCount >= 1 && len(selected) > 1) {
			res.Violations = append(res.Violations, BatchViolation{
				Code:      "BATCH_HEAVY_MIX_FORBIDDEN",
				Message:   fmt.Sprintf("Profil SOLO_STRICT membatasi maks %d tiket berat (>= %d SP) tanpa dicampur tiket lain dalam satu batch.", bp.MaxHeavyTasks, bp.HeavySpThreshold),
				TaskCodes: heavyCodes,
			})
		}
		if res.HeavyCount == 0 && len(selected) > bp.MaxLightTasks {
			res.Violations = append(res.Violations, BatchViolation{
				Code:      "BATCH_LIGHT_COUNT_EXCEEDED",
				Message:   fmt.Sprintf("Jumlah kartu (%d) melebihi batas maks %d tiket ringan per batch.", len(selected), bp.MaxLightTasks),
				TaskCodes: lightCodes,
			})
		}
	}

	if len(staleGateCodes) > 0 {
		res.Violations = append(res.Violations, BatchViolation{
			Code:      "STALE_APPROVAL_GATE",
			Message:   "Persetujuan manusia atas revisi artefak belum valid atau STALE: " + strings.Join(dedupStrings(staleGateCodes), ", "),
			TaskCodes: dedupStrings(staleGateCodes),
		})
	}

	res.Allowed = len(res.Violations) == 0
	return res
}

func BuildSafeProjectConfig(p Project) ProjectConfigSnapshot {
	profile := p.PolicyProfile
	if profile == "" {
		profile = PolicyProfileGeneral
	}
	bp := p.BatchPolicy
	if bp.MaxSp <= 0 {
		bp = DefaultBatchPolicy()
	}
	dod := append([]string{}, p.DefaultDodTemplate...)
	if dod == nil {
		dod = []string{}
	}
	labels := append([]string{}, p.CustomLabels...)
	if labels == nil {
		labels = []string{}
	}
	lightLabels := append([]string{}, bp.LightLabels...)
	if lightLabels == nil {
		lightLabels = []string{"light", "chore"}
	}
	bp.LightLabels = lightLabels

	cols := append([]ColumnConfigItem{}, p.ColumnConfig...)
	if len(cols) == 0 {
		cols = DefaultColumnConfig()
	}

	return ProjectConfigSnapshot{
		SchemaVersion:       "mini-kanban-config/v1",
		ExportedAt:          time.Now().UTC(),
		ProjectCode:         p.Code,
		Name:                p.Name,
		Description:         p.Description,
		WipLimit:            p.WipLimit,
		RequireFigcraftOnUI: p.RequireFigcraftOnUI,
		DefaultBranch:       p.DefaultBranch,
		DefaultDodTemplate:  dod,
		LeaseTTLMinutes:     p.LeaseTTLMinutes,
		CustomLabels:        labels,
		PolicyProfile:       profile,
		BatchPolicy:         bp,
		ColumnConfig:        cols,
	}
}

func (s *Service) SetMockupLifecycle(ctx context.Context, userID string, projectID string, code string, lifecycleStatus string) (MockupArtifact, error) {
	if _, _, err := s.requireRole(ctx, userID, projectID, MemberRoleOwner, MemberRoleAdmin, MemberRoleMember); err != nil {
		return MockupArtifact{}, err
	}
	cleanCode := strings.ToUpper(strings.TrimSpace(code))
	status := strings.ToUpper(strings.TrimSpace(lifecycleStatus))
	if !mockCodePattern.MatchString(cleanCode) {
		return MockupArtifact{}, fault.New(fault.Invalid, "Mockup code must match MOCK-001")
	}
	if status != MockupLifecycleActive && status != MockupLifecycleArchived {
		return MockupArtifact{}, fault.New(fault.Invalid, "lifecycleStatus must be ACTIVE or ARCHIVED")
	}
	mk, err := s.Repo.SetMockupLifecycle(ctx, projectID, cleanCode, status)
	if err == nil {
		s.publish(projectID, "mockup.lifecycle", mk.Code, mk.LifecycleStatus)
	}
	return mk, err
}

func (s *Service) MigrateDesignLinks(ctx context.Context, userID string, projectID string, in MigrateDesignLinksInput) (DesignMigrationResult, error) {
	if _, _, err := s.requireRole(ctx, userID, projectID, MemberRoleOwner, MemberRoleAdmin, MemberRoleMember); err != nil {
		return DesignMigrationResult{}, err
	}
	return s.migrateDesignLinksForProject(ctx, projectID, in)
}

func (s *Service) migrateDesignLinksForProject(ctx context.Context, projectID string, in MigrateDesignLinksInput) (DesignMigrationResult, error) {
	var err error
	in.OldFigcraftPath = strings.TrimSpace(in.OldFigcraftPath)
	in.NewFigcraftPath, err = validateFigcraftDir(in.NewFigcraftPath)
	if err != nil {
		return DesignMigrationResult{}, err
	}
	if in.NewFigcraftPath == "" {
		return DesignMigrationResult{}, fault.New(fault.Invalid, "newFigcraftPath is required")
	}
	if in.NodeMappings == nil {
		in.NodeMappings = map[string]string{}
	}
	if in.ExpectedMockupVersions == nil {
		in.ExpectedMockupVersions = map[string]int{}
	}
	if in.ExpectedTaskVersions == nil {
		in.ExpectedTaskVersions = map[string]int{}
	}
	if in.ActorLabel == "" {
		in.ActorLabel = "member"
	}
	res, err := s.Repo.MigrateDesignLinks(ctx, projectID, in)
	if err == nil && res.Applied {
		s.publish(projectID, "mockup.migrated", fmt.Sprintf("%d mockups", len(res.UpdatedMockups)), in.NewFigcraftPath)
	}
	return res, err
}

func (s *Service) ValidateBatchPlan(ctx context.Context, userID string, projectID string, taskCodes []string) (BatchValidationResult, error) {
	wb, err := s.Repo.GetWorkbench(ctx, userID, projectID)
	if err != nil {
		return BatchValidationResult{}, err
	}
	return EvaluateBatchPlan(wb, taskCodes), nil
}

func (s *Service) validateBatchPlanForProject(ctx context.Context, projectID string, taskCodes []string) (BatchValidationResult, error) {
	wb, err := s.Repo.GetWorkbenchForProject(ctx, projectID)
	if err != nil {
		return BatchValidationResult{}, err
	}
	return EvaluateBatchPlan(wb, taskCodes), nil
}

// ApproveArtifact is strictly a human OWNER/ADMIN action (MK-11, Q21) — never exposed for autonomous MCP execution.
func (s *Service) ApproveArtifact(ctx context.Context, actorUserID string, projectID string, in ApproveArtifactInput) (ArtifactApproval, error) {
	if _, _, err := s.requireRole(ctx, actorUserID, projectID, MemberRoleOwner, MemberRoleAdmin); err != nil {
		return ArtifactApproval{}, err
	}
	in.ArtifactKind = strings.ToUpper(strings.TrimSpace(in.ArtifactKind))
	if in.ArtifactKind != ApprovalKindDocument && in.ArtifactKind != ApprovalKindMockup && in.ArtifactKind != ApprovalKindERD {
		return ArtifactApproval{}, fault.New(fault.Invalid, "artifactKind must be DOCUMENT, MOCKUP, or ERD")
	}
	in.ArtifactCode = strings.TrimSpace(in.ArtifactCode)
	if in.ArtifactKind == ApprovalKindDocument {
		in.ArtifactCode = strings.ToLower(in.ArtifactCode)
	} else {
		in.ArtifactCode = strings.ToUpper(in.ArtifactCode)
	}
	if in.ArtifactCode == "" || len(in.ArtifactCode) > 80 {
		return ArtifactApproval{}, fault.New(fault.Invalid, "artifactCode is required (1-80 chars)")
	}
	in.Note = strings.TrimSpace(in.Note)
	if len(in.Note) > 500 {
		return ArtifactApproval{}, fault.New(fault.Invalid, "note must be at most 500 characters")
	}
	in.ApproverUserID = actorUserID
	if strings.TrimSpace(in.ApproverLabel) == "" {
		in.ApproverLabel = "owner"
	}
	ap, err := s.Repo.ApproveArtifact(ctx, projectID, in)
	if err == nil {
		s.publish(projectID, "artifact.approved", ap.ArtifactKind+":"+ap.ArtifactCode, fmt.Sprintf("v%d", ap.ApprovedVersion))
	}
	return ap, err
}

func (s *Service) BulkEditTasks(ctx context.Context, userID string, projectID string, in BulkEditTasksInput) (BulkEditResult, error) {
	if _, _, err := s.requireRole(ctx, userID, projectID, MemberRoleOwner, MemberRoleAdmin, MemberRoleMember); err != nil {
		return BulkEditResult{}, err
	}
	return s.bulkEditTasksForProject(ctx, projectID, in)
}

func (s *Service) bulkEditTasksForProject(ctx context.Context, projectID string, in BulkEditTasksInput) (BulkEditResult, error) {
	in.Mode = strings.ToUpper(strings.TrimSpace(in.Mode))
	if in.Mode == "" {
		in.Mode = BulkModeAtomic
	}
	if in.Mode != BulkModeAtomic && in.Mode != BulkModePartial {
		return BulkEditResult{}, fault.New(fault.Invalid, "mode must be ATOMIC or PARTIAL")
	}
	if len(in.Items) == 0 || len(in.Items) > 100 {
		return BulkEditResult{}, fault.New(fault.Invalid, "items must contain between 1 and 100 tasks")
	}
	if in.ActorLabel == "" {
		in.ActorLabel = "member"
	}
	res, err := s.Repo.BulkEditTasks(ctx, projectID, in)
	if err == nil && !in.DryRun && res.AppliedCount > 0 {
		s.publish(projectID, "tasks.bulk_edited", fmt.Sprintf("%d tasks", res.AppliedCount), in.Mode)
	}
	return res, err
}

func (s *Service) ExportProjectConfig(ctx context.Context, userID string, projectID string) (ProjectConfigSnapshot, error) {
	wb, err := s.Repo.GetWorkbench(ctx, userID, projectID)
	if err != nil {
		return ProjectConfigSnapshot{}, err
	}
	return BuildSafeProjectConfig(wb.Project), nil
}

func (s *Service) exportProjectConfigForProject(ctx context.Context, projectID string) (ProjectConfigSnapshot, error) {
	wb, err := s.Repo.GetWorkbenchForProject(ctx, projectID)
	if err != nil {
		return ProjectConfigSnapshot{}, err
	}
	return BuildSafeProjectConfig(wb.Project), nil
}

func (s *Service) ImportProjectConfig(ctx context.Context, userID string, projectID string, snap ProjectConfigSnapshot, actorLabel string) (Project, error) {
	if _, _, err := s.requireRole(ctx, userID, projectID, MemberRoleOwner, MemberRoleAdmin); err != nil {
		return Project{}, err
	}
	if snap.SchemaVersion != "" && snap.SchemaVersion != "mini-kanban-config/v1" {
		return Project{}, fault.New(fault.Invalid, "Unsupported config schemaVersion")
	}
	bp := snap.BatchPolicy
	in := UpdateProjectSettingsInput{
		Name:                      snap.Name,
		UpdateName:                strings.TrimSpace(snap.Name) != "",
		Description:               snap.Description,
		UpdateDescription:         true,
		WipLimit:                  snap.WipLimit,
		UpdateWipLimit:            snap.WipLimit > 0,
		RequireFigcraftOnUI:       snap.RequireFigcraftOnUI,
		UpdateRequireFigcraftOnUI: true,
		DefaultBranch:             snap.DefaultBranch,
		UpdateDefaultBranch:       strings.TrimSpace(snap.DefaultBranch) != "",
		DefaultDodTemplate:        snap.DefaultDodTemplate,
		UpdateDefaultDodTemplate:  snap.DefaultDodTemplate != nil,
		LeaseTTLMinutes:           snap.LeaseTTLMinutes,
		UpdateLeaseTTLMinutes:     snap.LeaseTTLMinutes > 0,
		CustomLabels:              snap.CustomLabels,
		UpdateCustomLabels:        snap.CustomLabels != nil,
		PolicyProfile:             snap.PolicyProfile,
		UpdatePolicyProfile:       strings.TrimSpace(snap.PolicyProfile) != "",
		BatchPolicy:               &bp,
		UpdateBatchPolicy:         bp.MaxSp > 0 || bp.MaxLightTasks > 0 || len(bp.LightLabels) > 0,
		ActorLabel:                actorLabel,
	}
	return s.updateProjectSettingsForProject(ctx, projectID, in)
}

func validateBulkItem(item BulkTaskEditItem, current Task, found bool) (Task, *BulkEditItemResult) {
	code := strings.ToUpper(strings.TrimSpace(item.TaskCode))
	if !found {
		return Task{}, &BulkEditItemResult{
			TaskCode: code,
			Ok:       false,
			Code:     "TASK_NOT_FOUND",
			Reason:   "Kartu tidak ditemukan di proyek ini.",
		}
	}
	if item.ExpectedVersion > 0 && current.Version != item.ExpectedVersion {
		return Task{}, &BulkEditItemResult{
			TaskCode:      current.Code,
			Ok:            false,
			ServerVersion: current.Version,
			Code:          "VERSION_CONFLICT",
			Reason:        fmt.Sprintf("Versi kartu berubah (diharapkan v%d, server v%d).", item.ExpectedVersion, current.Version),
		}
	}
	next := current
	if item.Priority != nil {
		p := strings.ToUpper(strings.TrimSpace(*item.Priority))
		if !slices.Contains([]string{"P0", "P1", "P2"}, p) {
			return Task{}, &BulkEditItemResult{
				TaskCode:      current.Code,
				Ok:            false,
				ServerVersion: current.Version,
				Code:          "INVALID_PRIORITY",
				Reason:        "Priority harus P0, P1, atau P2.",
			}
		}
		next.Priority = p
	}
	if item.SprintCode != nil {
		sc := strings.ToUpper(strings.TrimSpace(*item.SprintCode))
		if sc != "" && !sprintCodePattern.MatchString(sc) {
			return Task{}, &BulkEditItemResult{
				TaskCode:      current.Code,
				Ok:            false,
				ServerVersion: current.Version,
				Code:          "INVALID_SPRINT",
				Reason:        "sprintCode harus cocok pola SPRINT-1 atau kosong.",
			}
		}
		next.SprintCode = sc
	}
	if item.EpicCode != nil {
		ec := strings.ToUpper(strings.TrimSpace(*item.EpicCode))
		if ec != "" && !epicCodePattern.MatchString(ec) {
			return Task{}, &BulkEditItemResult{
				TaskCode:      current.Code,
				Ok:            false,
				ServerVersion: current.Version,
				Code:          "INVALID_EPIC",
				Reason:        "epicCode harus cocok pola EPIC-1 atau kosong.",
			}
		}
		next.EpicCode = ec
	}
	if item.AssigneeLabel != nil {
		lbl := strings.TrimSpace(*item.AssigneeLabel)
		if len(lbl) > 120 {
			return Task{}, &BulkEditItemResult{
				TaskCode:      current.Code,
				Ok:            false,
				ServerVersion: current.Version,
				Code:          "INVALID_ASSIGNEE",
				Reason:        "assigneeLabel maksimal 120 karakter.",
			}
		}
		next.AssigneeLabel = lbl
		if lbl == "" {
			next.AssigneeUserID = ""
		}
	}
	if item.StoryPoints != nil {
		if *item.StoryPoints < 0 || *item.StoryPoints > 100 {
			return Task{}, &BulkEditItemResult{
				TaskCode:      current.Code,
				Ok:            false,
				ServerVersion: current.Version,
				Code:          "INVALID_STORY_POINTS",
				Reason:        "storyPoints harus antara 0 dan 100.",
			}
		}
		next.StoryPoints = *item.StoryPoints
	}
	labels := append([]string{}, next.Labels...)
	if item.Labels != nil {
		sanitized, err := sanitizeStringList(*item.Labels, 20, 40, "labels")
		if err != nil {
			return Task{}, &BulkEditItemResult{
				TaskCode:      current.Code,
				Ok:            false,
				ServerVersion: current.Version,
				Code:          "INVALID_LABELS",
				Reason:        err.Error(),
			}
		}
		labels = sanitized
	}
	if len(item.AddLabels) > 0 {
		merged := append(labels, item.AddLabels...)
		sanitized, err := sanitizeStringList(merged, 20, 40, "labels")
		if err != nil {
			return Task{}, &BulkEditItemResult{
				TaskCode:      current.Code,
				Ok:            false,
				ServerVersion: current.Version,
				Code:          "INVALID_LABELS",
				Reason:        err.Error(),
			}
		}
		labels = sanitized
	}
	if len(item.RemoveLabels) > 0 {
		rmSet := map[string]struct{}{}
		for _, r := range item.RemoveLabels {
			rmSet[strings.TrimSpace(r)] = struct{}{}
		}
		filtered := make([]string, 0, len(labels))
		for _, l := range labels {
			if _, drop := rmSet[l]; !drop {
				filtered = append(filtered, l)
			}
		}
		labels = filtered
	}
	next.Labels = labels
	return next, nil
}
