package kanban

import (
	"context"
	"encoding/json"
	"time"
)

const (
	ScopeReadSpecs      = "read:specs"
	ScopeReadTasks      = "read:tasks"
	ScopeAgentImplement = "agent:implement"
	ScopeAgentArchitect = "agent:architect"
	ScopeApproveADR     = "approve:adr"

	MemberRoleOwner  = "OWNER"
	MemberRoleAdmin  = "ADMIN"
	MemberRoleMember = "MEMBER"
	MemberRoleViewer = "VIEWER"
)

var AllowedMemberRoles = map[string]struct{}{
	MemberRoleOwner:  {},
	MemberRoleAdmin:  {},
	MemberRoleMember: {},
	MemberRoleViewer: {},
}

type ProjectMember struct {
	ProjectID  string    `json:"projectId"`
	UserID     string    `json:"userId"`
	Email      string    `json:"email"`
	MemberRole string    `json:"memberRole"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

var AllowedScopes = map[string]struct{}{
	ScopeReadSpecs:      {},
	ScopeReadTasks:      {},
	ScopeAgentImplement: {},
	ScopeAgentArchitect: {},
	ScopeApproveADR:     {},
}

type Project struct {
	ID                  string             `json:"id"`
	OwnerUserID         string             `json:"ownerUserId"`
	Code                string             `json:"code"`
	Name                string             `json:"name"`
	Description         string             `json:"description"`
	WipLimit            int                `json:"wipLimit"`
	FigcraftDir         string             `json:"figcraftDir"`
	RequireFigcraftOnUI bool               `json:"requireFigcraftOnUi"`
	RepoURL             string             `json:"repoUrl"`
	DefaultBranch       string             `json:"defaultBranch"`
	DefaultDodTemplate  []string           `json:"defaultDodTemplate"`
	LeaseTTLMinutes     int                `json:"leaseTtlMinutes"`
	CustomLabels        []string           `json:"customLabels"`
	PolicyProfile       string             `json:"policyProfile"`
	BatchPolicy         BatchPolicy        `json:"batchPolicy"`
	ColumnConfig        []ColumnConfigItem `json:"columnConfig"`
	OrderVersion        int64              `json:"orderVersion"`
	TaskCount           int                `json:"taskCount"`
	ActiveADRs          int                `json:"activeAdrs"`
	DriftCount          int                `json:"driftCount"`
	CreatedAt           time.Time          `json:"createdAt"`
	UpdatedAt           time.Time          `json:"updatedAt"`
}

type SpecDocument struct {
	ID             string    `json:"id"`
	ProjectID      string    `json:"projectId"`
	DocType        string    `json:"docType"`
	Slug           string    `json:"slug"`
	Title          string    `json:"title"`
	CurrentVersion int       `json:"currentVersion"`
	ContentMd      string    `json:"contentMd"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type RequirementNode struct {
	ID           string    `json:"id"`
	ProjectID    string    `json:"projectId"`
	Code         string    `json:"code"`
	Title        string    `json:"title"`
	Priority     string    `json:"priority"`
	Status       string    `json:"status"`
	InvariantsMd string    `json:"invariantsMd"`
	GherkinAc    string    `json:"gherkinAc"`
	Version      int       `json:"version"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type ADROption struct {
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Chosen  bool   `json:"chosen"`
}

type ADR struct {
	ID                string      `json:"id"`
	ProjectID         string      `json:"projectId"`
	Code              string      `json:"code"`
	Title             string      `json:"title"`
	Status            string      `json:"status"`
	Version           int         `json:"version"`
	SupersedesAdrID   string      `json:"supersedesAdrId"`
	SupersededByAdrID string      `json:"supersededByAdrId"`
	ContextMd         string      `json:"contextMd"`
	OptionsConsidered []ADROption `json:"optionsConsidered"`
	DecisionMd        string      `json:"decisionMd"`
	ConsequencesMd    string      `json:"consequencesMd"`
	UpdatedAt         time.Time   `json:"updatedAt"`
}

type MockupArtifact struct {
	ID              string            `json:"id"`
	ProjectID       string            `json:"projectId"`
	Code            string            `json:"code"`
	Title           string            `json:"title"`
	AssetKind       string            `json:"assetKind"`
	LifecycleStatus string            `json:"lifecycleStatus"`
	FigcraftPath    string            `json:"figcraftPath"`
	FigcraftPage    string            `json:"figcraftPage"`
	FigcraftNodeID  string            `json:"figcraftNodeId"`
	FigcraftURI     string            `json:"figcraftUri"`
	ExternalURL     string            `json:"externalUrl"`
	UIStateContract map[string]string `json:"uiStateContract"`
	Version         int               `json:"version"`
	UpdatedAt       time.Time         `json:"updatedAt"`
}

type Task struct {
	ID                   string          `json:"id"`
	ProjectID            string          `json:"projectId"`
	Code                 string          `json:"code"`
	TaskType             string          `json:"taskType"`
	Title                string          `json:"title"`
	DescriptionMd        string          `json:"descriptionMd"`
	AcceptanceCriteriaMd string          `json:"acceptanceCriteriaMd"`
	Status               string          `json:"status"`
	Priority             string          `json:"priority"`
	DriftStatus          string          `json:"driftStatus"`
	BlockedReason        string          `json:"blockedReason"`
	Version              int             `json:"version"`
	Position             int64           `json:"position"`
	ReopenCount          int             `json:"reopenCount"`
	StatusChangedAt      time.Time       `json:"statusChangedAt"`
	ReviewerLabel        string          `json:"reviewerLabel"`
	ClaimedByAgent       string          `json:"claimedByAgent"`
	ClaimedAPIKeyID      string          `json:"-"`
	LeaseExpiresAt       *time.Time      `json:"leaseExpiresAt,omitempty"`
	AssigneeUserID       string          `json:"assigneeUserId"`
	AssigneeLabel        string          `json:"assigneeLabel"`
	EpicCode             string          `json:"epicCode"`
	SprintCode           string          `json:"sprintCode"`
	StoryPoints          int             `json:"storyPoints"`
	DependsOnCodes       []string        `json:"dependsOnCodes"`
	ErdCodes             []string        `json:"erdCodes"`
	ApiCodes             []string        `json:"apiCodes"`
	DodChecklist         []ChecklistItem `json:"dodChecklist"`
	StartedAt            *time.Time      `json:"startedAt,omitempty"`
	CompletedAt          *time.Time      `json:"completedAt,omitempty"`
	FrCodes              []string        `json:"frCodes"`
	AdrCodes             []string        `json:"adrCodes"`
	MockupCodes          []string        `json:"mockupCodes"`
	Labels               []string        `json:"labels"`
	TouchedFiles         []string        `json:"touchedFiles"`
	VerificationSummary  string          `json:"verificationSummary"`
	GitCommitSha         string          `json:"gitCommitSha"`
	UpdatedAt            time.Time       `json:"updatedAt"`
}

type APIKeyView struct {
	ID         string     `json:"id"`
	ProjectID  string     `json:"projectId"`
	Name       string     `json:"name"`
	KeyPrefix  string     `json:"keyPrefix"`
	Scopes     []string   `json:"scopes"`
	ExpiresAt  *time.Time `json:"expiresAt,omitempty"`
	RevokedAt  *time.Time `json:"revokedAt,omitempty"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
}

type StoredAPIKey struct {
	View       APIKeyView
	SecretHash string
}

type AgentAuditEntry struct {
	ID            int64     `json:"id"`
	ProjectID     string    `json:"projectId"`
	APIKeyPrefix  string    `json:"apiKeyPrefix"`
	ActorLabel    string    `json:"actorLabel"`
	ActionOrTool  string    `json:"actionOrTool"`
	EntityCode    string    `json:"entityCode"`
	OutcomeStatus string    `json:"outcomeStatus"`
	Summary       string    `json:"summary"`
	CreatedAt     time.Time `json:"createdAt"`
}

type ProjectWorkbench struct {
	Project      Project            `json:"project"`
	ViewerRole   string             `json:"viewerRole"`
	Members      []ProjectMember    `json:"members"`
	Documents    []SpecDocument     `json:"documents"`
	Requirements []RequirementNode  `json:"requirements"`
	ADRs         []ADR              `json:"adrs"`
	Mockups      []MockupArtifact   `json:"mockups"`
	Approvals    []ArtifactApproval `json:"approvals"`
	Epics        []Epic             `json:"epics"`
	Sprints      []Sprint           `json:"sprints"`
	ERDEntities  []ERDEntity        `json:"erdEntities"`
	APIContracts []APIContract      `json:"apiContracts"`
	Tasks        []Task             `json:"tasks"`
	Metrics      SprintMetrics      `json:"metrics"`
	RTM          []RTMRow           `json:"rtm"`
	StatusEvents []TaskStatusEvent  `json:"statusEvents"`
	APIKeys      []APIKeyView       `json:"apiKeys"`
	AuditLogs    []AgentAuditEntry  `json:"auditLogs"`
}

type TaskPlacement struct {
	Mode       string `json:"mode"`
	AnchorCode string `json:"anchorCode,omitempty"`
}

type TaskComment struct {
	ID           string    `json:"id"`
	ProjectID    string    `json:"projectId"`
	TaskID       string    `json:"taskId"`
	TaskCode     string    `json:"taskCode"`
	AuthorUserID string    `json:"authorUserId"`
	AuthorLabel  string    `json:"authorLabel"`
	Kind         string    `json:"kind"`
	BodyMd       string    `json:"bodyMd"`
	Mentions     []string  `json:"mentions"`
	CreatedAt    time.Time `json:"createdAt"`
}

type AddTaskCommentInput struct {
	AuthorUserID string
	AuthorLabel  string
	Kind         string
	BodyMd       string
	APIKeyPrefix string
}

type TaskStatusEvent struct {
	ID         int64     `json:"id"`
	ProjectID  string    `json:"projectId"`
	TaskID     string    `json:"taskId"`
	TaskCode   string    `json:"taskCode"`
	FromStatus string    `json:"fromStatus"`
	ToStatus   string    `json:"toStatus"`
	Reason     string    `json:"reason"`
	ActorLabel string    `json:"actorLabel"`
	CreatedAt  time.Time `json:"createdAt"`
}

type ImpactTaskItem struct {
	TaskCode     string   `json:"taskCode"`
	Title        string   `json:"title"`
	PriorStatus  string   `json:"priorStatus"`
	PlannedAct   string   `json:"plannedAction"`
	TouchedFiles []string `json:"touchedFiles"`
}

type ADRImpactPreview struct {
	NewADRCode      string           `json:"newAdrCode"`
	OldADRCode      string           `json:"oldAdrCode"`
	RefactorToSpawn int              `json:"refactorToSpawn"`
	WipToBlock      int              `json:"wipToBlock"`
	ReadyToRelink   int              `json:"readyToRelink"`
	TouchedFiles    []string         `json:"touchedFiles"`
	ImpactedTasks   []ImpactTaskItem `json:"impactedTasks"`
}

type ADRAcceptOutcome struct {
	ADR               ADR              `json:"adr"`
	SupersededADRCode string           `json:"supersededAdrCode"`
	SpawnedTaskCodes  []string         `json:"spawnedTaskCodes"`
	BlockedTaskCodes  []string         `json:"blockedTaskCodes"`
	Impact            ADRImpactPreview `json:"impact"`
}

type TaskCapsule struct {
	Task                   Task              `json:"task"`
	ActiveADRs             []ADR             `json:"activeAdrs"`
	ExcludedSupersededADRs []string          `json:"excludedSupersededAdrs"`
	Requirements           []RequirementNode `json:"requirements"`
	Mockups                []MockupArtifact  `json:"mockups"`
	ERDEntities            []ERDEntity       `json:"erdEntities"`
	APIContracts           []APIContract     `json:"apiContracts"`
	BlockedByDependencies  []string          `json:"blockedByDependencies"`
	PayloadBytes           int               `json:"payloadBytes"`
}

type CreateProjectInput struct {
	Code                string
	Name                string
	Description         string
	WipLimit            int
	FigcraftDir         string
	RequireFigcraftOnUI *bool
	RepoURL             string
	DefaultBranch       string
	DefaultDodTemplate  []string
	LeaseTTLMinutes     int
	CustomLabels        []string
	PolicyProfile       string
	BatchPolicy         *BatchPolicy
}

type UpdateProjectSettingsInput struct {
	Name                      string
	UpdateName                bool
	Description               string
	UpdateDescription         bool
	WipLimit                  int
	UpdateWipLimit            bool
	FigcraftDir               string
	UpdateFigcraftDir         bool
	RequireFigcraftOnUI       bool
	UpdateRequireFigcraftOnUI bool
	RepoURL                   string
	UpdateRepoURL             bool
	DefaultBranch             string
	UpdateDefaultBranch       bool
	DefaultDodTemplate        []string
	UpdateDefaultDodTemplate  bool
	LeaseTTLMinutes           int
	UpdateLeaseTTLMinutes     bool
	CustomLabels              []string
	UpdateCustomLabels        bool
	PolicyProfile             string
	UpdatePolicyProfile       bool
	BatchPolicy               *BatchPolicy
	UpdateBatchPolicy         bool
	ActorLabel                string
	APIKeyPrefix              string
}

type UpsertDocInput struct {
	DocType         string
	Slug            string
	Title           string
	ContentMd       string
	ChangeSummary   string
	ExpectedVersion int
	ActorLabel      string
}

type UpsertRequirementInput struct {
	Code         string
	Title        string
	Priority     string
	InvariantsMd string
	GherkinAc    string
}

type UpsertMockupInput struct {
	Code            string
	Title           string
	AssetKind       string
	FigcraftPath    string
	FigcraftPage    string
	FigcraftNodeID  string
	ExternalURL     string
	UIStateContract map[string]string
}

type CreateADRInput struct {
	Title             string
	Status            string
	SupersedesAdrID   string
	ContextMd         string
	OptionsConsidered []ADROption
	DecisionMd        string
	ConsequencesMd    string
}

type CreateTaskInput struct {
	TaskType             string
	Title                string
	DescriptionMd        string
	AcceptanceCriteriaMd string
	Status               string
	Priority             string
	AssigneeUserID       string
	AssigneeLabel        string
	EpicCode             string
	SprintCode           string
	StoryPoints          int
	DependsOnCodes       []string
	ErdCodes             []string
	ApiCodes             []string
	DodChecklist         []ChecklistItem
	FrCodes              []string
	AdrCodes             []string
	MockupCodes          []string
	Labels               []string
}

type TransitionTaskInput struct {
	Status                     string
	ExpectedVersion            int
	ExpectedOrderVersion       int64
	Placement                  *TaskPlacement
	IdempotencyKey             string
	TransitionReason           string
	ReleaseLease               bool
	BlockedReason              string
	TaskType                   string
	UpdateTaskType             bool
	Priority                   string
	UpdatePriority             bool
	Title                      string
	UpdateTitle                bool
	DescriptionMd              string
	UpdateDescriptionMd        bool
	AcceptanceCriteriaMd       string
	UpdateAcceptanceCriteriaMd bool
	Labels                     []string
	UpdateLabels               bool
	AssigneeUserID             string
	AssigneeLabel              string
	ClearAssignee              bool
	ReviewerLabel              string
	UpdateReviewerLabel        bool
	EpicCode                   string
	UpdateEpicCode             bool
	SprintCode                 string
	UpdateSprintCode           bool
	StoryPoints                int
	UpdateStoryPoints          bool
	DependsOnCodes             []string
	UpdateDependsOn            bool
	FrCodes                    []string
	UpdateFrCodes              bool
	AdrCodes                   []string
	UpdateAdrCodes             bool
	MockupCodes                []string
	UpdateMockupCodes          bool
	ErdCodes                   []string
	UpdateErdCodes             bool
	ApiCodes                   []string
	UpdateApiCodes             bool
	DodChecklist               []ChecklistItem
	UpdateDodChecklist         bool
	TouchedFiles               []string
	VerificationSummary        string
	GitCommitSha               string
	CompliedAdrCodes           []string
	ActorLabel                 string
	ActorScope                 string
	ActorIsAdmin               bool
	APIKeyID                   string
	APIKeyPrefix               string
}

type GitCommitInput struct {
	SHA          string   `json:"sha"`
	Author       string   `json:"author"`
	Message      string   `json:"message"`
	ChangedFiles []string `json:"changedFiles"`
}

type GitADRAlert struct {
	TaskCode     string   `json:"taskCode"`
	CommitSHA    string   `json:"commitSha"`
	ADRCode      string   `json:"adrCode"`
	MatchedFiles []string `json:"matchedFiles"`
	Message      string   `json:"message"`
}

type GitSyncResult struct {
	SyncedCommits       int           `json:"syncedCommits"`
	SkippedDuplicates   int           `json:"skippedDuplicates"`
	MatchedTaskCodes    []string      `json:"matchedTaskCodes"`
	ADRComplianceAlerts []GitADRAlert `json:"adrComplianceAlerts"`
	UpdatedTasks        []Task        `json:"updatedTasks"`
}

type ProgressMarkdownResult struct {
	ProjectCode    string         `json:"projectCode"`
	Markdown       string         `json:"markdown"`
	GeneratedAt    time.Time      `json:"generatedAt"`
	ActiveADRCount int            `json:"activeAdrCount"`
	TaskCounts     map[string]int `json:"taskCounts"`
}

type CreateAPIKeyResult struct {
	Key          APIKeyView `json:"key"`
	PlaintextKey string     `json:"plaintextKey"`
}

type JSONRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type JSONRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type JSONRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *JSONRPCError   `json:"error,omitempty"`
}

