package domain

import "math"

// OverviewProject is the subset of a project needed for overview statistics.
type OverviewProject struct {
	Status    string
	Progress  int
	DueDate   *string
	RiskLevel string
}

// OverviewTaskCounts carries the current user's task counts.
type OverviewTaskCounts struct {
	Open     int
	Overdue  int
	DueToday int
}

// OverviewConclusion is the one-line conclusion input (PRD F10, CR02).
type OverviewConclusion struct {
	Kind        string `json:"kind"`
	Total       int    `json:"total"`
	Overdue     int    `json:"overdue"`
	Danger      int    `json:"danger"`
	Attention   int    `json:"attention"`
	DueThisWeek int    `json:"dueThisWeek"`
	AvgProgress *int   `json:"avgProgress"`
}

// OverviewNumbers is the VIEW-01 KPI result before list assembly.
type OverviewNumbers struct {
	TotalProjects       int
	ActiveProjects      int
	BlockedProjects     int
	AttentionProjects   int
	DangerProjects      int
	WatchProjects       int
	DueThisWeekProjects int
	OverdueTasks        int
	OverdueTaskProjects int
	MyOpenTasks         int
	MyOverdueTasks      int
	MyDueTodayTasks     int
	AvgProgress         *int
	Conclusion          OverviewConclusion
}

// ComputeOverview applies the single count definition used by VIEW-01 and the
// project-page filters. Projects must already exclude the trash.
func ComputeOverview(projects []OverviewProject, tasks OverviewTaskCounts, overdueTasks, overdueTaskProjects int, today, weekEnd string) OverviewNumbers {
	result := OverviewNumbers{
		TotalProjects:       len(projects),
		OverdueTasks:        overdueTasks,
		OverdueTaskProjects: overdueTaskProjects,
		MyOpenTasks:         tasks.Open,
		MyOverdueTasks:      tasks.Overdue,
		MyDueTodayTasks:     tasks.DueToday,
	}
	sum, count := 0, 0
	overdue := 0
	for _, project := range projects {
		if project.Status == ProjectStatusActive {
			result.ActiveProjects++
		}
		if project.Status == ProjectStatusBlocked {
			result.BlockedProjects++
		}
		if IsAttention(project.RiskLevel) {
			result.AttentionProjects++
		}
		if IsDanger(project.RiskLevel) {
			result.DangerProjects++
		}
		if project.RiskLevel == RiskSlipping || project.RiskLevel == RiskSoon {
			result.WatchProjects++
		}
		if project.RiskLevel == RiskOverdue {
			overdue++
		}
		if project.Status != ProjectStatusDone {
			sum += project.Progress
			count++
			if DueThisWeek(project.DueDate, today, weekEnd) {
				result.DueThisWeekProjects++
			}
		}
	}
	if count > 0 {
		value := int(math.Round(float64(sum) / float64(count)))
		result.AvgProgress = &value
	}
	kind := "normal"
	switch {
	case result.TotalProjects == 0:
		kind = "empty"
	case overdue > 0:
		kind = "overdue"
	case result.AttentionProjects > 0:
		kind = "attention"
	}
	result.Conclusion = OverviewConclusion{
		Kind:        kind,
		Total:       result.TotalProjects,
		Overdue:     overdue,
		Danger:      result.DangerProjects,
		Attention:   result.AttentionProjects,
		DueThisWeek: result.DueThisWeekProjects,
		AvgProgress: result.AvgProgress,
	}
	return result
}
