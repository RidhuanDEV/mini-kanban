package kanban

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"minikanban/backend/internal/fault"
)

const (
	MaxCapsuleBytes = 32768
	DefaultLeaseTTL = 30 * time.Minute
	keyAlphabet     = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
)

var (
	projectCodePattern = regexp.MustCompile(`^[A-Z0-9-]{2,20}$`)
	docSlugPattern     = regexp.MustCompile(`^[a-z0-9-]{2,80}$`)
	frCodePattern      = regexp.MustCompile(`^FR-[A-Z0-9]+-[0-9]{3,4}$`)
	mockCodePattern    = regexp.MustCompile(`^MOCK-[0-9]{3,4}$`)
	erdCodePattern     = regexp.MustCompile(`^ERD-[A-Z0-9_-]{2,40}$`)
	apiCodePattern     = regexp.MustCompile(`^API-[A-Z0-9-]{2,40}$`)
	tableNamePattern   = regexp.MustCompile(`^[a-z][a-z0-9_]{1,62}$`)
	epicCodePattern    = regexp.MustCompile(`^EPIC-[0-9]{1,4}$`)
	sprintCodePattern  = regexp.MustCompile(`^SPRINT-[0-9]{1,4}$`)
	commitSHAPattern   = regexp.MustCompile(`^[a-fA-F0-9]{7,64}$`)
)

type Service struct {
	Repo   Repository
	Pepper []byte
	Hub    *EventHub
}

func NewService(repo Repository, pepper []byte) *Service {
	if repo == nil {
		repo = NewMemoryRepository()
	}
	return &Service{Repo: repo, Pepper: pepper, Hub: NewEventHub()}
}

func (s *Service) publish(projectID string, kind string, entityCode string, summary string) {
	if s.Hub != nil {
		s.Hub.Publish(projectID, kind, entityCode, summary)
	}
}

func (s *Service) ListProjects(ctx context.Context, ownerUserID string) ([]Project, error) {
	return s.Repo.ListProjects(ctx, ownerUserID)
}

func validateFigcraftDir(raw string) (string, error) {
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return "", nil
	}
	if len(clean) > 300 || strings.ContainsRune(clean, 0) {
		return "", fault.New(fault.Invalid, "figcraftDir must be <= 300 chars and free of NUL bytes")
	}
	normalized := strings.ReplaceAll(clean, "\\", "/")
	for _, seg := range strings.Split(normalized, "/") {
		if seg == ".." {
			return "", fault.New(fault.Invalid, "figcraftDir must not contain path traversal (..)")
		}
	}
	return clean, nil
}

func validateRepoURL(raw string) (string, error) {
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return "", nil
	}
	if len(clean) > 300 || strings.ContainsAny(clean, "\r\n\x00") {
		return "", fault.New(fault.Invalid, "repoUrl must be <= 300 chars")
	}
	lower := strings.ToLower(clean)
	if !strings.HasPrefix(lower, "https://") && !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "git@") {
		return "", fault.New(fault.Invalid, "repoUrl must start with https://, http://, or git@")
	}
	return clean, nil
}

