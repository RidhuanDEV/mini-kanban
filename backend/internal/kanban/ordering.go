package kanban

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"minikanban/backend/internal/fault"
)

const PositionStep int64 = 1000

var mentionPattern = regexp.MustCompile(`(?:^|[\s(])@([a-zA-Z0-9._-]+(?:@[a-zA-Z0-9.-]+)?)`)

var allowedCommentKinds = []string{
	"COMMENT",
	"REVISION_REQUEST",
	"BLOCK_NOTE",
	"REOPEN_NOTE",
	"APPROVAL_NOTE",
}

func validatePlacement(p *TaskPlacement) error {
	if p == nil {
		return nil
	}
	p.Mode = strings.ToLower(strings.TrimSpace(p.Mode))
	p.AnchorCode = strings.ToUpper(strings.TrimSpace(p.AnchorCode))
	if !slices.Contains([]string{"first", "last", "before", "after"}, p.Mode) {
		return fault.New(fault.Invalid, "placement.mode must be first, last, before, or after")
	}
	if (p.Mode == "before" || p.Mode == "after") && p.AnchorCode == "" {
		return fault.New(fault.Invalid, "placement.anchorCode is required for before/after placement")
	}
	if (p.Mode == "first" || p.Mode == "last") && p.AnchorCode != "" {
		return fault.New(fault.Invalid, "placement.anchorCode must be empty for first/last placement")
	}
	return nil
}

func isFabricatedEvidence(files []string, summary string) bool {
	if strings.EqualFold(strings.TrimSpace(summary), "Verified in Mini Kanban UI") {
		return true
	}
	for _, f := range files {
		if strings.EqualFold(strings.TrimSpace(strings.ReplaceAll(f, "\\", "/")), "docs/verified-by-owner.md") {
			return true
		}
	}
	return false
}

func extractMentions(body string) []string {
	matches := mentionPattern.FindAllStringSubmatch(body, -1)
	if len(matches) == 0 {
		return []string{}
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		handle := strings.ToLower(strings.TrimRight(strings.TrimSpace(m[1]), ".,;:!?)"))
		if handle == "" {
			continue
		}
		if _, dup := seen[handle]; dup {
			continue
		}
		seen[handle] = struct{}{}
		out = append(out, handle)
		if len(out) >= 20 {
			break
		}
	}
	return out
}

