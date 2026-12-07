package domain

// My-task buckets from PRD F09.
const (
	TaskBucketOverdue     = "overdue"
	TaskBucketToday       = "today"
	TaskBucketThisWeek    = "thisWeek"
	TaskBucketLater       = "later"
	TaskBucketUnscheduled = "unscheduled"
)

// TaskBucket places a task due date into the my-task urgency buckets.
// thisWeek covers tomorrow through the Sunday of the current week.
func TaskBucket(dueDate *string, today, weekEnd string) string {
	if dueDate == nil {
		return TaskBucketUnscheduled
	}
	switch {
	case *dueDate < today:
		return TaskBucketOverdue
	case *dueDate == today:
		return TaskBucketToday
	case *dueDate <= weekEnd:
		return TaskBucketThisWeek
	default:
		return TaskBucketLater
	}
}

// TaskSortKey is the subset of a task needed for the project task order.
type TaskSortKey struct {
	ID        int64
	Status    string
	DueDate   *string
	Priority  string
	CreatedAt int64
}

// TaskLess implements F07 project task order: open first, due date ascending
// (null last), priority high→medium→low, then created time and id.
func TaskLess(a, b TaskSortKey) bool {
	aDone := a.Status == TaskStatusDone
	bDone := b.Status == TaskStatusDone
	if aDone != bDone {
		return !aDone
	}
	switch {
	case a.DueDate == nil && b.DueDate != nil:
		return false
	case a.DueDate != nil && b.DueDate == nil:
		return true
	case a.DueDate != nil && b.DueDate != nil && *a.DueDate != *b.DueDate:
		return *a.DueDate < *b.DueDate
	}
	if taskPriorityRank(a.Priority) != taskPriorityRank(b.Priority) {
		return taskPriorityRank(a.Priority) < taskPriorityRank(b.Priority)
	}
	if a.CreatedAt != b.CreatedAt {
		return a.CreatedAt < b.CreatedAt
	}
	return a.ID < b.ID
}

func taskPriorityRank(priority string) int {
	switch priority {
	case PriorityHigh:
		return 0
	case PriorityMedium:
		return 1
	case PriorityLow:
		return 2
	default:
		return 3
	}
}