func sanitizeStringList(items []string, maxItems int, maxLen int, fieldName string) ([]string, error) {
	out := make([]string, 0, len(items))
	seen := map[string]struct{}{}
	for _, raw := range items {
		clean := strings.TrimSpace(raw)
		if clean == "" {
			continue
		}
		if len(clean) > maxLen || strings.ContainsRune(clean, 0) {
			return nil, fault.New(fault.Invalid, fmt.Sprintf("%s item must be 1-%d characters", fieldName, maxLen))
		}
		if _, dup := seen[clean]; dup {
			continue
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
		if len(out) > maxItems {
			return nil, fault.New(fault.Invalid, fmt.Sprintf("%s allows at most %d items", fieldName, maxItems))
		}
	}
	return out, nil
}

func (s *Service) CreateProject(ctx context.Context, ownerUserID string, in CreateProjectInput) (Project, error) {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	if !projectCodePattern.MatchString(in.Code) {
		return Project{}, fault.New(fault.Invalid, "Project code must be 2-20 uppercase letters, digits, or hyphens")
	}
	if in.Name == "" || len(in.Name) > 140 {
		return Project{}, fault.New(fault.Invalid, "Project name must be 1-140 characters")
	}
	if in.WipLimit == 0 {
		in.WipLimit = 3
	}
	if in.WipLimit < 1 || in.WipLimit > 50 {
		return Project{}, fault.New(fault.Invalid, "WIP limit must be between 1 and 50")
	}
	var err error
	if in.FigcraftDir, err = validateFigcraftDir(in.FigcraftDir); err != nil {
		return Project{}, err
	}
	if in.RepoURL, err = validateRepoURL(in.RepoURL); err != nil {
		return Project{}, err
	}
	in.DefaultBranch = strings.TrimSpace(in.DefaultBranch)
	if in.DefaultBranch == "" {
		in.DefaultBranch = "main"
	}
	if len(in.DefaultBranch) > 80 || strings.ContainsAny(in.DefaultBranch, " \t\r\n\x00") {
		return Project{}, fault.New(fault.Invalid, "defaultBranch must be 1-80 characters without whitespace")
	}
	if in.LeaseTTLMinutes == 0 {
		in.LeaseTTLMinutes = 30
	}
	if in.LeaseTTLMinutes < 5 || in.LeaseTTLMinutes > 240 {
		return Project{}, fault.New(fault.Invalid, "leaseTtlMinutes must be between 5 and 240")
	}
	if in.DefaultDodTemplate, err = sanitizeStringList(in.DefaultDodTemplate, 20, 200, "defaultDodTemplate"); err != nil {
		return Project{}, err
	}
	if in.CustomLabels, err = sanitizeStringList(in.CustomLabels, 30, 40, "customLabels"); err != nil {
		return Project{}, err
	}
	if in.RequireFigcraftOnUI == nil {
		def := true
		in.RequireFigcraftOnUI = &def
	}
	if in.PolicyProfile, err = validatePolicyProfile(in.PolicyProfile); err != nil {
		return Project{}, err
	}
	bp := DefaultBatchPolicy()
	if in.BatchPolicy != nil {
		bp = *in.BatchPolicy
	}
	if bp, err = normalizeBatchPolicy(bp, in.PolicyProfile); err != nil {
		return Project{}, err
	}
	in.BatchPolicy = &bp
	return s.Repo.CreateProject(ctx, ownerUserID, in)
}

func (s *Service) UpdateProjectSettings(ctx context.Context, actorUserID string, projectID string, in UpdateProjectSettingsInput) (Project, error) {
	if _, _, err := s.requireRole(ctx, actorUserID, projectID, MemberRoleOwner, MemberRoleAdmin); err != nil {
		return Project{}, err
	}
	return s.updateProjectSettingsForProject(ctx, projectID, in)
}

func (s *Service) updateProjectSettingsForProject(ctx context.Context, projectID string, in UpdateProjectSettingsInput) (Project, error) {
	var err error
	if in.UpdateName {
		in.Name = strings.TrimSpace(in.Name)
		if in.Name == "" || len(in.Name) > 140 {
			return Project{}, fault.New(fault.Invalid, "Project name must be 1-140 characters")
		}
	}
	if in.UpdateDescription {
		in.Description = strings.TrimSpace(in.Description)
		if len(in.Description) > 1000 {
			return Project{}, fault.New(fault.Invalid, "Project description must be <= 1000 characters")
		}
	}
	if in.UpdateWipLimit && (in.WipLimit < 1 || in.WipLimit > 50) {
		return Project{}, fault.New(fault.Invalid, "WIP limit must be between 1 and 50")
	}
	if in.UpdateFigcraftDir {
		if in.FigcraftDir, err = validateFigcraftDir(in.FigcraftDir); err != nil {
			return Project{}, err
		}
	}
	if in.UpdateRepoURL {
		if in.RepoURL, err = validateRepoURL(in.RepoURL); err != nil {
			return Project{}, err
		}
	}
	if in.UpdateDefaultBranch {
		in.DefaultBranch = strings.TrimSpace(in.DefaultBranch)
		if in.DefaultBranch == "" || len(in.DefaultBranch) > 80 || strings.ContainsAny(in.DefaultBranch, " \t\r\n\x00") {
			return Project{}, fault.New(fault.Invalid, "defaultBranch must be 1-80 characters without whitespace")
		}
	}
	if in.UpdateLeaseTTLMinutes && (in.LeaseTTLMinutes < 5 || in.LeaseTTLMinutes > 240) {
		return Project{}, fault.New(fault.Invalid, "leaseTtlMinutes must be between 5 and 240")
	}
	if in.UpdateDefaultDodTemplate {
		if in.DefaultDodTemplate, err = sanitizeStringList(in.DefaultDodTemplate, 20, 200, "defaultDodTemplate"); err != nil {
			return Project{}, err
		}
	}
	if in.UpdateCustomLabels {
		if in.CustomLabels, err = sanitizeStringList(in.CustomLabels, 30, 40, "customLabels"); err != nil {
			return Project{}, err
		}
	}
	if in.UpdatePolicyProfile {
		if in.PolicyProfile, err = validatePolicyProfile(in.PolicyProfile); err != nil {
			return Project{}, err
		}
	}
	if in.UpdateBatchPolicy && in.BatchPolicy != nil {
		effProfile := in.PolicyProfile
		if !in.UpdatePolicyProfile {
			if wb, wErr := s.Repo.GetWorkbenchForProject(ctx, projectID); wErr == nil {
				effProfile = wb.Project.PolicyProfile
			}
		}
		normBP, bpErr := normalizeBatchPolicy(*in.BatchPolicy, effProfile)
		if bpErr != nil {
			return Project{}, bpErr
		}
		in.BatchPolicy = &normBP
	}
	if in.ActorLabel == "" {
		in.ActorLabel = "owner"
	}
	updated, err := s.Repo.UpdateProjectSettings(ctx, projectID, in)
	if err == nil {
		s.publish(projectID, "project.settings_updated", updated.Code, "Project settings updated")
	}
	return updated, err
}

func (s *Service) requireRole(ctx context.Context, userID string, projectID string, allowed ...string) (ProjectWorkbench, string, error) {
	wb, err := s.Repo.GetWorkbench(ctx, userID, projectID)
	if err != nil {
		return ProjectWorkbench{}, "", err
	}
	if !slices.Contains(allowed, wb.ViewerRole) {
		return ProjectWorkbench{}, "", fault.New(fault.Forbidden, "Insufficient project role for this action")
	}
	return wb, wb.ViewerRole, nil
}

func (s *Service) GetWorkbench(ctx context.Context, userID string, projectID string) (ProjectWorkbench, error) {
	return s.Repo.GetWorkbench(ctx, userID, projectID)
}

func (s *Service) AddProjectMember(ctx context.Context, actorUserID string, projectID string, email string, memberRole string) (ProjectMember, error) {
	if _, _, err := s.requireRole(ctx, actorUserID, projectID, MemberRoleOwner, MemberRoleAdmin); err != nil {
		return ProjectMember{}, err
	}
	cleanEmail := strings.ToLower(strings.TrimSpace(email))
	if cleanEmail == "" || !strings.Contains(cleanEmail, "@") || len(cleanEmail) > 254 {
		return ProjectMember{}, fault.New(fault.Invalid, "Valid member email is required")
	}
	role := strings.ToUpper(strings.TrimSpace(memberRole))
	if role != MemberRoleAdmin && role != MemberRoleMember && role != MemberRoleViewer {
		return ProjectMember{}, fault.New(fault.Invalid, "memberRole must be ADMIN, MEMBER, or VIEWER")
	}
	return s.Repo.AddProjectMember(ctx, projectID, cleanEmail, role)
}

func (s *Service) RemoveProjectMember(ctx context.Context, actorUserID string, projectID string, targetUserID string) error {
	wb, actorRole, err := s.requireRole(ctx, actorUserID, projectID, MemberRoleOwner, MemberRoleAdmin)
	if err != nil {
		return err
	}
	if actorRole == MemberRoleAdmin {
		for _, m := range wb.Members {
			if m.UserID == targetUserID && m.MemberRole == MemberRoleOwner {
				return fault.New(fault.Forbidden, "ADMIN cannot remove an OWNER")
			}
		}
	}
	return s.Repo.RemoveProjectMember(ctx, projectID, targetUserID)
}

func (s *Service) UpsertDocument(ctx context.Context, userID string, projectID string, in UpsertDocInput) (SpecDocument, error) {
	if _, _, err := s.requireRole(ctx, userID, projectID, MemberRoleOwner, MemberRoleAdmin, MemberRoleMember); err != nil {
		return SpecDocument{}, err
	}
	return s.upsertDocumentForProject(ctx, projectID, in)
}

func (s *Service) upsertDocumentForProject(ctx context.Context, projectID string, in UpsertDocInput) (SpecDocument, error) {
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	in.Title = strings.TrimSpace(in.Title)
	in.ChangeSummary = strings.TrimSpace(in.ChangeSummary)
	if !docSlugPattern.MatchString(in.Slug) {
		return SpecDocument{}, fault.New(fault.Invalid, "Document slug must match [a-z0-9-]{2,80}")
	}
	if in.DocType != "PRD" && in.DocType != "SRS" && in.DocType != "OVERVIEW" {
		return SpecDocument{}, fault.New(fault.Invalid, "docType must be PRD, SRS, or OVERVIEW")
	}
	if in.Title == "" || len(in.Title) > 200 || strings.TrimSpace(in.ContentMd) == "" {
		return SpecDocument{}, fault.New(fault.Invalid, "Document title and contentMd are required")
	}
	if in.ChangeSummary == "" {
		in.ChangeSummary = "Updated specification"
	}
	return s.Repo.UpsertDocument(ctx, projectID, in)
}

func (s *Service) UpsertRequirement(ctx context.Context, userID string, projectID string, in UpsertRequirementInput) (RequirementNode, error) {
	if _, _, err := s.requireRole(ctx, userID, projectID, MemberRoleOwner, MemberRoleAdmin, MemberRoleMember); err != nil {
		return RequirementNode{}, err
	}
	return s.upsertRequirementForProject(ctx, projectID, in)
}

func (s *Service) upsertRequirementForProject(ctx context.Context, projectID string, in UpsertRequirementInput) (RequirementNode, error) {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.Title = strings.TrimSpace(in.Title)
	in.GherkinAc = strings.TrimSpace(in.GherkinAc)
	if !frCodePattern.MatchString(in.Code) {
		return RequirementNode{}, fault.New(fault.Invalid, "Requirement code must match FR-MOD-001")
	}
	if in.Priority != "P0" && in.Priority != "P1" && in.Priority != "P2" {
		return RequirementNode{}, fault.New(fault.Invalid, "Priority must be P0, P1, or P2")
	}
	if in.Title == "" || in.GherkinAc == "" {
		return RequirementNode{}, fault.New(fault.Invalid, "Requirement title and Gherkin acceptance criteria are required")
	}
	return s.Repo.UpsertRequirement(ctx, projectID, in)
}

func (s *Service) UpsertMockup(ctx context.Context, userID string, projectID string, in UpsertMockupInput) (MockupArtifact, error) {
	if _, _, err := s.requireRole(ctx, userID, projectID, MemberRoleOwner, MemberRoleAdmin, MemberRoleMember); err != nil {
		return MockupArtifact{}, err
	}
	return s.upsertMockupForProject(ctx, projectID, in)
}

func (s *Service) upsertMockupForProject(ctx context.Context, projectID string, in UpsertMockupInput) (MockupArtifact, error) {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.Title = strings.TrimSpace(in.Title)
	in.FigcraftPath = strings.TrimSpace(in.FigcraftPath)
	in.FigcraftPage = strings.TrimSpace(in.FigcraftPage)
	in.FigcraftNodeID = strings.TrimSpace(in.FigcraftNodeID)
	in.ExternalURL = strings.TrimSpace(in.ExternalURL)
	if !mockCodePattern.MatchString(in.Code) {
		return MockupArtifact{}, fault.New(fault.Invalid, "Mockup code must match MOCK-001")
	}
	if in.AssetKind == "" {
		in.AssetKind = "FIGCRAFT_LOCAL"
	}
	if in.AssetKind != "FIGCRAFT_LOCAL" && in.AssetKind != "FIGCRAFT_SNAPSHOT_DB" && in.AssetKind != "EXTERNAL_FIGMA" {
		return MockupArtifact{}, fault.New(fault.Invalid, "Invalid mockup assetKind")
	}
	if in.Title == "" {
		return MockupArtifact{}, fault.New(fault.Invalid, "Mockup title is required")
	}
	if strings.ContainsRune(in.FigcraftPath, '\x00') {
		return MockupArtifact{}, fault.New(fault.Invalid, "figcraftPath must not contain null bytes")
	}
	if in.ExternalURL != "" {
		parsed, err := url.Parse(in.ExternalURL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return MockupArtifact{}, fault.New(fault.Invalid, "externalUrl must be an http or https URL")
		}
	}
	if in.UIStateContract == nil {
		in.UIStateContract = map[string]string{}
	}
	return s.Repo.UpsertMockup(ctx, projectID, in)
}

func (s *Service) CreateADR(ctx context.Context, userID string, projectID string, in CreateADRInput) (ADR, error) {
	if _, _, err := s.requireRole(ctx, userID, projectID, MemberRoleOwner, MemberRoleAdmin, MemberRoleMember); err != nil {
		return ADR{}, err
	}
	return s.createADRForProject(ctx, projectID, in)
}

func (s *Service) createADRForProject(ctx context.Context, projectID string, in CreateADRInput) (ADR, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.ContextMd = strings.TrimSpace(in.ContextMd)
	in.DecisionMd = strings.TrimSpace(in.DecisionMd)
	in.ConsequencesMd = strings.TrimSpace(in.ConsequencesMd)
	if in.Status == "" {
		in.Status = "PROPOSED"
	}
	if in.Status != "DRAFT" && in.Status != "PROPOSED" {
		return ADR{}, fault.New(fault.Invalid, "Initial ADR status must be DRAFT or PROPOSED")
	}
	if in.Title == "" || in.ContextMd == "" || in.DecisionMd == "" || in.ConsequencesMd == "" {
		return ADR{}, fault.New(fault.Invalid, "ADR title, context, decision, and consequences are required")
	}
	if len(in.OptionsConsidered) < 2 {
		return ADR{}, fault.New(fault.Invalid, "ADR must document at least 2 optionsConsidered")
	}
	return s.Repo.CreateADR(ctx, projectID, in)
}

func (s *Service) PreviewADRImpact(ctx context.Context, ownerUserID string, projectID string, adrID string) (ADRImpactPreview, error) {
	wb, err := s.Repo.GetWorkbench(ctx, ownerUserID, projectID)
	if err != nil {
		return ADRImpactPreview{}, err
	}
	return previewImpactFromWorkbench(wb, adrID)
}

func previewImpactFromWorkbench(wb ProjectWorkbench, adrID string) (ADRImpactPreview, error) {
	var target *ADR
	for i := range wb.ADRs {
		if wb.ADRs[i].ID == adrID || wb.ADRs[i].Code == adrID {
			target = &wb.ADRs[i]
			break
		}
	}
	if target == nil {
		return ADRImpactPreview{}, fault.New(fault.Missing, "ADR not found")
	}
	if target.SupersedesAdrID == "" {
		return ADRImpactPreview{NewADRCode: target.Code, TouchedFiles: []string{}, ImpactedTasks: []ImpactTaskItem{}}, nil
	}
	var oldADR *ADR
	for i := range wb.ADRs {
		if wb.ADRs[i].ID == target.SupersedesAdrID {
			oldADR = &wb.ADRs[i]
			break
		}
	}
	if oldADR == nil {
		return ADRImpactPreview{}, fault.New(fault.Missing, "Superseded ADR not found")
	}
	return computeImpactPreview(*target, *oldADR, wb.Tasks), nil
}

func (s *Service) UpsertEpic(ctx context.Context, userID string, projectID string, in UpsertEpicInput) (Epic, error) {
	if _, _, err := s.requireRole(ctx, userID, projectID, MemberRoleOwner, MemberRoleAdmin, MemberRoleMember); err != nil {
		return Epic{}, err
	}
	return s.upsertEpicForProject(ctx, projectID, in)
}

func (s *Service) upsertEpicForProject(ctx context.Context, projectID string, in UpsertEpicInput) (Epic, error) {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.Title = strings.TrimSpace(in.Title)
	in.DescriptionMd = strings.TrimSpace(in.DescriptionMd)
	if in.Code != "" && !epicCodePattern.MatchString(in.Code) {
		return Epic{}, fault.New(fault.Invalid, "Epic code must match EPIC-1")
	}
	if in.Title == "" || len(in.Title) > 200 {
		return Epic{}, fault.New(fault.Invalid, "Epic title must be 1-200 characters")
	}
	if in.Status == "" {
		in.Status = "OPEN"
	}
	if !slices.Contains([]string{"OPEN", "IN_PROGRESS", "DONE", "CANCELLED"}, in.Status) {
		return Epic{}, fault.New(fault.Invalid, "Invalid epic status")
	}
	if in.Priority == "" {
		in.Priority = "P1"
	}
	if !slices.Contains([]string{"P0", "P1", "P2"}, in.Priority) {
		return Epic{}, fault.New(fault.Invalid, "Invalid epic priority")
	}
	ep, err := s.Repo.UpsertEpic(ctx, projectID, in)
	if err == nil {
		s.publish(projectID, "epic.updated", ep.Code, ep.Title)
	}
	return ep, err
}

func (s *Service) UpsertSprint(ctx context.Context, userID string, projectID string, in UpsertSprintInput) (Sprint, error) {
	if _, _, err := s.requireRole(ctx, userID, projectID, MemberRoleOwner, MemberRoleAdmin, MemberRoleMember); err != nil {
		return Sprint{}, err
	}
	return s.upsertSprintForProject(ctx, projectID, in)
}

func (s *Service) upsertSprintForProject(ctx context.Context, projectID string, in UpsertSprintInput) (Sprint, error) {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.Name = strings.TrimSpace(in.Name)
	in.GoalMd = strings.TrimSpace(in.GoalMd)
	if in.Code != "" && !sprintCodePattern.MatchString(in.Code) {
		return Sprint{}, fault.New(fault.Invalid, "Sprint code must match SPRINT-1")
	}
	if in.Name == "" || len(in.Name) > 140 {
		return Sprint{}, fault.New(fault.Invalid, "Sprint name must be 1-140 characters")
	}
	if in.Status == "" {
		in.Status = "PLANNING"
	}
	if !slices.Contains([]string{"PLANNING", "ACTIVE", "CLOSED"}, in.Status) {
		return Sprint{}, fault.New(fault.Invalid, "Invalid sprint status")
	}
	if in.CapacityPoints == 0 {
		in.CapacityPoints = 20
	}
	if in.CapacityPoints < 0 || in.CapacityPoints > 500 {
		return Sprint{}, fault.New(fault.Invalid, "capacityPoints must be between 0 and 500")
	}
	sp, err := s.Repo.UpsertSprint(ctx, projectID, in)
	if err == nil {
		s.publish(projectID, "sprint.updated", sp.Code, sp.Status+": "+sp.Name)
	}
	return sp, err
}

func (s *Service) UpsertERDEntity(ctx context.Context, userID string, projectID string, in UpsertERDEntityInput) (ERDEntity, error) {
	if _, _, err := s.requireRole(ctx, userID, projectID, MemberRoleOwner, MemberRoleAdmin, MemberRoleMember); err != nil {
		return ERDEntity{}, err
	}
	return s.upsertERDEntityForProject(ctx, projectID, in)
}

func (s *Service) upsertERDEntityForProject(ctx context.Context, projectID string, in UpsertERDEntityInput) (ERDEntity, error) {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.TableName = strings.ToLower(strings.TrimSpace(in.TableName))
	if !erdCodePattern.MatchString(in.Code) {
		return ERDEntity{}, fault.New(fault.Invalid, "ERD code must match ERD-USERS")
	}
	if !tableNamePattern.MatchString(in.TableName) {
		return ERDEntity{}, fault.New(fault.Invalid, "tableName must be lowercase snake_case (2-63 chars)")
	}
	if len(in.Columns) > 80 || len(in.Indexes) > 40 || len(in.Relations) > 40 {
		return ERDEntity{}, fault.New(fault.Invalid, "ERD entity exceeds column/index/relation limits")
	}
	if in.Columns == nil {
		in.Columns = []ERDColumn{}
	}
	if in.Indexes == nil {
		in.Indexes = []ERDIndex{}
	}
	if in.Relations == nil {
		in.Relations = []ERDRelation{}
	}
	for i := range in.Relations {
		card := strings.TrimSpace(in.Relations[i].Cardinality)
		if card == "" {
			card = "1:N"
		}
		if card != "1:1" && card != "1:N" && card != "N:M" {
			return ERDEntity{}, fault.New(fault.Invalid, "Relation cardinality must be 1:1, 1:N, or N:M")
		}
		in.Relations[i].Cardinality = card
	}
	ent, err := s.Repo.UpsertERDEntity(ctx, projectID, in)
	if err == nil {
		s.publish(projectID, "erd.updated", ent.Code, ent.TableName)
	}
	return ent, err
}

func (s *Service) UpsertAPIContract(ctx context.Context, userID string, projectID string, in UpsertAPIContractInput) (APIContract, error) {
	if _, _, err := s.requireRole(ctx, userID, projectID, MemberRoleOwner, MemberRoleAdmin, MemberRoleMember); err != nil {
		return APIContract{}, err
	}
	return s.upsertAPIContractForProject(ctx, projectID, in)
}

func (s *Service) upsertAPIContractForProject(ctx context.Context, projectID string, in UpsertAPIContractInput) (APIContract, error) {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.Method = strings.ToUpper(strings.TrimSpace(in.Method))
	in.Path = strings.TrimSpace(in.Path)
	in.Summary = strings.TrimSpace(in.Summary)
	if !apiCodePattern.MatchString(in.Code) {
		return APIContract{}, fault.New(fault.Invalid, "API contract code must match API-AUTH-LOGIN")
	}
	if !slices.Contains([]string{"GET", "POST", "PUT", "PATCH", "DELETE"}, in.Method) {
		return APIContract{}, fault.New(fault.Invalid, "Invalid HTTP method")
	}
	if in.Path == "" || len(in.Path) > 200 || !strings.HasPrefix(in.Path, "/") {
		return APIContract{}, fault.New(fault.Invalid, "API path must start with / (max 200 chars)")
	}
	if in.Summary == "" || len(in.Summary) > 240 {
		return APIContract{}, fault.New(fault.Invalid, "API summary is required (max 240 chars)")
	}
	if in.AuthPolicy == "" {
		in.AuthPolicy = "SESSION"
	}
	if in.ErrorCodes == nil {
		in.ErrorCodes = []int{}
	}
	api, err := s.Repo.UpsertAPIContract(ctx, projectID, in)
	if err == nil {
		s.publish(projectID, "api.updated", api.Code, api.Method+" "+api.Path)
	}
	return api, err
}

func (s *Service) AcceptADR(ctx context.Context, userID string, projectID string, adrID string, idempotencyKey string) (ADRAcceptOutcome, error) {
	if _, _, err := s.requireRole(ctx, userID, projectID, MemberRoleOwner, MemberRoleAdmin); err != nil {
		return ADRAcceptOutcome{}, err
	}
	out, err := s.Repo.AcceptADRAndApplyImpact(ctx, projectID, adrID, userID, idempotencyKey, "owner", "")
	if err == nil {
		s.publish(projectID, "adr.accepted", out.ADR.Code, fmt.Sprintf("spawned %d refactor tasks", len(out.SpawnedTaskCodes)))
	}
	return out, err
}

func (s *Service) CreateTask(ctx context.Context, userID string, projectID string, in CreateTaskInput) (Task, error) {
	wb, _, err := s.requireRole(ctx, userID, projectID, MemberRoleOwner, MemberRoleAdmin, MemberRoleMember)
	if err != nil {
		return Task{}, err
	}
	return s.createTaskValidated(ctx, wb, in, "owner", "")
}

func resolveAssignee(wb ProjectWorkbench, userID string, label string) (string, string, error) {
	uid := strings.TrimSpace(userID)
	lbl := strings.TrimSpace(label)
	if len(lbl) > 120 {
		return "", "", fault.New(fault.Invalid, "assigneeLabel must be at most 120 characters")
	}
	if uid != "" {
		for _, m := range wb.Members {
			if m.UserID == uid {
				if lbl == "" {
					lbl = m.Email
				}
				return uid, lbl, nil
			}
		}
		return "", "", fault.New(fault.Invalid, "Assignee must be a member of this project")
	}
	if lbl != "" {
		for _, m := range wb.Members {
			if m.Email != "" && strings.EqualFold(m.Email, lbl) {
				return m.UserID, m.Email, nil
			}
		}
	}
	return "", lbl, nil
}

func (s *Service) createTaskValidated(ctx context.Context, wb ProjectWorkbench, in CreateTaskInput, actorLabel string, apiKeyPrefix string) (Task, error) {
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" || len(in.Title) > 240 {
		return Task{}, fault.New(fault.Invalid, "Task title must be 1-240 characters")
	}
	if in.TaskType == "" {
		in.TaskType = "FEATURE"
	}
	if !slices.Contains([]string{"FEATURE", "BUG", "REFACTOR", "DESIGN", "CHORE"}, in.TaskType) {
		return Task{}, fault.New(fault.Invalid, "Invalid taskType")
	}
	if in.Priority == "" {
		in.Priority = "P1"
	}
	if !slices.Contains([]string{"P0", "P1", "P2"}, in.Priority) {
		return Task{}, fault.New(fault.Invalid, "Priority must be P0, P1, or P2")
	}
	if in.Status == "" {
		in.Status = "BACKLOG"
	}
	if !slices.Contains([]string{"BACKLOG", "READY"}, in.Status) {
		return Task{}, fault.New(fault.Invalid, "Initial status must be BACKLOG or READY")
	}
	if in.Status == "READY" && strings.TrimSpace(in.AcceptanceCriteriaMd) == "" && len(in.FrCodes) == 0 {
		return Task{}, fault.New(fault.Invalid, "Definition of Ready requires acceptance criteria or a linked FR-* code")
	}
	for _, code := range in.AdrCodes {
		for _, a := range wb.ADRs {
			if a.Code == code && a.Status == "SUPERSEDED" {
				return Task{}, fault.New(fault.Invalid, fmt.Sprintf("Cannot bind new task to SUPERSEDED ADR %s", code))
			}
		}
	}
	uid, lbl, err := resolveAssignee(wb, in.AssigneeUserID, in.AssigneeLabel)
	if err != nil {
		return Task{}, err
	}
	if in.StoryPoints < 0 || in.StoryPoints > 100 {
		return Task{}, fault.New(fault.Invalid, "storyPoints must be between 0 and 100")
	}
	if len(in.DependsOnCodes) > 0 {
		if err = detectDependencyCycle(wb.Tasks, "", in.DependsOnCodes); err != nil {
			return Task{}, err
		}
	}
	in.AssigneeUserID = uid
	in.AssigneeLabel = lbl
	in.EpicCode = strings.ToUpper(strings.TrimSpace(in.EpicCode))
	in.SprintCode = strings.ToUpper(strings.TrimSpace(in.SprintCode))
	in.DependsOnCodes = dedupStrings(in.DependsOnCodes)
	in.ErdCodes = dedupStrings(in.ErdCodes)
	in.ApiCodes = dedupStrings(in.ApiCodes)
	if in.Labels, err = sanitizeStringList(in.Labels, 20, 40, "labels"); err != nil {
		return Task{}, err
	}
	if len(in.DodChecklist) == 0 && len(wb.Project.DefaultDodTemplate) > 0 {
		defaults := make([]ChecklistItem, 0, len(wb.Project.DefaultDodTemplate))
		for idx, label := range wb.Project.DefaultDodTemplate {
			defaults = append(defaults, ChecklistItem{
				ID:    fmt.Sprintf("dod-%d", idx+1),
				Label: label,
				Done:  false,
			})
		}
		in.DodChecklist = defaults
	}
	created, err := s.Repo.CreateTask(ctx, wb.Project.ID, in, actorLabel, apiKeyPrefix)
	if err == nil {
		s.publish(wb.Project.ID, "task.created", created.Code, created.Title)
	}
	return created, err
}

