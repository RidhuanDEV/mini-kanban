package kanban

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"minikanban/backend/internal/fault"
)

func detectDependencyCycle(tasks []Task, taskCode string, deps []string) error {
	cleanDeps := dedupStrings(deps)
	upperCode := strings.ToUpper(strings.TrimSpace(taskCode))
	if upperCode != "" && slices.Contains(cleanDeps, upperCode) {
		return fault.New(fault.Invalid, fmt.Sprintf("DAG_CYCLE_DETECTED: %s -> %s (cannot depend on itself)", upperCode, upperCode))
	}
	graph := map[string][]string{}
	for _, t := range tasks {
		graph[t.Code] = t.DependsOnCodes
	}
	if upperCode != "" {
		graph[upperCode] = cleanDeps
	}
	visiting := map[string]bool{}
	visited := map[string]bool{}
	var stack []string
	var cycleChain []string
	var dfs func(node string) bool
	dfs = func(node string) bool {
		if visiting[node] {
			idx := slices.Index(stack, node)
			if idx >= 0 {
				cycleChain = append(append([]string{}, stack[idx:]...), node)
			} else {
				cycleChain = []string{node, node}
			}
			return true
		}
		if visited[node] {
			return false
		}
		visiting[node] = true
		stack = append(stack, node)
		for _, next := range graph[node] {
			if dfs(strings.ToUpper(next)) {
				return true
			}
		}
		stack = stack[:len(stack)-1]
		visiting[node] = false
		visited[node] = true
		return false
	}
	nodes := make([]string, 0, len(graph))
	for k := range graph {
		nodes = append(nodes, k)
	}
	sort.Strings(nodes)
	for _, n := range nodes {
		if dfs(n) {
			return fault.New(fault.Invalid, "DAG_CYCLE_DETECTED: "+strings.Join(cycleChain, " -> "))
		}
	}
	return nil
}

func unmetDependencies(tasks []Task, deps []string) []string {
	statusByCode := map[string]string{}
	for _, t := range tasks {
		statusByCode[t.Code] = t.Status
	}
	missing := []string{}
	for _, dep := range dedupStrings(deps) {
		upper := strings.ToUpper(dep)
		if st, ok := statusByCode[upper]; !ok || st != "DONE" {
			missing = append(missing, upper)
		}
	}
	sort.Strings(missing)
	return missing
}

