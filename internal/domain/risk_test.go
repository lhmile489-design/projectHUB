package domain

import "testing"

func date(value string) *string { return &value }

func TestRiskAC13ToAC15(t *testing.T) {
	risk := CalculateRisk("blocked", nil, date("2026-10-06"), 0, "2026-10-08")
	if risk.Level != RiskOverdue || risk.Reason != "已超过截止日期 2 天" {
		t.Fatalf("AC13 = %#v", risk)
	}
	risk = CalculateRisk("active", date("2026-09-01"), date("2026-10-31"), 10, "2026-10-08")
	if risk.Level != RiskSlipping || risk.TimeProgress == nil || *risk.TimeProgress != 62 || risk.DaysLeft == nil || *risk.DaysLeft != 23 {
		t.Fatalf("AC14 = %#v", risk)
	}
	risk = CalculateRisk("paused", date("2026-09-01"), date("2026-10-31"), 10, "2026-10-08")
	if risk.Level != RiskNormal {
		t.Fatalf("AC15 = %#v", risk)
	}
}

func TestRiskDecisionTable(t *testing.T) {
	tests := []struct {
		name       string
		status     string
		start      *string
		due        *string
		progress   int
		today      string
		want       string
		wantReason string
	}{
		{"done", "done", date("2026-09-01"), date("2026-10-01"), 100, "2026-10-08", RiskDone, "已交付"},
		{"overdue", "active", nil, date("2026-10-06"), 0, "2026-10-08", RiskOverdue, "已超过截止日期 2 天"},
		{"blocked", "blocked", nil, nil, 0, "2026-10-08", RiskBlocked, "处于阻塞状态，需要推动"},
		{"unscheduled", "active", nil, nil, 0, "2026-10-08", RiskUnscheduled, "未设置截止日期"},
		{"urgent today", "active", nil, date("2026-10-08"), 0, "2026-10-08", RiskUrgent, "今天到期"},
		{"urgent 3 days", "active", nil, date("2026-10-11"), 0, "2026-10-08", RiskUrgent, "只剩 3 天"},
		{"slipping", "active", date("2026-09-01"), date("2026-10-31"), 10, "2026-10-08", RiskSlipping, "时间已过 62% 但进度只有 10%"},
		{"soon", "active", nil, date("2026-10-12"), 0, "2026-10-08", RiskSoon, "还剩 4 天"},
		{"normal", "active", nil, date("2026-11-01"), 50, "2026-10-08", RiskNormal, "还剩 24 天，节奏正常"},
		{"paused no slipping", "paused", date("2026-09-01"), date("2026-10-31"), 10, "2026-10-08", RiskNormal, "还剩 23 天，节奏正常"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			risk := CalculateRisk(tt.status, tt.start, tt.due, tt.progress, tt.today)
			if risk.Level != tt.want || risk.Reason != tt.wantReason {
				t.Fatalf("risk = %#v, want %s / %s", risk, tt.want, tt.wantReason)
			}
		})
	}
}

func TestRiskSortCR01(t *testing.T) {
	order := []Risk{
		{Level: RiskOverdue, DaysLeft: intPtr(-2)},
		{Level: RiskBlocked},
		{Level: RiskUrgent, DaysLeft: intPtr(2)},
		{Level: RiskSlipping, DaysLeft: intPtr(10)},
		{Level: RiskSoon, DaysLeft: intPtr(5)},
		{Level: RiskUnscheduled},
		{Level: RiskNormal, DaysLeft: intPtr(20)},
		{Level: RiskDone},
	}
	for i := 0; i < len(order); i++ {
		for j := i + 1; j < len(order); j++ {
			if !RiskLess(order[i], "a", order[j], "b") {
				t.Fatalf("order %d should sort before %d: %#v %#v", i, j, order[i], order[j])
			}
		}
	}
	if RiskLess(Risk{Level: RiskNormal, DaysLeft: intPtr(2)}, "a", Risk{Level: RiskNormal, DaysLeft: intPtr(1)}, "b") {
		t.Fatal("same level must sort by days left")
	}
	if RiskLess(Risk{Level: RiskNormal, DaysLeft: intPtr(1)}, "b", Risk{Level: RiskNormal, DaysLeft: intPtr(1)}, "a") {
		t.Fatal("same level/days must sort by name")
	}
}

func TestDueThisWeekAC16(t *testing.T) {
	today := "2026-10-11" // Sunday
	weekStart, weekEnd, err := WeekRange(today)
	if err != nil {
		t.Fatal(err)
	}
	if weekStart != "2026-10-05" || weekEnd != "2026-10-11" {
		t.Fatalf("week = %s..%s", weekStart, weekEnd)
	}
	if !DueThisWeek(date("2026-10-11"), today, weekEnd) {
		t.Fatal("Sunday due date must be in this week")
	}
	if DueThisWeek(date("2026-10-12"), today, weekEnd) {
		t.Fatal("next Monday must not be in this week")
	}
	if DueThisWeek(date("2026-10-04"), today, weekEnd) {
		t.Fatal("previous Sunday must not be in this week")
	}
}

func intPtr(value int) *int { return &value }