func (s *Service) TransitionTask(ctx context.Context, userID string, projectID string, taskID string, in TransitionTaskInput) (Task, error) {
	wb, role, err := s.requireRole(ctx, userID, projectID, MemberRoleOwner, MemberRoleAdmin, MemberRoleMember)
	if err != nil {
		return Task{}, err
	}
	in.ActorScope = "user:" + userID
	in.ActorIsAdmin = role == MemberRoleOwner || role == MemberRoleAdmin
	return s.transitionTaskValidated(ctx, wb, taskID, in)
}

func (s *Service) ListTaskComments(ctx context.Context, userID string, projectID string, taskCodeOrID string) ([]TaskComment, error) {
	if _, err := s.Repo.GetWorkbench(ctx, userID, projectID); err != nil {
		return nil, err
	}
	return s.Repo.ListTaskComments(ctx, projectID, taskCodeOrID)
}

func (s *Service) AddTaskComment(ctx context.Context, userID string, projectID string, taskCodeOrID string, in AddTaskCommentInput) (TaskComment, error) {
	if _, _, err := s.requireRole(ctx, userID, projectID, MemberRoleOwner, MemberRoleAdmin, MemberRoleMember); err != nil {
		return TaskComment{}, err
	}
	in.AuthorUserID = userID
	return s.addTaskCommentForProject(ctx, projectID, taskCodeOrID, in)
}