func computeSprintMetrics(wb ProjectWorkbench) SprintMetrics {
	metrics := SprintMetrics{
		Burndown: []BurndownPoint{},
		Velocity: []SprintVelocityPoint{},
	}

	var activeSprint *Sprint
	for i := range wb.Sprints {
		if wb.Sprints[i].Status == "ACTIVE" {
			activeSprint = &wb.Sprints[i]
			metrics.ActiveSprintCode = activeSprint.Code
			break
		}
	}

	totalTasks := len(wb.Tasks)
	refactorTasks := 0
	var cycleSum float64
	cycleSamples := []float64{}
	now := time.Now().UTC()

	sprintCommitted := map[string]int{}
	sprintCompleted := map[string]int{}

	for _, t := range wb.Tasks {
		if t.TaskType == "REFACTOR" {
			refactorTasks++
		}
		switch t.Status {
		case "IN_PROGRESS":
			metrics.ActiveWipCount++
			metrics.InFlowWipCount++
		case "BLOCKED":
			metrics.BlockedCount++
			metrics.InFlowWipCount++
			refTime := t.StatusChangedAt
			if refTime.IsZero() {
				refTime = t.UpdatedAt
			}
			if !refTime.IsZero() && now.After(refTime) {
				age := now.Sub(refTime).Hours()
				if age > metrics.OldestBlockedAgeHrs {
					metrics.OldestBlockedAgeHrs = math.Round(age*10) / 10
				}
			}
		case "IN_REVIEW":
			metrics.ReviewCount++
			metrics.InFlowWipCount++
			refTime := t.StatusChangedAt
			if refTime.IsZero() {
				refTime = t.UpdatedAt
			}
			if !refTime.IsZero() && now.After(refTime) {
				age := now.Sub(refTime).Hours()
				if age > metrics.OldestReviewAgeHrs {
					metrics.OldestReviewAgeHrs = math.Round(age*10) / 10
				}
			}
		case "DONE":
			metrics.CompletedUniqueCount++
		case "CANCELLED":
			metrics.CancelledCount++
		}
		metrics.ReopenEventsCount += t.ReopenCount
		if t.StartedAt != nil && t.CompletedAt != nil && !t.CompletedAt.Before(*t.StartedAt) {
			hrs := t.CompletedAt.Sub(*t.StartedAt).Hours()
			cycleSum += hrs
			cycleSamples = append(cycleSamples, hrs)
		}
		if t.SprintCode != "" {
			sprintCommitted[t.SprintCode] += t.StoryPoints
			if t.Status == "DONE" {
				sprintCompleted[t.SprintCode] += t.StoryPoints
			}
		}
		inScope := (activeSprint != nil && t.SprintCode == activeSprint.Code) || (activeSprint == nil && t.Status != "CANCELLED")
		if inScope && t.Status != "CANCELLED" {
			metrics.TotalPoints += t.StoryPoints
			if t.Status == "DONE" {
				metrics.CompletedPoints += t.StoryPoints
			}
		}
	}

	for _, ev := range wb.StatusEvents {
		if ev.ToStatus == "DONE" && ev.FromStatus != "DONE" {
			metrics.CompletedEventsCount++
		}
	}
	if metrics.CompletedEventsCount < metrics.CompletedUniqueCount {
		metrics.CompletedEventsCount = metrics.CompletedUniqueCount
	}

	metrics.RemainingPoints = max(0, metrics.TotalPoints-metrics.CompletedPoints)
	metrics.CycleTimeSampleSize = len(cycleSamples)
	if len(cycleSamples) > 0 {
		sort.Float64s(cycleSamples)
		metrics.AvgCycleTimeHrs = math.Round((cycleSum/float64(len(cycleSamples)))*10) / 10
		metrics.CycleTimeP50Hrs = math.Round(percentileFloat(cycleSamples, 0.50)*10) / 10
		metrics.CycleTimeP85Hrs = math.Round(percentileFloat(cycleSamples, 0.85)*10) / 10
	}
	if totalTasks > 0 {
		metrics.RefactorRatioPct = math.Round((float64(refactorTasks)/float64(totalTasks))*1000) / 10
	}

	// Build 7-point illustrative linear burndown trajectory anchored strictly on real total/remaining points.
	const totalDays = 7
	if metrics.TotalPoints > 0 {
		for day := 0; day <= totalDays; day++ {
			ideal := int(math.Round(float64(metrics.TotalPoints) * float64(totalDays-day) / float64(totalDays)))
			rem := metrics.RemainingPoints
			if day == 0 {
				rem = metrics.TotalPoints
			} else if day < totalDays {
				progress := float64(day) / float64(totalDays)
				rem = int(math.Round(float64(metrics.TotalPoints) - float64(metrics.CompletedPoints)*progress))
			}
			metrics.Burndown = append(metrics.Burndown, BurndownPoint{Day: day, Ideal: ideal, Remaining: max(0, rem)})
		}
	}

	sprintsSorted := append([]Sprint{}, wb.Sprints...)
	sort.Slice(sprintsSorted, func(i, j int) bool { return sprintsSorted[i].Code < sprintsSorted[j].Code })
	for _, sp := range sprintsSorted {
		if sp.Status == "CLOSED" || sp.Status == "ACTIVE" {
			metrics.Velocity = append(metrics.Velocity, SprintVelocityPoint{
				SprintCode: sp.Code,
				Committed:  sprintCommitted[sp.Code],
				Completed:  sprintCompleted[sp.Code],
			})
		}
	}

	rtm := computeRTM(wb)
	if len(rtm) > 0 {
		verified := 0
		for _, r := range rtm {
			if r.Status == "VERIFIED" {
				verified++
			}
		}
		metrics.RtmCoveragePct = math.Round((float64(verified)/float64(len(rtm)))*1000) / 10
	}
	return metrics
}

