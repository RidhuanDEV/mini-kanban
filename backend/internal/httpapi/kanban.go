package httpapi

import (
	"context"
	"encoding/json"

	"github.com/danielgtaylor/huma/v2"
	"minikanban/backend/internal/kanban"
)

type EmptyInput struct{}

type CreateProjectHTTPInput struct {
	Body struct {
		Code        string `json:"code" minLength:"2" maxLength:"20"`
		Name        string `json:"name" minLength:"1" maxLength:"140"`
		Description string `json:"description,omitempty" maxLength:"1000"`
		WipLimit    int    `json:"wipLimit,omitempty" minimum:"1" maximum:"50"`
	}
}

type UpsertDocHTTPInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		DocType         string `json:"docType" enum:"PRD,SRS,OVERVIEW"`
		Slug            string `json:"slug" minLength:"2" maxLength:"80"`
		Title           string `json:"title" minLength:"1" maxLength:"200"`
		ContentMd       string `json:"contentMd" minLength:"1" maxLength:"32000"`
		ChangeSummary   string `json:"changeSummary,omitempty" maxLength:"240"`
		ExpectedVersion int    `json:"expectedVersion,omitempty" minimum:"0"`
	}
}

type UpsertRequirementHTTPInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		Code         string `json:"code" minLength:"6" maxLength:"32"`
		Title        string `json:"title" minLength:"1" maxLength:"200"`
		Priority     string `json:"priority" enum:"P0,P1,P2"`
		InvariantsMd string `json:"invariantsMd,omitempty" maxLength:"8000"`
		GherkinAc    string `json:"gherkinAc" minLength:"1" maxLength:"16000"`
	}
}

type UpsertMockupHTTPInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		Code            string            `json:"code" minLength:"6" maxLength:"20"`
		Title           string            `json:"title" minLength:"1" maxLength:"200"`
		AssetKind       string            `json:"assetKind,omitempty" enum:"FIGCRAFT_LOCAL,FIGCRAFT_SNAPSHOT_DB,EXTERNAL_FIGMA"`
		FigcraftPath    string            `json:"figcraftPath,omitempty" maxLength:"500"`
		FigcraftPage    string            `json:"figcraftPage,omitempty" maxLength:"200"`
		FigcraftNodeID  string            `json:"figcraftNodeId,omitempty" maxLength:"64"`
		ExternalURL     string            `json:"externalUrl,omitempty" maxLength:"500"`
		UIStateContract map[string]string `json:"uiStateContract,omitempty"`
	}
}

type CreateADRHTTPInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		Title             string             `json:"title" minLength:"1" maxLength:"220"`
		Status            string             `json:"status,omitempty" enum:"DRAFT,PROPOSED"`
		SupersedesAdrID   string             `json:"supersedesAdrId,omitempty" maxLength:"64"`
		ContextMd         string             `json:"contextMd" minLength:"1" maxLength:"12000"`
		OptionsConsidered []kanban.ADROption `json:"optionsConsidered" minItems:"2" maxItems:"10"`
		DecisionMd        string             `json:"decisionMd" minLength:"1" maxLength:"12000"`
		ConsequencesMd    string             `json:"consequencesMd" minLength:"1" maxLength:"12000"`
	}
}

type ADRIDInput struct {
	ID    string `path:"id" format:"uuid"`
	AdrID string `path:"adrId" minLength:"1" maxLength:"64"`
}

type AcceptADRHTTPInput struct {
	ID    string `path:"id" format:"uuid"`
	AdrID string `path:"adrId" minLength:"1" maxLength:"64"`
	Body  struct {
		IdempotencyKey string `json:"idempotencyKey,omitempty" maxLength:"120"`
	}
}

type AddMemberHTTPInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		Email      string `json:"email" minLength:"3" maxLength:"254"`
		MemberRole string `json:"memberRole" enum:"ADMIN,MEMBER,VIEWER"`
	}
}

type RemoveMemberHTTPInput struct {
	ID     string `path:"id" format:"uuid"`
	UserID string `path:"userId" format:"uuid"`
}

type CreateTaskHTTPInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		TaskType             string   `json:"taskType,omitempty" enum:"FEATURE,BUG,REFACTOR,DESIGN,CHORE"`
		Title                string   `json:"title" minLength:"1" maxLength:"240"`
		DescriptionMd        string   `json:"descriptionMd,omitempty" maxLength:"12000"`
		AcceptanceCriteriaMd string   `json:"acceptanceCriteriaMd,omitempty" maxLength:"12000"`
		Status               string   `json:"status,omitempty" enum:"BACKLOG,READY"`
		Priority             string   `json:"priority,omitempty" enum:"P0,P1,P2"`
		AssigneeUserID       string   `json:"assigneeUserId,omitempty" maxLength:"64"`
		AssigneeLabel        string   `json:"assigneeLabel,omitempty" maxLength:"120"`
		FrCodes              []string `json:"frCodes,omitempty" maxItems:"20"`
		AdrCodes             []string `json:"adrCodes,omitempty" maxItems:"20"`
		MockupCodes          []string `json:"mockupCodes,omitempty" maxItems:"20"`
	}
}

type TaskIDInput struct {
	ID     string `path:"id" format:"uuid"`
	TaskID string `path:"taskId" minLength:"1" maxLength:"64"`
}

type TransitionTaskHTTPInput struct {
	ID     string `path:"id" format:"uuid"`
	TaskID string `path:"taskId" minLength:"1" maxLength:"64"`
	Body   struct {
		Status              string   `json:"status" enum:"BACKLOG,READY,IN_PROGRESS,BLOCKED,IN_REVIEW,DONE,CANCELLED"`
		ExpectedVersion     int      `json:"expectedVersion,omitempty" minimum:"0"`
		BlockedReason       string   `json:"blockedReason,omitempty" maxLength:"500"`
		AssigneeUserID      string   `json:"assigneeUserId,omitempty" maxLength:"64"`
		AssigneeLabel       string   `json:"assigneeLabel,omitempty" maxLength:"120"`
		ClearAssignee       bool     `json:"clearAssignee,omitempty"`
		TouchedFiles        []string `json:"touchedFiles,omitempty" maxItems:"100"`
		VerificationSummary string   `json:"verificationSummary,omitempty" maxLength:"1000"`
		GitCommitSha        string   `json:"gitCommitSha,omitempty" maxLength:"64"`
		CompliedAdrCodes    []string `json:"compliedAdrCodes,omitempty" maxItems:"20"`
	}
}

type CreateAPIKeyHTTPInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		Name          string   `json:"name" minLength:"1" maxLength:"100"`
		Scopes        []string `json:"scopes" minItems:"1" maxItems:"8"`
		ExpiresInDays int      `json:"expiresInDays,omitempty" minimum:"0" maximum:"3650"`
	}
}

type RevokeAPIKeyHTTPInput struct {
	ID    string `path:"id" format:"uuid"`
	KeyID string `path:"keyId" format:"uuid"`
}

type MCPHTTPInput struct {
	RawBody []byte
}

type MCPHTTPOutput struct {
	Status      int
	ContentType string `header:"Content-Type"`
	Body        []byte
}

