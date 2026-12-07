package domain

import (
	"fmt"
	"math"
)

// Risk is the API 2.2 derived risk object.
type Risk struct {
	Level        string `json:"level"`
	Reason       string `json:"reason"`
	DaysLeft     *int   `json:"daysLeft"`
	TimeProgress *int   `json:"timeProgress"`
}

// CalculateRisk applies the F09 decision order.
func CalculateRisk(status string, startDate, dueDate *string, progress int, today string) Risk {
	risk := Risk{Level: RiskNormal}
	if dueDate != nil {
		days, err := DiffDays(today, *dueDate)
		if err == nil {
			risk.DaysLeft = &days
		}
	}
	if startDate != nil && dueDate != nil {
		total, errTotal := DiffDays(*startDate, *dueDate)
		elapsed, errElapsed := DiffDays(*startDate, today)
		if errTotal == nil && errElapsed == nil && total > 0 {
			value := int(math.Round(float64(elapsed) * 100 / float64(total)))
			if value < 0 {
				value = 0
			}
			if value > 100 {
				value = 100
			}
			risk.TimeProgress = &value
		}
	}

	if status == "done" {
		risk.Level = RiskDone
		risk.Reason = "已交付"
		return risk
	}
	if risk.DaysLeft != nil && *risk.DaysLeft < 0 {
		risk.Level = RiskOverdue
		risk.Reason = fmt.Sprintf("已超过截止日期 %d 天", -*risk.DaysLeft)
		return risk
	}
	if status == "blocked" {
		risk.Level = RiskBlocked
		risk.Reason = "处于阻塞状态，需要推动"
		return risk
	}
	if dueDate == nil {
		risk.Level = RiskUnscheduled
		risk.Reason = "未设置截止日期"
		return risk
	}
	days := *risk.DaysLeft
	if days <= 3 {
		risk.Level = RiskUrgent
		if days == 0 {
			risk.Reason = "今天到期"
		} else {
			risk.Reason = fmt.Sprintf("只剩 %d 天", days)
		}
		return risk
	}
	if status != "paused" && risk.TimeProgress != nil && *risk.TimeProgress-progress >= 30 {
		risk.Level = RiskSlipping
		risk.Reason = fmt.Sprintf("时间已过 %d%% 但进度只有 %d%%", *risk.TimeProgress, progress)
		return risk
	}
	if days <= 7 {
		risk.Level = RiskSoon
		risk.Reason = fmt.Sprintf("还剩 %d 天", days)
		return risk
	}
	risk.Level = RiskNormal
	risk.Reason = fmt.Sprintf("还剩 %d 天，节奏正常", days)
	return risk
}

// RiskLess is the CR01 display order.
func RiskLess(a Risk, aName string, b Risk, bName string) bool {
	rankA, rankB := riskRank(a.Level), riskRank(b.Level)
	if rankA != rankB {
		return rankA < rankB
	}
	switch {
	case a.DaysLeft == nil && b.DaysLeft != nil:
		return false
	case a.DaysLeft != nil && b.DaysLeft == nil:
		return true
	case a.DaysLeft != nil && b.DaysLeft != nil && *a.DaysLeft != *b.DaysLeft:
		return *a.DaysLeft < *b.DaysLeft
	default:
		return aName < bName
	}
}

// DueThisWeek reports whether dueDate is between today and weekEnd inclusive.
func DueThisWeek(dueDate *string, today, weekEnd string) bool {
	if dueDate == nil {
		return false
	}
	return *dueDate >= today && *dueDate <= weekEnd
}

// IsAttention reports whether a level is in the "needs attention" set.
func IsAttention(level string) bool {
	switch level {
	case RiskOverdue, RiskBlocked, RiskUrgent, RiskSlipping, RiskSoon:
		return true
	default:
		return false
	}
}

// IsDanger reports whether a level is in the danger subset.
func IsDanger(level string) bool {
	switch level {
	case RiskOverdue, RiskBlocked, RiskUrgent:
		return true
	default:
		return false
	}
}

func riskRank(level string) int {
	switch level {
	case RiskOverdue:
		return 0
	case RiskBlocked:
		return 1
	case RiskUrgent:
		return 2
	case RiskSlipping:
		return 3
	case RiskSoon:
		return 4
	case RiskUnscheduled:
		return 5
	case RiskNormal:
		return 6
	case RiskDone:
		return 7
	default:
		return 8
	}
}
