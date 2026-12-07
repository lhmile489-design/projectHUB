package domain

import "testing"

func TestTaskLess(t *testing.T) {
	early, late := "2026-12-01", "2026-12-20"
	openEarly := TaskSortKey{ID: 1, Status: TaskStatusTodo, DueDate: &early, Priority: PriorityLow, CreatedAt: 1}
	openLateHigh := TaskSortKey{ID: 2, Status: TaskStatusTodo, DueDate: &late, Priority: PriorityHigh, CreatedAt: 1}
	openNoDue := TaskSortKey{ID: 3, Status: TaskStatusTodo, DueDate: nil, Priority: PriorityHigh, CreatedAt: 1}
	done := TaskSortKey{ID: 4, Status: TaskStatusDone, DueDate: &early, Priority: PriorityHigh, CreatedAt: 1}
	if !TaskLess(openEarly, openLateHigh) {
		t.Fatal("open early should sort before open late")
	}
	if !TaskLess(openLateHigh, openNoDue) {
		t.Fatal("due date should sort before no due date")
	}
	if !TaskLess(openNoDue, done) {
		t.Fatal("open should sort before done")
	}
	sameDueLow := TaskSortKey{ID: 5, Status: TaskStatusTodo, DueDate: &early, Priority: PriorityLow, CreatedAt: 2}
	sameDueHigh := TaskSortKey{ID: 6, Status: TaskStatusTodo, DueDate: &early, Priority: PriorityHigh, CreatedAt: 2}
	if !TaskLess(sameDueHigh, sameDueLow) {
		t.Fatal("high priority should sort first")
	}
	sameDueCreatedLater := TaskSortKey{ID: 7, Status: TaskStatusTodo, DueDate: &early, Priority: PriorityHigh, CreatedAt: 3}
	if !TaskLess(sameDueHigh, sameDueCreatedLater) {
		t.Fatal("earlier created task should sort first")
	}
	if TaskLess(openEarly, openEarly) {
		t.Fatal("equal keys must not be less")
	}
}

func TestTaskBucket(t *testing.T) {
	today, weekEnd := "2026-12-04", "2026-12-06"
	date := func(value string) *string { return &value }
	cases := []struct {
		name    string
		dueDate *string
		today   string
		weekEnd string
		want    string
	}{
		{name: "before today", dueDate: date("2026-12-02"), today: today, weekEnd: weekEnd, want: TaskBucketOverdue},
		{name: "today", dueDate: date("2026-12-04"), today: today, weekEnd: weekEnd, want: TaskBucketToday},
		{name: "tomorrow is this week", dueDate: date("2026-12-05"), today: today, weekEnd: weekEnd, want: TaskBucketThisWeek},
		{name: "week end is this week", dueDate: date("2026-12-06"), today: today, weekEnd: weekEnd, want: TaskBucketThisWeek},
		{name: "after week end is later", dueDate: date("2026-12-07"), today: today, weekEnd: weekEnd, want: TaskBucketLater},
		{name: "no due date", dueDate: nil, today: today, weekEnd: weekEnd, want: TaskBucketUnscheduled},
		{name: "sunday has no this week", dueDate: date("2026-12-07"), today: "2026-12-06", weekEnd: "2026-12-06", want: TaskBucketLater},
		{name: "sunday today", dueDate: date("2026-12-06"), today: "2026-12-06", weekEnd: "2026-12-06", want: TaskBucketToday},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := TaskBucket(tc.dueDate, tc.today, tc.weekEnd); got != tc.want {
				t.Fatalf("TaskBucket = %q, want %q", got, tc.want)
			}
		})
	}
}