func (s *Service) addTaskCommentForProject(ctx context.Context, projectID string, taskCodeOrID string, in AddTaskCommentInput) (TaskComment, error) {
	in.BodyMd = strings.TrimSpace(in.BodyMd)
	if in.BodyMd == "" || len(in.BodyMd) > 4000 {
		return TaskComment{}, fault.New(fault.Invalid, "Comment bodyMd must be 1-4000 characters")
	}
	in.Kind = strings.ToUpper(strings.TrimSpace(in.Kind))
	if in.Kind == "" {
		in.Kind = "COMMENT"
	}
	if !slices.Contains(allowedCommentKinds, in.Kind) {
		return TaskComment{}, fault.New(fault.Invalid, "Invalid comment kind")
	}
	in.AuthorLabel = strings.TrimSpace(in.AuthorLabel)
	if in.AuthorLabel == "" {
		in.AuthorLabel = "member"
	}
	if len(in.AuthorLabel) > 120 {
		in.AuthorLabel = in.AuthorLabel[:120]
	}
	comment, err := s.Repo.AddTaskComment(ctx, projectID, taskCodeOrID, in)
	if err == nil {
		s.publish(projectID, "task.commented", comment.TaskCode, comment.Kind)
	}
	return comment, err
}

func (s *Service) transitionTaskValidated(ctx context.Context, wb ProjectWorkbench, taskID string, in TransitionTaskInput) (Task, error) {
	in.Status = strings.ToUpper(strings.TrimSpace(in.Status))
	if !slices.Contains([]string{"BACKLOG", "READY", "IN_PROGRESS", "BLOCKED", "IN_REVIEW", "DONE", "CANCELLED"}, in.Status) {
		return Task{}, fault.New(fault.Invalid, "Invalid target status")
	}
	if isColumnDisabled(wb.Project.ColumnConfig, in.Status) {
		return Task{}, fault.New(fault.Duplicate, "COLUMN_DISABLED: column "+in.Status+" is disabled in project columnConfig; refresh latest board policy")
	}
	if err := validatePlacement(in.Placement); err != nil {
		return Task{}, err
	}
	in.IdempotencyKey = strings.TrimSpace(in.IdempotencyKey)
	if len(in.IdempotencyKey) > 120 {
		return Task{}, fault.New(fault.Invalid, "idempotencyKey must be at most 120 characters")
	}
	in.BlockedReason = strings.TrimSpace(in.BlockedReason)
	if len(in.BlockedReason) > 500 {
		return Task{}, fault.New(fault.Invalid, "blockedReason must be at most 500 characters")
	}
	in.TransitionReason = strings.TrimSpace(in.TransitionReason)
	if len(in.TransitionReason) > 500 {
		return Task{}, fault.New(fault.Invalid, "transitionReason must be at most 500 characters")
	}
	if in.UpdateTaskType {
		in.TaskType = strings.ToUpper(strings.TrimSpace(in.TaskType))
		if !slices.Contains([]string{"FEATURE", "BUG", "REFACTOR", "DESIGN", "CHORE"}, in.TaskType) {
			return Task{}, fault.New(fault.Invalid, "Invalid taskType")
		}
	}
	if in.UpdatePriority {
		in.Priority = strings.ToUpper(strings.TrimSpace(in.Priority))
		if !slices.Contains([]string{"P0", "P1", "P2"}, in.Priority) {
			return Task{}, fault.New(fault.Invalid, "Priority must be P0, P1, or P2")
		}
	}
	if !in.ClearAssignee && (in.AssigneeUserID != "" || in.AssigneeLabel != "") {
		uid, lbl, rErr := resolveAssignee(wb, in.AssigneeUserID, in.AssigneeLabel)
		if rErr != nil {
			return Task{}, rErr
		}
		in.AssigneeUserID = uid
		in.AssigneeLabel = lbl
	}
	if in.UpdateReviewerLabel {
		in.ReviewerLabel = strings.TrimSpace(in.ReviewerLabel)
		if len(in.ReviewerLabel) > 120 {
			return Task{}, fault.New(fault.Invalid, "reviewerLabel must be at most 120 characters")
		}
	}
	if in.UpdateStoryPoints && (in.StoryPoints < 0 || in.StoryPoints > 100) {
		return Task{}, fault.New(fault.Invalid, "storyPoints must be between 0 and 100")
	}
	if in.UpdateTitle {
		in.Title = strings.TrimSpace(in.Title)
		if in.Title == "" || len(in.Title) > 240 {
			return Task{}, fault.New(fault.Invalid, "Task title must be 1-240 characters")
		}
	}
	if in.UpdateDescriptionMd {
		in.DescriptionMd = strings.TrimSpace(in.DescriptionMd)
		if len(in.DescriptionMd) > 12000 {
			return Task{}, fault.New(fault.Invalid, "descriptionMd must be at most 12000 characters")
		}
	}
	if in.UpdateAcceptanceCriteriaMd {
		in.AcceptanceCriteriaMd = strings.TrimSpace(in.AcceptanceCriteriaMd)
		if len(in.AcceptanceCriteriaMd) > 12000 {
			return Task{}, fault.New(fault.Invalid, "acceptanceCriteriaMd must be at most 12000 characters")
		}
	}
	if in.UpdateLabels {
		var lErr error
		if in.Labels, lErr = sanitizeStringList(in.Labels, 20, 40, "labels"); lErr != nil {
			return Task{}, lErr
		}
	}
	for _, f := range in.TouchedFiles {
		if err := validateRepoRelativePath(f); err != nil {
			return Task{}, err
		}
	}
	if isFabricatedEvidence(in.TouchedFiles, in.VerificationSummary) {
		return Task{}, fault.New(fault.Invalid, "INVALID_IMPLEMENTATION_RECEIPT: fabricated default evidence is not allowed; supply real touchedFiles and verificationSummary")
	}
	if in.UpdateFrCodes {
		in.FrCodes = normalizeUpperCodes(in.FrCodes)
	}
	if in.UpdateAdrCodes {
		in.AdrCodes = normalizeUpperCodes(in.AdrCodes)
		for _, code := range in.AdrCodes {
			for _, a := range wb.ADRs {
				if a.Code == code && a.Status == "SUPERSEDED" {
					return Task{}, fault.New(fault.Invalid, fmt.Sprintf("Cannot link task to SUPERSEDED ADR %s", code))
				}
			}
		}
	}
	if in.UpdateMockupCodes {
		in.MockupCodes = normalizeUpperCodes(in.MockupCodes)
	}
	if in.UpdateErdCodes {
		in.ErdCodes = normalizeUpperCodes(in.ErdCodes)
	}
	if in.UpdateApiCodes {
		in.ApiCodes = normalizeUpperCodes(in.ApiCodes)
	}
	var current *Task
	upper := strings.ToUpper(strings.TrimSpace(taskID))
	for i := range wb.Tasks {
		if wb.Tasks[i].ID == taskID || wb.Tasks[i].Code == upper {
			current = &wb.Tasks[i]
			break
		}
	}
	if current != nil {
		nextDeps := current.DependsOnCodes
		if in.UpdateDependsOn {
			nextDeps = normalizeUpperCodes(in.DependsOnCodes)
			if err := detectDependencyCycle(wb.Tasks, current.Code, nextDeps); err != nil {
				return Task{}, err
			}
			in.DependsOnCodes = nextDeps
		}
		if current.Status == "BLOCKED" && (in.Status == "IN_REVIEW" || in.Status == "DONE") {
			return Task{}, fault.New(fault.Duplicate, "Task is BLOCKED ("+current.BlockedReason+"); unblock to READY or IN_PROGRESS before review/completion")
		}
		if in.Status == "BLOCKED" {
			effectiveBlockReason := in.BlockedReason
			if effectiveBlockReason == "" && current.Status == "BLOCKED" {
				effectiveBlockReason = current.BlockedReason
			}
			if effectiveBlockReason == "" {
				return Task{}, fault.New(fault.Invalid, "BLOCKED_REASON_REQUIRED: blockedReason is mandatory when moving a task to BLOCKED")
			}
			in.BlockedReason = effectiveBlockReason
		}
		if current.Status == "DONE" && in.Status != "DONE" && in.Status != "CANCELLED" {
			reason := in.TransitionReason
			if reason == "" && in.Status == "BLOCKED" {
				reason = in.BlockedReason
			}
			if reason == "" {
				return Task{}, fault.New(fault.Invalid, "REOPEN_REASON_REQUIRED: transitionReason is mandatory when reopening a DONE task")
			}
		}
		if current.Status == "IN_REVIEW" && in.Status == "IN_PROGRESS" && in.TransitionReason == "" {
			return Task{}, fault.New(fault.Invalid, "REVISION_REASON_REQUIRED: transitionReason is mandatory when requesting revision from IN_REVIEW to IN_PROGRESS")
		}
		if in.Status == "IN_PROGRESS" || in.Status == "IN_REVIEW" || in.Status == "DONE" {
			if unmet := unmetDependencies(wb.Tasks, nextDeps); len(unmet) > 0 {
				return Task{}, fault.New(fault.Duplicate, "BLOCKED_BY_DEPENDENCIES: complete "+strings.Join(unmet, ", ")+" first")
			}
		}
		if wb.Project.PolicyProfile == PolicyProfileStagedApproval && (in.Status == "IN_PROGRESS" || in.Status == "DONE") && current.Status != in.Status {
			stale := []string{}
			for _, ap := range wb.Approvals {
				if ap.Status != ApprovalStatusStale {
					continue
				}
				if ap.ArtifactKind == ApprovalKindMockup && slices.Contains(current.MockupCodes, ap.ArtifactCode) {
					stale = append(stale, ap.ArtifactKind+":"+ap.ArtifactCode)
				} else if ap.ArtifactKind == ApprovalKindERD && slices.Contains(current.ErdCodes, ap.ArtifactCode) {
					stale = append(stale, ap.ArtifactKind+":"+ap.ArtifactCode)
				} else if ap.ArtifactKind == ApprovalKindDocument {
					stale = append(stale, ap.ArtifactKind+":"+ap.ArtifactCode)
				}
			}
			if len(stale) > 0 {
				return Task{}, fault.New(fault.Duplicate, "STALE_APPROVAL: human re-approval required for "+strings.Join(dedupStrings(stale), ", "))
			}
		}
		if (in.Status == "IN_REVIEW" || in.Status == "DONE") && current.Status != in.Status {
			effFiles := current.TouchedFiles
			if len(in.TouchedFiles) > 0 {
				effFiles = in.TouchedFiles
			}
			effSummary := strings.TrimSpace(current.VerificationSummary)
			if strings.TrimSpace(in.VerificationSummary) != "" {
				effSummary = strings.TrimSpace(in.VerificationSummary)
			}
			if len(effFiles) == 0 || effSummary == "" {
				return Task{}, fault.New(fault.Invalid, "INVALID_IMPLEMENTATION_RECEIPT: touchedFiles and verificationSummary are mandatory for IN_REVIEW/DONE")
			}
			if isFabricatedEvidence(effFiles, effSummary) {
				return Task{}, fault.New(fault.Invalid, "INVALID_IMPLEMENTATION_RECEIPT: existing placeholder evidence must be replaced with real touchedFiles and verificationSummary")
			}
		}
		if in.Status == "DONE" {
			checklist := current.DodChecklist
			if in.UpdateDodChecklist {
				checklist = in.DodChecklist
			}
			for _, item := range checklist {
				if !item.Done {
					return Task{}, fault.New(fault.Invalid, "DOD_INCOMPLETE: check all Definition of Done items before DONE ("+item.Label+")")
				}
			}
		}
	}
	if in.UpdateEpicCode {
		in.EpicCode = strings.ToUpper(strings.TrimSpace(in.EpicCode))
	}
	if in.UpdateSprintCode {
		in.SprintCode = strings.ToUpper(strings.TrimSpace(in.SprintCode))
	}
	if in.ActorLabel == "" {
		in.ActorLabel = "owner"
	}
	if in.ActorScope == "" {
		in.ActorScope = "actor:" + in.ActorLabel
	}
	updated, err := s.Repo.TransitionTask(ctx, wb.Project.ID, taskID, in)
	if err == nil {
		s.publish(wb.Project.ID, "task.updated", updated.Code, updated.Status)
	}
	return updated, err
}

