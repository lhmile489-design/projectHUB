package domain

import "testing"

func overviewDate(value string) *string { return &value }

func overviewProject(status string, progress int, dueDate *string, level string) OverviewProject {
	return OverviewProject{Status: status, Progress: progress, DueDate: dueDate, RiskLevel: level}
}

func TestComputeOverviewKPIs(t *testing.T) {
	projects := []OverviewProject{
		overviewProject("active", 30, overviewDate("2026-12-02"), RiskOverdue),
		overviewProject("blocked", 20, overviewDate("2026-12-20"), RiskBlocked),
		overviewProject("active", 70, overviewDate("2026-12-04"), RiskUrgent),
		overviewProject("active", 10, overviewDate("2026-12-14"), RiskSlipping),
		overviewProject("active", 60, overviewDate("2026-12-10"), RiskSoon),
		overviewProject("active", 0, nil, RiskUnscheduled),
		overviewProject("active", 50, overviewDate("2026-12-24"), RiskNormal),
		overviewProject("done", 100, overviewDate("2026-12-03"), RiskDone),
	}
	result := ComputeOverview(projects, OverviewTaskCounts{Open: 4, Overdue: 1, DueToday: 1},
		2, 2, "2026-12-04", "2026-12-06")
	if result.TotalProjects != 8 || result.ActiveProjects != 6 || result.BlockedProjects != 1 {
		t.Fatalf("project counts = %#v", result)
	}
	if result.AttentionProjects != 5 || result.DangerProjects != 3 || result.WatchProjects != 2 {
		t.Fatalf("attention counts = %#v", result)
	}
	if result.DueThisWeekProjects != 1 {
		t.Fatalf("dueThisWeek = %d, want 1", result.DueThisWeekProjects)
	}
	if result.MyOpenTasks != 4 || result.MyOverdueTasks != 1 || result.MyDueTodayTasks != 1 {
		t.Fatalf("my task counts = %#v", result)
	}
	if result.OverdueTasks != 2 || result.OverdueTaskProjects != 2 {
		t.Fatalf("overdue task counts = %#v", result)
	}
	if result.AvgProgress == nil || *result.AvgProgress != 34 {
		t.Fatalf("avgProgress = %#v, want 34", result.AvgProgress)
	}
	conclusion := result.Conclusion
	if conclusion.Kind != "overdue" || conclusion.Total != 8 || conclusion.Overdue != 1 ||
		conclusion.Danger != 3 || conclusion.Attention != 5 || conclusion.DueThisWeek != 1 {
		t.Fatalf("conclusion = %#v", conclusion)
	}
	if conclusion.AvgProgress == nil || *conclusion.AvgProgress != 34 {
		t.Fatalf("conclusion avgProgress = %#v", conclusion.AvgProgress)
	}
}

func TestComputeOverviewConclusionKinds(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		result := ComputeOverview(nil, OverviewTaskCounts{}, 0, 0, "2026-12-04", "2026-12-06")
		if result.Conclusion.Kind != "empty" || result.Conclusion.Total != 0 || result.AvgProgress != nil {
			t.Fatalf("empty = %#v", result.Conclusion)
		}
	})
	t.Run("attention", func(t *testing.T) {
		result := ComputeOverview([]OverviewProject{
			overviewProject("active", 60, overviewDate("2026-12-10"), RiskSoon),
		}, OverviewTaskCounts{}, 0, 0, "2026-12-04", "2026-12-06")
		if result.Conclusion.Kind != "attention" || result.Conclusion.Attention != 1 || result.Conclusion.Overdue != 0 {
			t.Fatalf("attention = %#v", result.Conclusion)
		}
	})
	t.Run("normal with no open project", func(t *testing.T) {
		result := ComputeOverview([]OverviewProject{
			overviewProject("done", 100, overviewDate("2026-12-03"), RiskDone),
		}, OverviewTaskCounts{}, 0, 0, "2026-12-04", "2026-12-06")
		if result.Conclusion.Kind != "normal" || result.Conclusion.Total != 1 || result.AvgProgress != nil {
			t.Fatalf("normal = %#v", result.Conclusion)
		}
	})
}

func TestComputeOverviewRounding(t *testing.T) {
	result := ComputeOverview([]OverviewProject{
		overviewProject("active", 42, overviewDate("2026-12-24"), RiskNormal),
		overviewProject("active", 43, overviewDate("2026-12-24"), RiskNormal),
	}, OverviewTaskCounts{}, 0, 0, "2026-12-04", "2026-12-06")
	if result.AvgProgress == nil || *result.AvgProgress != 43 {
		t.Fatalf("avgProgress = %#v, want 43", result.AvgProgress)
	}
}

func TestComputeOverviewDueThisWeek(t *testing.T) {
	t.Run("friday", func(t *testing.T) {
		projects := []OverviewProject{
			overviewProject("active", 0, overviewDate("2026-12-04"), RiskUrgent),
			overviewProject("active", 0, overviewDate("2026-12-06"), RiskSoon),
			overviewProject("active", 0, overviewDate("2026-12-03"), RiskOverdue),
			overviewProject("active", 0, overviewDate("2026-12-07"), RiskSoon),
			overviewProject("done", 100, overviewDate("2026-12-05"), RiskDone),
		}
		result := ComputeOverview(projects, OverviewTaskCounts{}, 0, 0, "2026-12-04", "2026-12-06")
		if result.DueThisWeekProjects != 2 {
			t.Fatalf("dueThisWeek = %d, want 2", result.DueThisWeekProjects)
		}
	})
	t.Run("sunday", func(t *testing.T) {
		projects := []OverviewProject{
			overviewProject("active", 0, overviewDate("2026-12-06"), RiskUrgent),
			overviewProject("active", 0, overviewDate("2026-12-07"), RiskSoon),
			overviewProject("active", 0, overviewDate("2026-12-05"), RiskOverdue),
		}
		result := ComputeOverview(projects, OverviewTaskCounts{}, 0, 0, "2026-12-06", "2026-12-06")
		if result.DueThisWeekProjects != 1 {
			t.Fatalf("dueThisWeek = %d, want 1", result.DueThisWeekProjects)
		}
	})
}
