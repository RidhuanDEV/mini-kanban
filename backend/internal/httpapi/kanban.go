package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"minikanban/backend/internal/kanban"
)

type EmptyInput struct{}

type CreateProjectHTTPInput struct {
	Body struct {
		Code                string   `json:"code" minLength:"2" maxLength:"20"`
		Name                string   `json:"name" minLength:"1" maxLength:"140"`
		Description         string   `json:"description,omitempty" maxLength:"1000"`
		WipLimit            int      `json:"wipLimit,omitempty" minimum:"1" maximum:"50"`
		FigcraftDir         string   `json:"figcraftDir,omitempty" maxLength:"300"`
		RequireFigcraftOnUI *bool    `json:"requireFigcraftOnUi,omitempty"`
		RepoURL             string   `json:"repoUrl,omitempty" maxLength:"300"`
		DefaultBranch       string   `json:"defaultBranch,omitempty" maxLength:"80"`
		DefaultDodTemplate  []string `json:"defaultDodTemplate,omitempty" maxItems:"20"`
		LeaseTTLMinutes     int      `json:"leaseTtlMinutes,omitempty" minimum:"5" maximum:"240"`
		CustomLabels        []string `json:"customLabels,omitempty" maxItems:"30"`
	}
}

type UpdateProjectSettingsHTTPInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		Name                *string   `json:"name,omitempty" minLength:"1" maxLength:"140"`
		Description         *string   `json:"description,omitempty" maxLength:"1000"`
		WipLimit            *int      `json:"wipLimit,omitempty" minimum:"1" maximum:"50"`
		FigcraftDir         *string   `json:"figcraftDir,omitempty" maxLength:"300"`
		RequireFigcraftOnUI *bool     `json:"requireFigcraftOnUi,omitempty"`
		RepoURL             *string   `json:"repoUrl,omitempty" maxLength:"300"`
		DefaultBranch       *string   `json:"defaultBranch,omitempty" maxLength:"80"`
		DefaultDodTemplate  *[]string `json:"defaultDodTemplate,omitempty" maxItems:"20"`
		LeaseTTLMinutes     *int      `json:"leaseTtlMinutes,omitempty" minimum:"5" maximum:"240"`
		CustomLabels        *[]string `json:"customLabels,omitempty" maxItems:"30"`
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

type UpsertEpicHTTPInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		Code          string `json:"code,omitempty" maxLength:"32"`
		Title         string `json:"title" minLength:"1" maxLength:"200"`
		DescriptionMd string `json:"descriptionMd,omitempty" maxLength:"8000"`
		Status        string `json:"status,omitempty" enum:"OPEN,IN_PROGRESS,DONE,CANCELLED"`
		Priority      string `json:"priority,omitempty" enum:"P0,P1,P2"`
	}
}

type UpsertSprintHTTPInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		Code           string   `json:"code,omitempty" maxLength:"32"`
		Name           string   `json:"name" minLength:"1" maxLength:"140"`
		GoalMd         string   `json:"goalMd,omitempty" maxLength:"4000"`
		Status         string   `json:"status,omitempty" enum:"PLANNING,ACTIVE,CLOSED"`
		StartDate      string   `json:"startDate,omitempty" maxLength:"20"`
		EndDate        string   `json:"endDate,omitempty" maxLength:"20"`
		CapacityPoints int      `json:"capacityPoints,omitempty" minimum:"0" maximum:"500"`
		RetroSummaryMd string   `json:"retroSummaryMd,omitempty" maxLength:"8000"`
		RetroActions   []string `json:"retroActions,omitempty" maxItems:"40"`
	}
}

type UpsertERDHTTPInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		Code          string               `json:"code" minLength:"5" maxLength:"44"`
		TableName     string               `json:"tableName" minLength:"2" maxLength:"63"`
		DescriptionMd string               `json:"descriptionMd,omitempty" maxLength:"4000"`
		RLSEnabled    bool                 `json:"rlsEnabled"`
		Columns       []kanban.ERDColumn   `json:"columns" maxItems:"80"`
		Indexes       []kanban.ERDIndex    `json:"indexes,omitempty" maxItems:"40"`
		Relations     []kanban.ERDRelation `json:"relations,omitempty" maxItems:"40"`
		PosX          int                  `json:"posX,omitempty"`
		PosY          int                  `json:"posY,omitempty"`
	}
}

type UpsertAPIContractHTTPInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		Code             string   `json:"code" minLength:"5" maxLength:"44"`
		Method           string   `json:"method" enum:"GET,POST,PUT,PATCH,DELETE"`
		Path             string   `json:"path" minLength:"1" maxLength:"200"`
		Summary          string   `json:"summary" minLength:"1" maxLength:"240"`
		AuthPolicy       string   `json:"authPolicy,omitempty" maxLength:"120"`
		RequestSchemaMd  string   `json:"requestSchemaMd,omitempty" maxLength:"8000"`
		ResponseSchemaMd string   `json:"responseSchemaMd,omitempty" maxLength:"8000"`
		ErrorCodes       []int    `json:"errorCodes,omitempty" maxItems:"20"`
		FrCodes          []string `json:"frCodes,omitempty" maxItems:"20"`
		ErdCodes         []string `json:"erdCodes,omitempty" maxItems:"20"`
	}
}

type ProjectEventsHTTPInput struct {
	ID          string `path:"id" format:"uuid"`
	LastEventID string `header:"Last-Event-ID"`
}

type CreateTaskHTTPInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		TaskType             string                 `json:"taskType,omitempty" enum:"FEATURE,BUG,REFACTOR,DESIGN,CHORE"`
		Title                string                 `json:"title" minLength:"1" maxLength:"240"`
		DescriptionMd        string                 `json:"descriptionMd,omitempty" maxLength:"12000"`
		AcceptanceCriteriaMd string                 `json:"acceptanceCriteriaMd,omitempty" maxLength:"12000"`
		Status               string                 `json:"status,omitempty" enum:"BACKLOG,READY"`
		Priority             string                 `json:"priority,omitempty" enum:"P0,P1,P2"`
		AssigneeUserID       string                 `json:"assigneeUserId,omitempty" maxLength:"64"`
		AssigneeLabel        string                 `json:"assigneeLabel,omitempty" maxLength:"120"`
		EpicCode             string                 `json:"epicCode,omitempty" maxLength:"32"`
		SprintCode           string                 `json:"sprintCode,omitempty" maxLength:"32"`
		StoryPoints          int                    `json:"storyPoints,omitempty" minimum:"0" maximum:"100"`
		DependsOnCodes       []string               `json:"dependsOnCodes,omitempty" maxItems:"20"`
		ErdCodes             []string               `json:"erdCodes,omitempty" maxItems:"20"`
		ApiCodes             []string               `json:"apiCodes,omitempty" maxItems:"20"`
		DodChecklist         []kanban.ChecklistItem `json:"dodChecklist,omitempty" maxItems:"30"`
		FrCodes              []string               `json:"frCodes,omitempty" maxItems:"20"`
		AdrCodes             []string               `json:"adrCodes,omitempty" maxItems:"20"`
		MockupCodes          []string               `json:"mockupCodes,omitempty" maxItems:"20"`
		Labels               []string               `json:"labels,omitempty" maxItems:"20"`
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
		Status               string                  `json:"status" enum:"BACKLOG,READY,IN_PROGRESS,BLOCKED,IN_REVIEW,DONE,CANCELLED"`
		ExpectedVersion      int                     `json:"expectedVersion,omitempty" minimum:"0"`
		ExpectedOrderVersion int64                   `json:"expectedOrderVersion,omitempty" minimum:"0"`
		Placement            *kanban.TaskPlacement   `json:"placement,omitempty"`
		IdempotencyKey       string                  `json:"idempotencyKey,omitempty" maxLength:"120"`
		TransitionReason     string                  `json:"transitionReason,omitempty" maxLength:"500"`
		ReleaseLease         bool                    `json:"releaseLease,omitempty"`
		BlockedReason        string                  `json:"blockedReason,omitempty" maxLength:"500"`
		TaskType             *string                 `json:"taskType,omitempty" enum:"FEATURE,BUG,REFACTOR,DESIGN,CHORE"`
		Priority             *string                 `json:"priority,omitempty" enum:"P0,P1,P2"`
		Title                *string                 `json:"title,omitempty" minLength:"1" maxLength:"240"`
		DescriptionMd        *string                 `json:"descriptionMd,omitempty" maxLength:"12000"`
		AcceptanceCriteriaMd *string                 `json:"acceptanceCriteriaMd,omitempty" maxLength:"12000"`
		Labels               *[]string               `json:"labels,omitempty" maxItems:"20"`
		AssigneeUserID       string                  `json:"assigneeUserId,omitempty" maxLength:"64"`
		AssigneeLabel        string                  `json:"assigneeLabel,omitempty" maxLength:"120"`
		ClearAssignee        bool                    `json:"clearAssignee,omitempty"`
		ReviewerLabel        *string                 `json:"reviewerLabel,omitempty" maxLength:"120"`
		EpicCode             *string                 `json:"epicCode,omitempty" maxLength:"32"`
		SprintCode           *string                 `json:"sprintCode,omitempty" maxLength:"32"`
		StoryPoints          *int                    `json:"storyPoints,omitempty" minimum:"0" maximum:"100"`
		DependsOnCodes       *[]string               `json:"dependsOnCodes,omitempty" maxItems:"20"`
		FrCodes              *[]string               `json:"frCodes,omitempty" maxItems:"20"`
		AdrCodes             *[]string               `json:"adrCodes,omitempty" maxItems:"20"`
		MockupCodes          *[]string               `json:"mockupCodes,omitempty" maxItems:"20"`
		ErdCodes             *[]string               `json:"erdCodes,omitempty" maxItems:"20"`
		ApiCodes             *[]string               `json:"apiCodes,omitempty" maxItems:"20"`
		DodChecklist         *[]kanban.ChecklistItem `json:"dodChecklist,omitempty" maxItems:"30"`
		TouchedFiles         []string                `json:"touchedFiles,omitempty" maxItems:"100"`
		VerificationSummary  string                  `json:"verificationSummary,omitempty" maxLength:"1000"`
		GitCommitSha         string                  `json:"gitCommitSha,omitempty" maxLength:"64"`
		CompliedAdrCodes     []string                `json:"compliedAdrCodes,omitempty" maxItems:"20"`
	}
}