func normalizeUpperCodes(items []string) []string {
	out := make([]string, 0, len(items))
	for _, raw := range items {
		up := strings.ToUpper(strings.TrimSpace(raw))
		if up != "" {
			out = append(out, up)
		}
	}
	return dedupStrings(out)
}

func (s *Service) GetTaskCapsule(ctx context.Context, ownerUserID string, projectID string, taskCodeOrID string) (TaskCapsule, error) {
	wb, err := s.Repo.GetWorkbench(ctx, ownerUserID, projectID)
	if err != nil {
		return TaskCapsule{}, err
	}
	return buildCapsuleFromWorkbench(wb, taskCodeOrID)
}

func buildCapsuleFromWorkbench(wb ProjectWorkbench, taskCodeOrID string) (TaskCapsule, error) {
	var target *Task
	upper := strings.ToUpper(strings.TrimSpace(taskCodeOrID))
	for i := range wb.Tasks {
		if wb.Tasks[i].ID == taskCodeOrID || wb.Tasks[i].Code == upper {
			target = &wb.Tasks[i]
			break
		}
	}
	if target == nil {
		return TaskCapsule{}, fault.New(fault.Missing, "Task not found")
	}
	activeADRs := []ADR{}
	excluded := []string{}
	for _, a := range wb.ADRs {
		linked := len(target.AdrCodes) == 0 || slices.Contains(target.AdrCodes, a.Code)
		if a.Status == "ACCEPTED" && linked {
			activeADRs = append(activeADRs, a)
		} else if a.Status == "SUPERSEDED" || a.Status == "DEPRECATED" {
			excluded = append(excluded, a.Code)
		}
	}
	reqs := []RequirementNode{}
	for _, r := range wb.Requirements {
		if slices.Contains(target.FrCodes, r.Code) {
			reqs = append(reqs, r)
		}
	}
	mockups := []MockupArtifact{}
	for _, mk := range wb.Mockups {
		if mk.LifecycleStatus == MockupLifecycleArchived {
			continue
		}
		if slices.Contains(target.MockupCodes, mk.Code) {
			mockups = append(mockups, mk)
		}
	}
	erds := []ERDEntity{}
	for _, e := range wb.ERDEntities {
		if slices.Contains(target.ErdCodes, e.Code) {
			erds = append(erds, e)
		}
	}
	apis := []APIContract{}
	for _, a := range wb.APIContracts {
		if slices.Contains(target.ApiCodes, a.Code) {
			apis = append(apis, a)
		}
	}
	capsule := TaskCapsule{
		Task:                   *target,
		ActiveADRs:             activeADRs,
		ExcludedSupersededADRs: excluded,
		Requirements:           reqs,
		Mockups:                mockups,
		ERDEntities:            erds,
		APIContracts:           apis,
		BlockedByDependencies:  unmetDependencies(wb.Tasks, target.DependsOnCodes),
	}
	raw, _ := json.Marshal(capsule)
	if len(raw) > MaxCapsuleBytes {
		for i := range capsule.ActiveADRs {
			if len(capsule.ActiveADRs[i].ContextMd) > 600 {
				capsule.ActiveADRs[i].ContextMd = capsule.ActiveADRs[i].ContextMd[:600] + " ...[truncated — call read_spec_document]"
			}
		}
		raw, _ = json.Marshal(capsule)
	}
	capsule.PayloadBytes = len(raw)
	return capsule, nil
}

