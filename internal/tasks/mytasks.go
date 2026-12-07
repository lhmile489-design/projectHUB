package tasks

import (
	"context"
	"fmt"
	"sort"
	"time"

	"projecthub/internal/domain"
)

// ProjectRef is the project summary attached to a my-task item.
type ProjectRef struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	GroupID int64  `json:"groupId"`
}

// TaskWithProject is a Task plus its project reference (TSK-05).
type TaskWithProject struct {
	Task
	Project ProjectRef `json:"project"`
}

// MyTaskBuckets holds the five open-task urgency buckets.
type MyTaskBuckets struct {
	Overdue     []TaskWithProject `json:"overdue"`
	Today       []TaskWithProject `json:"today"`
	ThisWeek    []TaskWithProject `json:"thisWeek"`
	Later       []TaskWithProject `json:"later"`
	Unscheduled []TaskWithProject `json:"unscheduled"`
}

// MyTasks is the TSK-05 response. Open uses Today/WeekEnd/Buckets,
// done30 uses Items; the pointers keep empty arrays encoded as [].
type MyTasks struct {
	Today   string             `json:"today,omitempty"`
	WeekEnd string             `json:"weekEnd,omitempty"`
	Buckets *MyTaskBuckets     `json:"buckets,omitempty"`
	Items   *[]TaskWithProject `json:"items,omitempty"`
}

// Mine returns the current user's tasks for view "open" or "done30".
func (s *Service) Mine(ctx context.Context, actor Actor, view string) (MyTasks, error) {
	switch view {
	case "open":
		return s.mineOpen(ctx, actor)
	case "done30":
		return s.mineDone30(ctx, actor)
	default:
		return MyTasks{}, validation("view", "enum", "view 只支持 open 或 done30")
	}
}

func (s *Service) mineOpen(ctx context.Context, actor Actor) (MyTasks, error) {
	today := domain.TodayIn(s.now(), time.Local)
	_, weekEnd, err := domain.WeekRange(today)
	if err != nil {
		return MyTasks{}, fmt.Errorf("week range: %w", err)
	}
	rows, err := s.DB.QueryContext(ctx, taskSelect+`
		WHERE t.assignee_id = ? AND p.trashed_at IS NULL AND t.status <> 'done'`, actor.ID)
	if err != nil {
		return MyTasks{}, fmt.Errorf("list my tasks: %w", err)
	}
	defer func() { _ = rows.Close() }()

	memberProjects, err := s.memberProjects(ctx, actor.ID)
	if err != nil {
		return MyTasks{}, err
	}
	buckets := &MyTaskBuckets{
		Overdue:     []TaskWithProject{},
		Today:       []TaskWithProject{},
		ThisWeek:    []TaskWithProject{},
		Later:       []TaskWithProject{},
		Unscheduled: []TaskWithProject{},
	}
	for rows.Next() {
		task, err := scanTask(rows, nil)
		if err != nil {
			return MyTasks{}, err
		}
		item := TaskWithProject{
			Task:    task,
			Project: ProjectRef{ID: task.ProjectID, Name: task.projectName, GroupID: task.projectGroupID},
		}
		item.AssigneeInProject = memberProjects[task.ProjectID]
		switch domain.TaskBucket(task.DueDate, today, weekEnd) {
		case domain.TaskBucketOverdue:
			buckets.Overdue = append(buckets.Overdue, item)
		case domain.TaskBucketToday:
			buckets.Today = append(buckets.Today, item)
		case domain.TaskBucketThisWeek:
			buckets.ThisWeek = append(buckets.ThisWeek, item)
		case domain.TaskBucketLater:
			buckets.Later = append(buckets.Later, item)
		default:
			buckets.Unscheduled = append(buckets.Unscheduled, item)
		}
	}
	if err := rows.Err(); err != nil {
		return MyTasks{}, fmt.Errorf("iterate my tasks: %w", err)
	}
	sortMyTasks(buckets.Overdue)
	sortMyTasks(buckets.Today)
	sortMyTasks(buckets.ThisWeek)
	sortMyTasks(buckets.Later)
	sortMyTasks(buckets.Unscheduled)
	return MyTasks{Today: today, WeekEnd: weekEnd, Buckets: buckets}, nil
}

func (s *Service) mineDone30(ctx context.Context, actor Actor) (MyTasks, error) {
	threshold := s.now().AddDate(0, 0, -30).UnixMilli()
	rows, err := s.DB.QueryContext(ctx, taskSelect+`
		WHERE t.assignee_id = ? AND p.trashed_at IS NULL AND t.status = 'done'
			AND t.completed_at IS NOT NULL AND t.completed_at >= ?
		ORDER BY t.completed_at DESC, t.id DESC`, actor.ID, threshold)
	if err != nil {
		return MyTasks{}, fmt.Errorf("list done tasks: %w", err)
	}
	defer func() { _ = rows.Close() }()

	memberProjects, err := s.memberProjects(ctx, actor.ID)
	if err != nil {
		return MyTasks{}, err
	}
	items := []TaskWithProject{}
	for rows.Next() {
		task, err := scanTask(rows, nil)
		if err != nil {
			return MyTasks{}, err
		}
		item := TaskWithProject{
			Task:    task,
			Project: ProjectRef{ID: task.ProjectID, Name: task.projectName, GroupID: task.projectGroupID},
		}
		item.AssigneeInProject = memberProjects[task.ProjectID]
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return MyTasks{}, fmt.Errorf("iterate done tasks: %w", err)
	}
	return MyTasks{Items: &items}, nil
}

func (s *Service) memberProjects(ctx context.Context, userID int64) (map[int64]bool, error) {
	rows, err := s.DB.QueryContext(ctx,
		"SELECT project_id FROM project_members WHERE user_id = ?", userID)
	if err != nil {
		return nil, fmt.Errorf("list member projects: %w", err)
	}
	defer func() { _ = rows.Close() }()
	projects := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan member project: %w", err)
		}
		projects[id] = true
	}
	return projects, rows.Err()
}

func sortMyTasks(items []TaskWithProject) {
	sort.SliceStable(items, func(i, j int) bool {
		return domain.TaskLess(TaskSortKey(items[i].Task), TaskSortKey(items[j].Task))
	})
}

// CountOverdue returns the number of open overdue tasks and the number of
// distinct non-trashed projects they belong to (VIEW-01 KPI).
func (s *Service) CountOverdue(ctx context.Context) (int, int, error) {
	today := domain.TodayIn(s.now(), time.Local)
	var tasks, projects int
	err := s.DB.QueryRowContext(ctx, `SELECT count(*), count(DISTINCT t.project_id)
		FROM tasks t
		JOIN projects p ON p.id = t.project_id
		WHERE p.trashed_at IS NULL AND t.status <> 'done'
			AND t.due_date IS NOT NULL AND t.due_date < ?`, today).Scan(&tasks, &projects)
	if err != nil {
		return 0, 0, fmt.Errorf("count overdue tasks: %w", err)
	}
	return tasks, projects, nil
}
