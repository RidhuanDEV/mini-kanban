package kanban

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"minikanban/backend/internal/fault"
)

func detectDependencyCycle(tasks []Task, taskCode string, deps []string) error {
	cleanDeps := dedupStrings(deps)
	upperCode := strings.ToUpper(strings.TrimSpace(taskCode))
	if upperCode != "" && slices.Contains(cleanDeps, upperCode) {
		return fault.New(fault.Invalid, fmt.Sprintf("Task %s cannot depend on itself", upperCode))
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
	var dfs func(node string) bool
	dfs = func(node string) bool {
		if visiting[node] {
			return true
		}
		if visited[node] {
			return false
		}
		visiting[node] = true
		for _, next := range graph[node] {
			if dfs(strings.ToUpper(next)) {
				return true
			}
		}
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
			return fault.New(fault.Invalid, "DAG_CYCLE_DETECTED: circular dependency detected around "+n)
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
	cycleCount := 0

	sprintCommitted := map[string]int{}
	sprintCompleted := map[string]int{}

	for _, t := range wb.Tasks {
		if t.TaskType == "REFACTOR" {
			refactorTasks++
		}
		if t.StartedAt != nil && t.CompletedAt != nil && !t.CompletedAt.Before(*t.StartedAt) {
			cycleSum += t.CompletedAt.Sub(*t.StartedAt).Hours()
			cycleCount++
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

	metrics.RemainingPoints = max(0, metrics.TotalPoints-metrics.CompletedPoints)
	if cycleCount > 0 {
		metrics.AvgCycleTimeHrs = math.Round((cycleSum/float64(cycleCount))*10) / 10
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