func computeRTM(wb ProjectWorkbench) []RTMRow {
	rows := make([]RTMRow, 0, len(wb.Requirements))
	for _, req := range wb.Requirements {
		apiSet := map[string]struct{}{}
		erdSet := map[string]struct{}{}
		mockSet := map[string]struct{}{}
		taskCodes := []string{}
		done := 0

		for _, api := range wb.APIContracts {
			if slices.Contains(api.FrCodes, req.Code) {
				apiSet[api.Code] = struct{}{}
				for _, ec := range api.ErdCodes {
					erdSet[ec] = struct{}{}
				}
			}
		}
		for _, t := range wb.Tasks {
			if t.Status == "CANCELLED" || !slices.Contains(t.FrCodes, req.Code) {
				continue
			}
			taskCodes = append(taskCodes, t.Code)
			if t.Status == "DONE" {
				done++
			}
			for _, ac := range t.ApiCodes {
				apiSet[ac] = struct{}{}
			}
			for _, ec := range t.ErdCodes {
				erdSet[ec] = struct{}{}
			}
			for _, mc := range t.MockupCodes {
				mockSet[mc] = struct{}{}
			}
		}

		status := "GAP_NO_TASK"
		if len(taskCodes) > 0 {
			if done == len(taskCodes) {
				status = "VERIFIED"
			} else {
				status = "IN_PROGRESS"
			}
		}

		rows = append(rows, RTMRow{
			FRCode:     req.Code,
			FRTitle:    req.Title,
			Priority:   req.Priority,
			APICodes:   sortedKeys(apiSet),
			ERDCodes:   sortedKeys(erdSet),
			MockCodes:  sortedKeys(mockSet),
			TaskCodes:  taskCodes,
			DoneTasks:  done,
			TotalTasks: len(taskCodes),
			Status:     status,
		})
	}
	return rows
}

func sortedKeys(set map[string]struct{}) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func percentileFloat(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	if len(sorted) == 1 {
		return sorted[0]
	}
	idx := int(math.Ceil(p*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

func erdBreakingChange(oldEntity ERDEntity, nextColumns []ERDColumn) bool {
	nextByName := map[string]ERDColumn{}
	for _, c := range nextColumns {
		nextByName[strings.ToLower(c.Name)] = c
	}
	for _, oldCol := range oldEntity.Columns {
		nc, exists := nextByName[strings.ToLower(oldCol.Name)]
		if !exists || !strings.EqualFold(nc.DataType, oldCol.DataType) {
			return true
		}
	}
	return false
}

func buildMermaidERD(entities []ERDEntity) string {
	var b strings.Builder
	b.WriteString("erDiagram\n")
	if len(entities) == 0 {
		return b.String()
	}
	byCode := map[string]string{}
	for _, e := range entities {
		byCode[e.Code] = e.TableName
		byCode[e.TableName] = e.TableName
		fmt.Fprintf(&b, "  %s {\n", e.TableName)
		for _, col := range e.Columns {
			keyTag := ""
			if col.PrimaryKey {
				keyTag = " PK"
			} else if col.ForeignKey != "" {
				keyTag = " FK"
			}
			colType := strings.ReplaceAll(strings.TrimSpace(col.DataType), " ", "_")
			if colType == "" {
				colType = "text"
			}
			fmt.Fprintf(&b, "    %s %s%s\n", colType, col.Name, keyTag)
		}
		b.WriteString("  }\n")
	}
	for _, e := range entities {
		for _, rel := range e.Relations {
			target, ok := byCode[rel.TargetEntity]
			if !ok {
				target = rel.TargetEntity
			}
			symbol := "||--o{"
			switch rel.Cardinality {
			case "1:1":
				symbol = "||--||"
			case "N:M":
				symbol = "}o--o{"
			}
			lbl := strings.ReplaceAll(strings.TrimSpace(rel.Label), `"`, "")
			if lbl == "" {
				lbl = "relates"
			}
			fmt.Fprintf(&b, "  %s %s %s : \"%s\"\n", e.TableName, symbol, target, lbl)
		}
	}
	return b.String()
}