type AddTaskCommentHTTPInput struct {
	ID     string `path:"id" format:"uuid"`
	TaskID string `path:"taskId" minLength:"1" maxLength:"64"`
	Body   struct {
		BodyMd string `json:"bodyMd" minLength:"1" maxLength:"4000"`
		Kind   string `json:"kind,omitempty" enum:"COMMENT,REVISION_REQUEST,BLOCK_NOTE,REOPEN_NOTE,APPROVAL_NOTE"`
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
			FigcraftDir: b.FigcraftDir, RequireFigcraftOnUI: b.RequireFigcraftOnUI,
			RepoURL: b.RepoURL, DefaultBranch: b.DefaultBranch,
			DefaultDodTemplate: b.DefaultDodTemplate, LeaseTTLMinutes: b.LeaseTTLMinutes,
			CustomLabels: b.CustomLabels,
		})
		return ok(created), err
	})

	register[UpdateProjectSettingsHTTPInput, kanban.Project](s, "project.updateSettings", func(ctx context.Context, input *UpdateProjectSettingsHTTPInput, actor *Actor) (Success[kanban.Project], error) {
		b := input.Body
		in := kanban.UpdateProjectSettingsInput{ActorLabel: actor.Email}
		if b.Name != nil {
			in.Name = *b.Name
			in.UpdateName = true
		}
		if b.Description != nil {
			in.Description = *b.Description
			in.UpdateDescription = true
		}
		if b.WipLimit != nil {
			in.WipLimit = *b.WipLimit
			in.UpdateWipLimit = true
		}
		if b.FigcraftDir != nil {
			in.FigcraftDir = *b.FigcraftDir
			in.UpdateFigcraftDir = true
		}
		if b.RequireFigcraftOnUI != nil {
			in.RequireFigcraftOnUI = *b.RequireFigcraftOnUI
			in.UpdateRequireFigcraftOnUI = true
		}
		if b.RepoURL != nil {
			in.RepoURL = *b.RepoURL
			in.UpdateRepoURL = true
		}
		if b.DefaultBranch != nil {
			in.DefaultBranch = *b.DefaultBranch
			in.UpdateDefaultBranch = true
		}
		if b.DefaultDodTemplate != nil {
			in.DefaultDodTemplate = *b.DefaultDodTemplate
			in.UpdateDefaultDodTemplate = true
		}
		if b.LeaseTTLMinutes != nil {
			in.LeaseTTLMinutes = *b.LeaseTTLMinutes
			in.UpdateLeaseTTLMinutes = true
		}
		if b.CustomLabels != nil {
			in.CustomLabels = *b.CustomLabels
			in.UpdateCustomLabels = true
		}
		updated, err := s.Kanban.UpdateProjectSettings(ctx, actor.ID, input.ID, in)
		return ok(updated), err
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

	huma.Register(s.Docs, s.operation("project.events"), func(ctx context.Context, input *ProjectEventsHTTPInput) (*huma.StreamResponse, error) {
		actor, _ := ctx.Value(actorKey{}).(*Actor)
		if _, err := s.Kanban.GetWorkbench(ctx, actor.ID, input.ID); err != nil {
			return nil, s.failure(ctx, err)
		}
		var lastSeq int64
		if input.LastEventID != "" {
			if parsed, err := strconv.ParseInt(input.LastEventID, 10, 64); err == nil && parsed > 0 {
				lastSeq = parsed
			}
		}
		return &huma.StreamResponse{
			Body: func(hctx huma.Context) {
				hctx.SetHeader("Content-Type", "text/event-stream; charset=utf-8")
				hctx.SetHeader("Cache-Control", "no-cache")
				hctx.SetHeader("X-Accel-Buffering", "no")
				w := hctx.BodyWriter()
				flusher, canFlush := w.(http.Flusher)
				rc, okW := ctx.Value(writerKey{}).(http.ResponseWriter)
				var respCtrl *http.ResponseController
				if okW {
					respCtrl = http.NewResponseController(rc)
				}
				flush := func() {
					if respCtrl != nil {
						_ = respCtrl.Flush()
					} else if canFlush {
						flusher.Flush()
					}
				}
				ch, replay, snapshotRequired, unsubscribe := s.Kanban.Hub.Subscribe(input.ID, lastSeq)
				defer unsubscribe()
				_, _ = fmt.Fprint(w, ": connected\n\n")
				if snapshotRequired {
					_, _ = fmt.Fprint(w, "event: snapshot_required\ndata: {\"reason\":\"cursor_expired\"}\n\n")
				}
				for _, ev := range replay {
					payload, _ := json.Marshal(ev)
					_, _ = fmt.Fprintf(w, "id: %d\nevent: project_update\ndata: %s\n\n", ev.Seq, payload)
				}
				flush()
				ticker := time.NewTicker(25 * time.Second)
				defer ticker.Stop()
				for {
					select {
					case <-ctx.Done():
						return
					case ev, open := <-ch:
						if !open {
							return
						}
						payload, _ := json.Marshal(ev)
						_, _ = fmt.Fprintf(w, "id: %d\nevent: project_update\ndata: %s\n\n", ev.Seq, payload)
						flush()
					case <-ticker.C:
						_, _ = fmt.Fprint(w, ": heartbeat\n\n")
						flush()
					}
				}
			},
		}, nil
	})

	register[UpsertEpicHTTPInput, kanban.Epic](s, "scrum.upsertEpic", func(ctx context.Context, input *UpsertEpicHTTPInput, actor *Actor) (Success[kanban.Epic], error) {
		b := input.Body
		ep, err := s.Kanban.UpsertEpic(ctx, actor.ID, input.ID, kanban.UpsertEpicInput{
			Code: b.Code, Title: b.Title, DescriptionMd: b.DescriptionMd, Status: b.Status, Priority: b.Priority,
		})
		return ok(ep), err
	})

	register[UpsertSprintHTTPInput, kanban.Sprint](s, "scrum.upsertSprint", func(ctx context.Context, input *UpsertSprintHTTPInput, actor *Actor) (Success[kanban.Sprint], error) {
		b := input.Body
		sp, err := s.Kanban.UpsertSprint(ctx, actor.ID, input.ID, kanban.UpsertSprintInput{
			Code: b.Code, Name: b.Name, GoalMd: b.GoalMd, Status: b.Status,
			StartDate: b.StartDate, EndDate: b.EndDate, CapacityPoints: b.CapacityPoints,
			RetroSummaryMd: b.RetroSummaryMd, RetroActions: b.RetroActions,
		})
		return ok(sp), err
	})

	register[UpsertERDHTTPInput, kanban.ERDEntity](s, "spec.upsertErd", func(ctx context.Context, input *UpsertERDHTTPInput, actor *Actor) (Success[kanban.ERDEntity], error) {
		b := input.Body
		ent, err := s.Kanban.UpsertERDEntity(ctx, actor.ID, input.ID, kanban.UpsertERDEntityInput{
			Code: b.Code, TableName: b.TableName, DescriptionMd: b.DescriptionMd,
			RLSEnabled: b.RLSEnabled, Columns: b.Columns, Indexes: b.Indexes,
			Relations: b.Relations, PosX: b.PosX, PosY: b.PosY,
		})
		return ok(ent), err
	})

	register[UpsertAPIContractHTTPInput, kanban.APIContract](s, "spec.upsertApiContract", func(ctx context.Context, input *UpsertAPIContractHTTPInput, actor *Actor) (Success[kanban.APIContract], error) {
		b := input.Body
		contract, err := s.Kanban.UpsertAPIContract(ctx, actor.ID, input.ID, kanban.UpsertAPIContractInput{
			Code: b.Code, Method: b.Method, Path: b.Path, Summary: b.Summary,
			AuthPolicy: b.AuthPolicy, RequestSchemaMd: b.RequestSchemaMd, ResponseSchemaMd: b.ResponseSchemaMd,
			ErrorCodes: b.ErrorCodes, FrCodes: b.FrCodes, ErdCodes: b.ErdCodes,
		})
		return ok(contract), err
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
			EpicCode: b.EpicCode, SprintCode: b.SprintCode, StoryPoints: b.StoryPoints,
			DependsOnCodes: b.DependsOnCodes, ErdCodes: b.ErdCodes, ApiCodes: b.ApiCodes, DodChecklist: b.DodChecklist,
			FrCodes: b.FrCodes, AdrCodes: b.AdrCodes, MockupCodes: b.MockupCodes, Labels: b.Labels,
		})
		return ok(task), err
	})

	register[TransitionTaskHTTPInput, kanban.Task](s, "task.transition", func(ctx context.Context, input *TransitionTaskHTTPInput, actor *Actor) (Success[kanban.Task], error) {
		b := input.Body
		ti := kanban.TransitionTaskInput{
			Status: b.Status, ExpectedVersion: b.ExpectedVersion, ExpectedOrderVersion: b.ExpectedOrderVersion,
			Placement: b.Placement, IdempotencyKey: b.IdempotencyKey, TransitionReason: b.TransitionReason,
			ReleaseLease: b.ReleaseLease, BlockedReason: b.BlockedReason,
			AssigneeUserID: b.AssigneeUserID, AssigneeLabel: b.AssigneeLabel, ClearAssignee: b.ClearAssignee,
			TouchedFiles: b.TouchedFiles, VerificationSummary: b.VerificationSummary, GitCommitSha: b.GitCommitSha,
			CompliedAdrCodes: b.CompliedAdrCodes, ActorLabel: actor.Email,
		}
		if b.TaskType != nil {
			ti.TaskType = *b.TaskType
			ti.UpdateTaskType = true
		}
		if b.Priority != nil {
			ti.Priority = *b.Priority
			ti.UpdatePriority = true
		}
		if b.Title != nil {
			ti.Title = *b.Title
			ti.UpdateTitle = true
		}
		if b.DescriptionMd != nil {
			ti.DescriptionMd = *b.DescriptionMd
			ti.UpdateDescriptionMd = true
		}
		if b.AcceptanceCriteriaMd != nil {
			ti.AcceptanceCriteriaMd = *b.AcceptanceCriteriaMd
			ti.UpdateAcceptanceCriteriaMd = true
		}
		if b.Labels != nil {
			ti.Labels = *b.Labels
			ti.UpdateLabels = true
		}
		if b.ReviewerLabel != nil {
			ti.ReviewerLabel = *b.ReviewerLabel
			ti.UpdateReviewerLabel = true
		}
		if b.EpicCode != nil {
			ti.EpicCode = *b.EpicCode
			ti.UpdateEpicCode = true
		}
		if b.SprintCode != nil {
			ti.SprintCode = *b.SprintCode
			ti.UpdateSprintCode = true
		}
		if b.StoryPoints != nil {
			ti.StoryPoints = *b.StoryPoints
			ti.UpdateStoryPoints = true
		}
		if b.DependsOnCodes != nil {
			ti.DependsOnCodes = *b.DependsOnCodes
			ti.UpdateDependsOn = true
		}
		if b.FrCodes != nil {
			ti.FrCodes = *b.FrCodes
			ti.UpdateFrCodes = true
		}
		if b.AdrCodes != nil {
			ti.AdrCodes = *b.AdrCodes
			ti.UpdateAdrCodes = true
		}
		if b.MockupCodes != nil {
			ti.MockupCodes = *b.MockupCodes
			ti.UpdateMockupCodes = true
		}
		if b.ErdCodes != nil {
			ti.ErdCodes = *b.ErdCodes
			ti.UpdateErdCodes = true
		}
		if b.ApiCodes != nil {
			ti.ApiCodes = *b.ApiCodes
			ti.UpdateApiCodes = true
		}
		if b.DodChecklist != nil {
			ti.DodChecklist = *b.DodChecklist
			ti.UpdateDodChecklist = true
		}
		task, err := s.Kanban.TransitionTask(ctx, actor.ID, input.ID, input.TaskID, ti)
		return ok(task), err
	})

	register[TaskIDInput, kanban.TaskCapsule](s, "task.capsule", func(ctx context.Context, input *TaskIDInput, actor *Actor) (Success[kanban.TaskCapsule], error) {
		capsule, err := s.Kanban.GetTaskCapsule(ctx, actor.ID, input.ID, input.TaskID)
		return ok(capsule), err
	})

	register[TaskIDInput, []kanban.TaskComment](s, "task.listComments", func(ctx context.Context, input *TaskIDInput, actor *Actor) (Success[[]kanban.TaskComment], error) {
		comments, err := s.Kanban.ListTaskComments(ctx, actor.ID, input.ID, input.TaskID)
		return ok(comments), err
	})

	register[AddTaskCommentHTTPInput, kanban.TaskComment](s, "task.addComment", func(ctx context.Context, input *AddTaskCommentHTTPInput, actor *Actor) (Success[kanban.TaskComment], error) {
		comment, err := s.Kanban.AddTaskComment(ctx, actor.ID, input.ID, input.TaskID, kanban.AddTaskCommentInput{
			AuthorLabel: actor.Email,
			Kind:        input.Body.Kind,
			BodyMd:      input.Body.BodyMd,
		})
		return ok(comment), err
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