func (s *Service) CreateAPIKey(ctx context.Context, userID string, projectID string, name string, scopes []string, expiresInDays int) (CreateAPIKeyResult, error) {
	if _, _, err := s.requireRole(ctx, userID, projectID, MemberRoleOwner, MemberRoleAdmin); err != nil {
		return CreateAPIKeyResult{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 {
		return CreateAPIKeyResult{}, fault.New(fault.Invalid, "API key name must be 1-100 characters")
	}
	if len(scopes) == 0 {
		return CreateAPIKeyResult{}, fault.New(fault.Invalid, "Select at least one scope")
	}
	cleanScopes := dedupStrings(scopes)
	for _, sc := range cleanScopes {
		if _, ok := AllowedScopes[sc]; !ok {
			return CreateAPIKeyResult{}, fault.New(fault.Invalid, "Unknown MCP scope: "+sc)
		}
	}
	prefixRand, err := randomAlphaNum(8)
	if err != nil {
		return CreateAPIKeyResult{}, fault.New(fault.Internal, "CSPRNG failure")
	}
	secretRand, err := randomAlphaNum(32)
	if err != nil {
		return CreateAPIKeyResult{}, fault.New(fault.Internal, "CSPRNG failure")
	}
	prefix := "mk_live_" + prefixRand
	plaintext := prefix + "_" + secretRand
	hash := s.hashAPIKey(plaintext)
	var exp *time.Time
	if expiresInDays > 0 {
		if expiresInDays > 3650 {
			return CreateAPIKeyResult{}, fault.New(fault.Invalid, "Expiration cannot exceed 3650 days")
		}
		t := time.Now().UTC().Add(time.Duration(expiresInDays) * 24 * time.Hour)
		exp = &t
	}
	view, err := s.Repo.CreateAPIKey(ctx, projectID, userID, name, prefix, hash, cleanScopes, exp)
	if err != nil {
		return CreateAPIKeyResult{}, err
	}
	return CreateAPIKeyResult{Key: view, PlaintextKey: plaintext}, nil
}

func (s *Service) RevokeAPIKey(ctx context.Context, userID string, projectID string, keyID string) error {
	if _, _, err := s.requireRole(ctx, userID, projectID, MemberRoleOwner, MemberRoleAdmin); err != nil {
		return err
	}
	return s.Repo.RevokeAPIKey(ctx, projectID, keyID)
}

func (s *Service) SyncGitCommits(ctx context.Context, projectID string, commits []GitCommitInput, actorLabel string, apiKeyPrefix string) (GitSyncResult, error) {
	if len(commits) == 0 || len(commits) > 50 {
		return GitSyncResult{}, fault.New(fault.Invalid, "commits must contain between 1 and 50 entries")
	}
	for i := range commits {
		sha := strings.TrimSpace(commits[i].SHA)
		if !commitSHAPattern.MatchString(sha) {
			return GitSyncResult{}, fault.New(fault.Invalid, "Each commit sha must be 7-64 hexadecimal characters")
		}
		commits[i].SHA = strings.ToLower(sha)
		commits[i].Author = strings.TrimSpace(commits[i].Author)
		if len(commits[i].Author) > 120 {
			return GitSyncResult{}, fault.New(fault.Invalid, "Commit author must be at most 120 characters")
		}
		commits[i].Message = strings.TrimSpace(commits[i].Message)
		if commits[i].Message == "" || len(commits[i].Message) > 1000 {
			return GitSyncResult{}, fault.New(fault.Invalid, "Commit message must be 1-1000 characters")
		}
		if len(commits[i].ChangedFiles) > 100 {
			return GitSyncResult{}, fault.New(fault.Invalid, "changedFiles must contain at most 100 entries per commit")
		}
		for _, f := range commits[i].ChangedFiles {
			if err := validateRepoRelativePath(f); err != nil {
				return GitSyncResult{}, err
			}
		}
	}
	return s.Repo.SyncGitCommits(ctx, projectID, commits, actorLabel, apiKeyPrefix)
}

func validateRepoRelativePath(f string) error {
	if strings.ContainsRune(f, '\x00') {
		return fault.New(fault.Invalid, "File path must not contain null bytes")
	}
	norm := strings.ReplaceAll(strings.TrimSpace(f), "\\", "/")
	if norm == "" {
		return fault.New(fault.Invalid, "File path must not be empty")
	}
	cleaned := path.Clean(norm)
	if path.IsAbs(cleaned) || strings.HasPrefix(cleaned, "../") || cleaned == ".." || strings.Contains(cleaned, ":") {
		return fault.New(fault.Invalid, "File paths must be relative repository paths without .. traversal")
	}
	return nil
}

func (s *Service) ExportProgressMarkdown(ctx context.Context, userID string, projectID string) (ProgressMarkdownResult, error) {
	wb, err := s.Repo.GetWorkbench(ctx, userID, projectID)
	if err != nil {
		return ProgressMarkdownResult{}, err
	}
	return buildProgressMarkdown(wb), nil
}

func (s *Service) exportProgressMarkdownForProject(ctx context.Context, projectID string) (ProgressMarkdownResult, error) {
	wb, err := s.Repo.GetWorkbenchForProject(ctx, projectID)
	if err != nil {
		return ProgressMarkdownResult{}, err
	}
	return buildProgressMarkdown(wb), nil
}

func buildProgressMarkdown(wb ProjectWorkbench) ProgressMarkdownResult {
	now := time.Now().UTC()
	counts := map[string]int{
		"BACKLOG":     0,
		"READY":       0,
		"IN_PROGRESS": 0,
		"BLOCKED":     0,
		"IN_REVIEW":   0,
		"DONE":        0,
		"CANCELLED":   0,
	}
	for _, t := range wb.Tasks {
		counts[t.Status]++
	}
	activeADRs := []ADR{}
	for _, a := range wb.ADRs {
		if a.Status == "ACCEPTED" {
			activeADRs = append(activeADRs, a)
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# PROGRESS — %s (%s)\n\n", wb.Project.Name, wb.Project.Code)
	fmt.Fprintf(&b, "> Generated: %s\n", now.Format(time.RFC3339))
	fmt.Fprintf(&b, "> Sumber kebenaran: Mini Kanban (zero API keys/secrets exported)\n\n")

	b.WriteString("## Ringkasan Status\n\n")
	fmt.Fprintf(&b, "| BACKLOG | READY | IN_PROGRESS | BLOCKED | IN_REVIEW | DONE | CANCELLED |\n")
	fmt.Fprintf(&b, "| --- | --- | --- | --- | --- | --- | --- |\n")
	fmt.Fprintf(&b, "| %d | %d | %d | %d | %d | %d | %d |\n\n",
		counts["BACKLOG"], counts["READY"], counts["IN_PROGRESS"], counts["BLOCKED"], counts["IN_REVIEW"], counts["DONE"], counts["CANCELLED"])

	b.WriteString("## Agile Scrum, ERD & API Summary\n\n")
	fmt.Fprintf(&b, "- Active Sprint: `%s` | Story Points: `%d / %d` done (`%d` remaining)\n",
		orDash(wb.Metrics.ActiveSprintCode), wb.Metrics.CompletedPoints, wb.Metrics.TotalPoints, wb.Metrics.RemainingPoints)
	fmt.Fprintf(&b, "- Epics: `%d` | Sprints: `%d` | ERD Entities: `%d` | API Contracts: `%d`\n",
		len(wb.Epics), len(wb.Sprints), len(wb.ERDEntities), len(wb.APIContracts))
	fmt.Fprintf(&b, "- Avg Cycle Time: `%.1fh` | REFACTOR Ratio: `%.1f%%` | RTM Verified Coverage: `%.1f%%`\n\n",
		wb.Metrics.AvgCycleTimeHrs, wb.Metrics.RefactorRatioPct, wb.Metrics.RtmCoveragePct)

	b.WriteString("## Anggota Proyek\n\n")
	if len(wb.Members) == 0 {
		b.WriteString("- Belum ada anggota tercatat.\n")
	} else {
		for _, m := range wb.Members {
			label := m.Email
			if label == "" {
				label = m.UserID
			}
			fmt.Fprintf(&b, "- `%s` — **%s**\n", label, m.MemberRole)
		}
	}
	b.WriteString("\n")

	b.WriteString("## ADR Aktif (ACCEPTED)\n\n")
	if len(activeADRs) == 0 {
		b.WriteString("- Belum ada ADR yang berstatus ACCEPTED.\n")
	} else {
		for _, a := range activeADRs {
			fmt.Fprintf(&b, "- **%s**: %s\n", a.Code, a.Title)
		}
	}
	b.WriteString("\n")

	b.WriteString("## Papan Tugas Aktif\n\n")
	if len(wb.Tasks) == 0 {
		b.WriteString("- Belum ada tugas.\n")
	} else {
		b.WriteString("| Kode | Status | Tipe | Assignee | Judul | ADR | Commit |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- | --- |\n")
		for _, t := range wb.Tasks {
			assignee := t.AssigneeLabel
			if assignee == "" {
				assignee = "-"
			}
			adrList := "-"
			if len(t.AdrCodes) > 0 {
				adrList = strings.Join(t.AdrCodes, ", ")
			}
			sha := "-"
			if t.GitCommitSha != "" {
				sha = t.GitCommitSha[:min(7, len(t.GitCommitSha))]
			}
			title := strings.ReplaceAll(t.Title, "|", "/")
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | `%s` |\n",
				t.Code, t.Status, t.TaskType, assignee, title, adrList, sha)
		}
	}
	b.WriteString("\n")

	return ProgressMarkdownResult{
		ProjectCode:    wb.Project.Code,
		Markdown:       b.String(),
		GeneratedAt:    now,
		ActiveADRCount: len(activeADRs),
		TaskCounts:     counts,
	}
}

func (s *Service) AuthenticateAPIKey(ctx context.Context, authHeader string) (*APIKeyView, error) {
	raw := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	parts := strings.Split(raw, "_")
	if len(parts) != 4 || parts[0] != "mk" || parts[1] != "live" || len(parts[2]) != 8 || len(parts[3]) < 16 {
		return nil, fault.New(fault.Unauthorized, "Malformed MCP API key")
	}
	prefix := "mk_live_" + parts[2]
	stored, err := s.Repo.FindAPIKeyByPrefix(ctx, prefix)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	if stored.View.RevokedAt != nil {
		return nil, fault.New(fault.Unauthorized, "API_KEY_REVOKED")
	}
	if stored.View.ExpiresAt != nil && !stored.View.ExpiresAt.After(now) {
		return nil, fault.New(fault.Unauthorized, "API_KEY_EXPIRED")
	}
	expectedBytes, decErr := hex.DecodeString(stored.SecretHash)
	candidateBytes, _ := hex.DecodeString(s.hashAPIKey(raw))
	if decErr != nil || !hmac.Equal(expectedBytes, candidateBytes) {
		return nil, fault.New(fault.Unauthorized, "Invalid MCP API key")
	}
	_ = s.Repo.TouchAPIKeyUsage(ctx, stored.View.ID, now)
	return &stored.View, nil
}

func (s *Service) hashAPIKey(raw string) string {
	mac := hmac.New(sha256.New, s.Pepper)
	_, _ = mac.Write([]byte(raw))
	return hex.EncodeToString(mac.Sum(nil))
}

func randomAlphaNum(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	out := make([]byte, n)
	for i, b := range buf {
		out[i] = keyAlphabet[int(b)%len(keyAlphabet)]
	}
	return string(out), nil
}

func computeImpactPreview(newADR ADR, oldADR ADR, tasks []Task) ADRImpactPreview {
	preview := ADRImpactPreview{
		NewADRCode:    newADR.Code,
		OldADRCode:    oldADR.Code,
		TouchedFiles:  []string{},
		ImpactedTasks: []ImpactTaskItem{},
	}
	files := map[string]struct{}{}
	for _, t := range tasks {
		if !slices.Contains(t.AdrCodes, oldADR.Code) {
			continue
		}
		action := "NONE"
		switch t.Status {
		case "DONE", "IN_REVIEW":
			preview.RefactorToSpawn++
			action = "AUTO_SPAWN_REFACTOR_TO_BACKLOG"
		case "IN_PROGRESS":
			preview.WipToBlock++
			action = "BLOCK_ACTIVE_WIP"
		case "BACKLOG", "READY":
			preview.ReadyToRelink++
			action = "RELINK_TO_NEW_ADR"
		}
		for _, f := range t.TouchedFiles {
			if _, seen := files[f]; !seen {
				files[f] = struct{}{}
				preview.TouchedFiles = append(preview.TouchedFiles, f)
			}
		}
		preview.ImpactedTasks = append(preview.ImpactedTasks, ImpactTaskItem{
			TaskCode:     t.Code,
			Title:        t.Title,
			PriorStatus:  t.Status,
			PlannedAct:   action,
			TouchedFiles: append([]string{}, t.TouchedFiles...),
		})
	}
	return preview
}

func dedupStrings(items []string) []string {
	seen := map[string]struct{}{}
	out := []string{}
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; !ok {
			seen[trimmed] = struct{}{}
			out = append(out, trimmed)
		}
	}
	return out
}

func replaceCode(codes []string, oldCode string, newCode string) []string {
	out := make([]string, 0, len(codes))
	for _, c := range codes {
		if c == oldCode {
			out = append(out, newCode)
		} else {
			out = append(out, c)
		}
	}
	return dedupStrings(out)
}

func orDash(v string) string {
	if strings.TrimSpace(v) == "" {
		return "-"
	}
	return v
}