type Repository interface {
	ListProjects(ctx context.Context, ownerUserID string) ([]Project, error)
	CreateProject(ctx context.Context, ownerUserID string, in CreateProjectInput) (Project, error)
	UpdateProjectSettings(ctx context.Context, projectID string, in UpdateProjectSettingsInput) (Project, error)
	GetWorkbench(ctx context.Context, ownerUserID string, projectID string) (ProjectWorkbench, error)
	GetWorkbenchForProject(ctx context.Context, projectID string) (ProjectWorkbench, error)
	UpsertDocument(ctx context.Context, projectID string, in UpsertDocInput) (SpecDocument, error)
	UpsertRequirement(ctx context.Context, projectID string, in UpsertRequirementInput) (RequirementNode, error)
	UpsertMockup(ctx context.Context, projectID string, in UpsertMockupInput) (MockupArtifact, error)
	CreateADR(ctx context.Context, projectID string, in CreateADRInput) (ADR, error)
	AcceptADRAndApplyImpact(ctx context.Context, projectID string, adrID string, approverUserID string, idempotencyKey string, actorLabel string, apiKeyPrefix string) (ADRAcceptOutcome, error)
	CreateTask(ctx context.Context, projectID string, in CreateTaskInput, actorLabel string, apiKeyPrefix string) (Task, error)
	ClaimTaskLease(ctx context.Context, projectID string, taskCodeOrID string, agentLabel string, apiKeyID string, apiKeyPrefix string, leaseUntil time.Time) (Task, error)
	TransitionTask(ctx context.Context, projectID string, taskCodeOrID string, in TransitionTaskInput) (Task, error)
	ListTaskComments(ctx context.Context, projectID string, taskCodeOrID string) ([]TaskComment, error)
	AddTaskComment(ctx context.Context, projectID string, taskCodeOrID string, in AddTaskCommentInput) (TaskComment, error)
	CreateAPIKey(ctx context.Context, projectID string, creatorUserID string, name string, prefix string, secretHash string, scopes []string, expiresAt *time.Time) (APIKeyView, error)
	RevokeAPIKey(ctx context.Context, projectID string, keyID string) error
	FindAPIKeyByPrefix(ctx context.Context, prefix string) (*StoredAPIKey, error)
	TouchAPIKeyUsage(ctx context.Context, keyID string, now time.Time) error
	AppendAudit(ctx context.Context, entry AgentAuditEntry) error
	GetMemberRole(ctx context.Context, projectID string, userID string) (string, error)
	AddProjectMember(ctx context.Context, projectID string, email string, memberRole string) (ProjectMember, error)
	RemoveProjectMember(ctx context.Context, projectID string, userID string) error
	SyncGitCommits(ctx context.Context, projectID string, commits []GitCommitInput, actorLabel string, apiKeyPrefix string) (GitSyncResult, error)
	UpsertEpic(ctx context.Context, projectID string, in UpsertEpicInput) (Epic, error)
	UpsertSprint(ctx context.Context, projectID string, in UpsertSprintInput) (Sprint, error)
	UpsertERDEntity(ctx context.Context, projectID string, in UpsertERDEntityInput) (ERDEntity, error)
	UpsertAPIContract(ctx context.Context, projectID string, in UpsertAPIContractInput) (APIContract, error)
	SetMockupLifecycle(ctx context.Context, projectID string, code string, lifecycleStatus string) (MockupArtifact, error)
	MigrateDesignLinks(ctx context.Context, projectID string, in MigrateDesignLinksInput) (DesignMigrationResult, error)
	ApproveArtifact(ctx context.Context, projectID string, in ApproveArtifactInput) (ArtifactApproval, error)
	BulkEditTasks(ctx context.Context, projectID string, in BulkEditTasksInput) (BulkEditResult, error)
	UpdateColumnConfig(ctx context.Context, projectID string, in UpdateColumnConfigInput) (ColumnConfigUpdateResult, error)
	ListAutomations(ctx context.Context, projectID string) (AutomationOverview, error)
	UpsertAutomationRule(ctx context.Context, projectID string, in UpsertAutomationRuleInput) (AutomationRule, error)
	DeleteAutomationRule(ctx context.Context, projectID string, ruleID string) error
	RecordAutomationRun(ctx context.Context, projectID string, run AutomationRun) error
}