func computeTransitionPayloadHash(taskCodeOrID string, in TransitionTaskInput) string {
	type canonical struct {
		Task                       string          `json:"task"`
		Status                     string          `json:"status"`
		ExpectedVersion            int             `json:"expectedVersion"`
		ExpectedOrderVersion       int64           `json:"expectedOrderVersion"`
		Placement                  *TaskPlacement  `json:"placement,omitempty"`
		TransitionReason           string          `json:"transitionReason"`
		ReleaseLease               bool            `json:"releaseLease"`
		BlockedReason              string          `json:"blockedReason"`
		TaskType                   string          `json:"taskType"`
		UpdateTaskType             bool            `json:"updateTaskType"`
		Priority                   string          `json:"priority"`
		UpdatePriority             bool            `json:"updatePriority"`
		Title                      string          `json:"title"`
		UpdateTitle                bool            `json:"updateTitle"`
		DescriptionMd              string          `json:"descriptionMd"`
		UpdateDescriptionMd        bool            `json:"updateDescriptionMd"`
		AcceptanceCriteriaMd       string          `json:"acceptanceCriteriaMd"`
		UpdateAcceptanceCriteriaMd bool            `json:"updateAcceptanceCriteriaMd"`
		Labels                     []string        `json:"labels"`
		UpdateLabels               bool            `json:"updateLabels"`
		AssigneeUserID             string          `json:"assigneeUserId"`
		AssigneeLabel              string          `json:"assigneeLabel"`
		ClearAssignee              bool            `json:"clearAssignee"`
		ReviewerLabel              string          `json:"reviewerLabel"`
		UpdateReviewerLabel        bool            `json:"updateReviewerLabel"`
		EpicCode                   string          `json:"epicCode"`
		UpdateEpicCode             bool            `json:"updateEpicCode"`
		SprintCode                 string          `json:"sprintCode"`
		UpdateSprintCode           bool            `json:"updateSprintCode"`
		StoryPoints                int             `json:"storyPoints"`
		UpdateStoryPoints          bool            `json:"updateStoryPoints"`
		DependsOnCodes             []string        `json:"dependsOnCodes"`
		UpdateDependsOn            bool            `json:"updateDependsOn"`
		FrCodes                    []string        `json:"frCodes"`
		UpdateFrCodes              bool            `json:"updateFrCodes"`
		AdrCodes                   []string        `json:"adrCodes"`
		UpdateAdrCodes             bool            `json:"updateAdrCodes"`
		MockupCodes                []string        `json:"mockupCodes"`
		UpdateMockupCodes          bool            `json:"updateMockupCodes"`
		ErdCodes                   []string        `json:"erdCodes"`
		UpdateErdCodes             bool            `json:"updateErdCodes"`
		ApiCodes                   []string        `json:"apiCodes"`
		UpdateApiCodes             bool            `json:"updateApiCodes"`
		DodChecklist               []ChecklistItem `json:"dodChecklist"`
		UpdateDodChecklist         bool            `json:"updateDodChecklist"`
		TouchedFiles               []string        `json:"touchedFiles"`
		VerificationSummary        string          `json:"verificationSummary"`
		GitCommitSha               string          `json:"gitCommitSha"`
		CompliedAdrCodes           []string        `json:"compliedAdrCodes"`
	}
	payload := canonical{
		Task:                       strings.ToUpper(strings.TrimSpace(taskCodeOrID)),
		Status:                     in.Status,
		ExpectedVersion:            in.ExpectedVersion,
		ExpectedOrderVersion:       in.ExpectedOrderVersion,
		Placement:                  in.Placement,
		TransitionReason:           strings.TrimSpace(in.TransitionReason),
		ReleaseLease:               in.ReleaseLease,
		BlockedReason:              strings.TrimSpace(in.BlockedReason),
		TaskType:                   in.TaskType,
		UpdateTaskType:             in.UpdateTaskType,
		Priority:                   in.Priority,
		UpdatePriority:             in.UpdatePriority,
		Title:                      in.Title,
		UpdateTitle:                in.UpdateTitle,
		DescriptionMd:              in.DescriptionMd,
		UpdateDescriptionMd:        in.UpdateDescriptionMd,
		AcceptanceCriteriaMd:       in.AcceptanceCriteriaMd,
		UpdateAcceptanceCriteriaMd: in.UpdateAcceptanceCriteriaMd,
		Labels:                     dedupStrings(in.Labels),
		UpdateLabels:               in.UpdateLabels,
		AssigneeUserID:             in.AssigneeUserID,
		AssigneeLabel:              in.AssigneeLabel,
		ClearAssignee:              in.ClearAssignee,
		ReviewerLabel:              in.ReviewerLabel,
		UpdateReviewerLabel:        in.UpdateReviewerLabel,
		EpicCode:                   in.EpicCode,
		UpdateEpicCode:             in.UpdateEpicCode,
		SprintCode:                 in.SprintCode,
		UpdateSprintCode:           in.UpdateSprintCode,
		StoryPoints:                in.StoryPoints,
		UpdateStoryPoints:          in.UpdateStoryPoints,
		DependsOnCodes:             dedupStrings(in.DependsOnCodes),
		UpdateDependsOn:            in.UpdateDependsOn,
		FrCodes:                    dedupStrings(in.FrCodes),
		UpdateFrCodes:              in.UpdateFrCodes,
		AdrCodes:                   dedupStrings(in.AdrCodes),
		UpdateAdrCodes:             in.UpdateAdrCodes,
		MockupCodes:                dedupStrings(in.MockupCodes),
		UpdateMockupCodes:          in.UpdateMockupCodes,
		ErdCodes:                   dedupStrings(in.ErdCodes),
		UpdateErdCodes:             in.UpdateErdCodes,
		ApiCodes:                   dedupStrings(in.ApiCodes),
		UpdateApiCodes:             in.UpdateApiCodes,
		DodChecklist:               cloneChecklist(in.DodChecklist),
		UpdateDodChecklist:         in.UpdateDodChecklist,
		TouchedFiles:               dedupStrings(in.TouchedFiles),
		VerificationSummary:        strings.TrimSpace(in.VerificationSummary),
		GitCommitSha:               strings.TrimSpace(in.GitCommitSha),
		CompliedAdrCodes:           dedupStrings(in.CompliedAdrCodes),
	}
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// planColumnPosition calculates the persisted spaced integer position for a task
// placed into targetColumnTasks (already sorted by position ASC, id ASC).
// Returns (newPos, reindexedSiblingPositions, positionChanged, err).
func planColumnPosition(targetColumnTasks []Task, moving Task, sameColumn bool, placement *TaskPlacement) (int64, map[string]int64, bool, error) {
	if placement == nil {
		if sameColumn {
			return moving.Position, nil, false, nil
		}
		if len(targetColumnTasks) == 0 {
			return PositionStep, nil, true, nil
		}
		lastPos := targetColumnTasks[len(targetColumnTasks)-1].Position
		if lastPos <= 0 {
			lastPos = int64(len(targetColumnTasks)) * PositionStep
		}
		return lastPos + PositionStep, nil, true, nil
	}

	curIdx := -1
	others := make([]Task, 0, len(targetColumnTasks))
	for _, t := range targetColumnTasks {
		if t.ID == moving.ID {
			curIdx = len(others)
			continue
		}
		others = append(others, t)
	}

	targetIdx := len(others)
	switch placement.Mode {
	case "first":
		targetIdx = 0
	case "last":
		targetIdx = len(others)
	case "before", "after":
		if strings.EqualFold(placement.AnchorCode, moving.Code) {
			return moving.Position, nil, false, fault.New(fault.Invalid, "Cannot place a task relative to itself")
		}
		anchorIdx := -1
		for idx, item := range others {
			if strings.EqualFold(item.Code, placement.AnchorCode) || item.ID == placement.AnchorCode {
				anchorIdx = idx
				break
			}
		}
		if anchorIdx == -1 {
			return moving.Position, nil, false, fault.New(fault.Duplicate, fmt.Sprintf("ANCHOR_NOT_IN_COLUMN: %s is no longer in the target column; refresh and choose a new slot", placement.AnchorCode))
		}
		if placement.Mode == "before" {
			targetIdx = anchorIdx
		} else {
			targetIdx = anchorIdx + 1
		}
	}

	if sameColumn && curIdx == targetIdx {
		return moving.Position, nil, false, nil
	}

	if len(others) == 0 {
		return PositionStep, nil, true, nil
	}

	reindex := func() (int64, map[string]int64, bool, error) {
		reindexed := make(map[string]int64, len(others))
		var movingPos int64
		slot := int64(1)
		for idx := 0; idx <= len(others); idx++ {
			if idx == targetIdx {
				movingPos = slot * PositionStep
				slot++
			}
			if idx < len(others) {
				nextPos := slot * PositionStep
				if others[idx].Position != nextPos {
					reindexed[others[idx].ID] = nextPos
				}
				slot++
			}
		}
		return movingPos, reindexed, true, nil
	}

	if targetIdx == 0 {
		firstPos := others[0].Position
		if firstPos > PositionStep {
			return firstPos - PositionStep, nil, true, nil
		}
		if firstPos > 1 {
			return firstPos / 2, nil, true, nil
		}
		return reindex()
	}

	if targetIdx == len(others) {
		lastPos := others[len(others)-1].Position
		if lastPos <= 0 {
			return reindex()
		}
		return lastPos + PositionStep, nil, true, nil
	}

	prevPos := others[targetIdx-1].Position
	nextPos := others[targetIdx].Position
	if nextPos-prevPos > 1 {
		return prevPos + (nextPos-prevPos)/2, nil, true, nil
	}
	return reindex()
}

func hasNonPositionalMutation(in TransitionTaskInput, current Task) bool {
	if in.Status != current.Status {
		return true
	}
	if in.ReleaseLease && (current.ClaimedByAgent != "" || current.LeaseExpiresAt != nil) {
		return true
	}
	if in.UpdateTaskType || in.UpdatePriority || in.UpdateTitle || in.UpdateDescriptionMd || in.UpdateAcceptanceCriteriaMd ||
		in.UpdateLabels || in.ClearAssignee || in.AssigneeUserID != "" || in.AssigneeLabel != "" ||
		in.UpdateReviewerLabel || in.UpdateEpicCode || in.UpdateSprintCode || in.UpdateStoryPoints ||
		in.UpdateDependsOn || in.UpdateFrCodes || in.UpdateAdrCodes || in.UpdateMockupCodes ||
		in.UpdateErdCodes || in.UpdateApiCodes || in.UpdateDodChecklist {
		return true
	}
	if len(in.TouchedFiles) > 0 || strings.TrimSpace(in.VerificationSummary) != "" ||
		strings.TrimSpace(in.GitCommitSha) != "" || len(in.CompliedAdrCodes) > 0 ||
		strings.TrimSpace(in.TransitionReason) != "" {
		return true
	}
	if in.Status == "BLOCKED" && strings.TrimSpace(in.BlockedReason) != "" && in.BlockedReason != current.BlockedReason {
		return true
	}
	return false
}