func (s *Server) mountKanban() {
	register[EmptyInput, []kanban.Project](s, "project.list", func(ctx context.Context, _ *EmptyInput, actor *Actor) (Success[[]kanban.Project], error) {
		items, err := s.Kanban.ListProjects(ctx, actor.ID)
		return ok(items), err
	})

	register[CreateProjectHTTPInput, kanban.Project](s, "project.create", func(ctx context.Context, input *CreateProjectHTTPInput, actor *Actor) (Success[kanban.Project], error) {
		b := input.Body
		created, err := s.Kanban.CreateProject(ctx, actor.ID, kanban.CreateProjectInput{
			Code: b.Code, Name: b.Name, Description: b.Description, WipLimit: b.WipLimit,
		})
		return ok(created), err
	})

	register[IDInput, kanban.ProjectWorkbench](s, "project.overview", func(ctx context.Context, input *IDInput, actor *Actor) (Success[kanban.ProjectWorkbench], error) {
		wb, err := s.Kanban.GetWorkbench(ctx, actor.ID, input.ID)
		return ok(wb), err
	})

	register[AddMemberHTTPInput, kanban.ProjectMember](s, "project.addMember", func(ctx context.Context, input *AddMemberHTTPInput, actor *Actor) (Success[kanban.ProjectMember], error) {
		member, err := s.Kanban.AddProjectMember(ctx, actor.ID, input.ID, input.Body.Email, input.Body.MemberRole)
		return ok(member), err
	})

	register[RemoveMemberHTTPInput, Empty](s, "project.removeMember", func(ctx context.Context, input *RemoveMemberHTTPInput, actor *Actor) (Success[Empty], error) {
		return ok(Empty{}), s.Kanban.RemoveProjectMember(ctx, actor.ID, input.ID, input.UserID)
	})

	register[IDInput, kanban.ProgressMarkdownResult](s, "project.progressMd", func(ctx context.Context, input *IDInput, actor *Actor) (Success[kanban.ProgressMarkdownResult], error) {
		res, err := s.Kanban.ExportProgressMarkdown(ctx, actor.ID, input.ID)
		return ok(res), err
	})

	register[UpsertDocHTTPInput, kanban.SpecDocument](s, "spec.upsertDoc", func(ctx context.Context, input *UpsertDocHTTPInput, actor *Actor) (Success[kanban.SpecDocument], error) {
		b := input.Body
		doc, err := s.Kanban.UpsertDocument(ctx, actor.ID, input.ID, kanban.UpsertDocInput{
			DocType: b.DocType, Slug: b.Slug, Title: b.Title, ContentMd: b.ContentMd,
			ChangeSummary: b.ChangeSummary, ExpectedVersion: b.ExpectedVersion, ActorLabel: actor.Email,
		})
		return ok(doc), err
	})

	register[UpsertRequirementHTTPInput, kanban.RequirementNode](s, "spec.upsertRequirement", func(ctx context.Context, input *UpsertRequirementHTTPInput, actor *Actor) (Success[kanban.RequirementNode], error) {
		b := input.Body
		node, err := s.Kanban.UpsertRequirement(ctx, actor.ID, input.ID, kanban.UpsertRequirementInput{
			Code: b.Code, Title: b.Title, Priority: b.Priority, InvariantsMd: b.InvariantsMd, GherkinAc: b.GherkinAc,
		})
		return ok(node), err
	})

	register[UpsertMockupHTTPInput, kanban.MockupArtifact](s, "spec.upsertMockup", func(ctx context.Context, input *UpsertMockupHTTPInput, actor *Actor) (Success[kanban.MockupArtifact], error) {
		b := input.Body
		mock, err := s.Kanban.UpsertMockup(ctx, actor.ID, input.ID, kanban.UpsertMockupInput{
			Code: b.Code, Title: b.Title, AssetKind: b.AssetKind,
			FigcraftPath: b.FigcraftPath, FigcraftPage: b.FigcraftPage, FigcraftNodeID: b.FigcraftNodeID,
			ExternalURL: b.ExternalURL, UIStateContract: b.UIStateContract,
		})
		return ok(mock), err
	})

	register[CreateADRHTTPInput, kanban.ADR](s, "adr.create", func(ctx context.Context, input *CreateADRHTTPInput, actor *Actor) (Success[kanban.ADR], error) {
		b := input.Body
		adr, err := s.Kanban.CreateADR(ctx, actor.ID, input.ID, kanban.CreateADRInput{
			Title: b.Title, Status: b.Status, SupersedesAdrID: b.SupersedesAdrID,
			ContextMd: b.ContextMd, OptionsConsidered: b.OptionsConsidered, DecisionMd: b.DecisionMd, ConsequencesMd: b.ConsequencesMd,
		})
		return ok(adr), err
	})

	register[ADRIDInput, kanban.ADRImpactPreview](s, "adr.previewImpact", func(ctx context.Context, input *ADRIDInput, actor *Actor) (Success[kanban.ADRImpactPreview], error) {
		preview, err := s.Kanban.PreviewADRImpact(ctx, actor.ID, input.ID, input.AdrID)
		return ok(preview), err
	})

	register[AcceptADRHTTPInput, kanban.ADRAcceptOutcome](s, "adr.accept", func(ctx context.Context, input *AcceptADRHTTPInput, actor *Actor) (Success[kanban.ADRAcceptOutcome], error) {
		outcome, err := s.Kanban.AcceptADR(ctx, actor.ID, input.ID, input.AdrID, input.Body.IdempotencyKey)
		return ok(outcome), err
	})

	register[CreateTaskHTTPInput, kanban.Task](s, "task.create", func(ctx context.Context, input *CreateTaskHTTPInput, actor *Actor) (Success[kanban.Task], error) {
		b := input.Body
		task, err := s.Kanban.CreateTask(ctx, actor.ID, input.ID, kanban.CreateTaskInput{
			TaskType: b.TaskType, Title: b.Title, DescriptionMd: b.DescriptionMd, AcceptanceCriteriaMd: b.AcceptanceCriteriaMd,
			Status: b.Status, Priority: b.Priority, AssigneeUserID: b.AssigneeUserID, AssigneeLabel: b.AssigneeLabel,
			FrCodes: b.FrCodes, AdrCodes: b.AdrCodes, MockupCodes: b.MockupCodes,
		})
		return ok(task), err
	})

	register[TransitionTaskHTTPInput, kanban.Task](s, "task.transition", func(ctx context.Context, input *TransitionTaskHTTPInput, actor *Actor) (Success[kanban.Task], error) {
		b := input.Body
		task, err := s.Kanban.TransitionTask(ctx, actor.ID, input.ID, input.TaskID, kanban.TransitionTaskInput{
			Status: b.Status, ExpectedVersion: b.ExpectedVersion, BlockedReason: b.BlockedReason,
			AssigneeUserID: b.AssigneeUserID, AssigneeLabel: b.AssigneeLabel, ClearAssignee: b.ClearAssignee,
			TouchedFiles: b.TouchedFiles, VerificationSummary: b.VerificationSummary, GitCommitSha: b.GitCommitSha,
			CompliedAdrCodes: b.CompliedAdrCodes, ActorLabel: actor.Email,
		})
		return ok(task), err
	})

	register[TaskIDInput, kanban.TaskCapsule](s, "task.capsule", func(ctx context.Context, input *TaskIDInput, actor *Actor) (Success[kanban.TaskCapsule], error) {
		capsule, err := s.Kanban.GetTaskCapsule(ctx, actor.ID, input.ID, input.TaskID)
		return ok(capsule), err
	})

	register[CreateAPIKeyHTTPInput, kanban.CreateAPIKeyResult](s, "apikey.create", func(ctx context.Context, input *CreateAPIKeyHTTPInput, actor *Actor) (Success[kanban.CreateAPIKeyResult], error) {
		b := input.Body
		created, err := s.Kanban.CreateAPIKey(ctx, actor.ID, input.ID, b.Name, b.Scopes, b.ExpiresInDays)
		return ok(created), err
	})

	register[RevokeAPIKeyHTTPInput, Empty](s, "apikey.revoke", func(ctx context.Context, input *RevokeAPIKeyHTTPInput, actor *Actor) (Success[Empty], error) {
		return ok(Empty{}), s.Kanban.RevokeAPIKey(ctx, actor.ID, input.ID, input.KeyID)
	})

	huma.Register(s.Docs, s.operation("mcp.rpc"), func(ctx context.Context, input *MCPHTTPInput) (*MCPHTTPOutput, error) {
		keyView, _ := ctx.Value(mcpKeyCtx{}).(*kanban.APIKeyView)
		rpcResp, status := s.Kanban.HandleMCP(ctx, keyView, input.RawBody)
		if rpcResp == nil {
			return &MCPHTTPOutput{Status: status}, nil
		}
		payload, _ := json.Marshal(rpcResp)
		return &MCPHTTPOutput{
			Status:      status,
			ContentType: "application/json; charset=utf-8",
			Body:        payload,
		}, nil
	})
}
