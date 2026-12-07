package domain

import (
	"fmt"
	"time"
)

const calendarLayout = "2006-01-02"

func parseCalendarDate(value string) (time.Time, error) {
	if len(value) != len(calendarLayout) {
		return time.Time{}, fmt.Errorf("%q is not a calendar date", value)
	}
	parsed, err := time.Parse(calendarLayout, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("%q is not a calendar date: %w", value, err)
	}
	if parsed.Format(calendarLayout) != value {
		return time.Time{}, fmt.Errorf("%q is not a calendar date", value)
	}
	return parsed, nil
}

// IsCalendarDate reports whether value is a real YYYY-MM-DD date.
func IsCalendarDate(value string) bool {
	_, err := parseCalendarDate(value)
	return err == nil
}

// AddDays adds calendar days to a YYYY-MM-DD date.
func AddDays(value string, days int) (string, error) {
	parsed, err := parseCalendarDate(value)
	if err != nil {
		return "", err
	}
	return parsed.AddDate(0, 0, days).Format(calendarLayout), nil
}

// DiffDays returns b minus a in calendar days.
func DiffDays(a, b string) (int, error) {
	start, err := parseCalendarDate(a)
	if err != nil {
		return 0, err
	}
	end, err := parseCalendarDate(b)
	if err != nil {
		return 0, err
	}
	return int(end.Sub(start) / (24 * time.Hour)), nil
}

// WeekRange returns the Monday and Sunday containing today.
func WeekRange(today string) (string, string, error) {
	parsed, err := parseCalendarDate(today)
	if err != nil {
		return "", "", err
	}
	offset := (int(parsed.Weekday()) + 6) % 7
	start := parsed.AddDate(0, 0, -offset)
	end := start.AddDate(0, 0, 6)
	return start.Format(calendarLayout), end.Format(calendarLayout), nil
}

// TodayIn formats the current date in loc as YYYY-MM-DD.
func TodayIn(now time.Time, loc *time.Location) string {
	if loc == nil {
		loc = time.Local
	}
	return now.In(loc).Format(calendarLayout)
}
