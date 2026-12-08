// Package views assembles cross-entity read models such as the overview.
package views

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"time"

	"projecthub/internal/domain"
	"projecthub/internal/projectaccess"
	"projecthub/internal/projects"
	"projecthub/internal/tasks"
)

// Actor is the shared access actor.
type Actor = projectaccess.Actor

// KPIs is the VIEW-01 kpis object.
type KPIs struct {
	TotalProjects       int  `json:"totalProjects"`
	ActiveProjects      int  `json:"activeProjects"`
	BlockedProjects     int  `json:"blockedProjects"`
	AttentionProjects   int  `json:"attentionProjects"`
	DangerProjects      int  `json:"dangerProjects"`
	WatchProjects       int  `json:"watchProjects"`
	DueThisWeekProjects int  `json:"dueThisWeekProjects"`
	OverdueTasks        int  `json:"overdueTasks"`
	OverdueTaskProjects int  `json:"overdueTaskProjects"`
	MyOpenTasks         int  `json:"myOpenTasks"`
	MyOverdueTasks      int  `json:"myOverdueTasks"`
	MyDueTodayTasks     int  `json:"myDueTodayTasks"`
	AvgProgress         *int `json:"avgProgress"`
}

// Attention is the capped attention-project list.
type Attention struct {
	Items []projects.ProjectSummary `json:"items"`
	Total int                       `json:"total"`
}

// Overview is the VIEW-01 response.
type Overview struct {
	Today       string                    `json:"today"`
	WeekStart   string                    `json:"weekStart"`
	WeekEnd     string                    `json:"weekEnd"`
	KPIs        KPIs                      `json:"kpis"`
	Conclusion  domain.OverviewConclusion `json:"conclusion"`
	Attention   Attention                 `json:"attention"`
	DueThisWeek []projects.ProjectSummary `json:"dueThisWeek"`
	MyTasks     []tasks.TaskWithProject   `json:"myTasks"`
}

const attentionLimit = 10

// Service assembles read models. Now is injectable for tests.
type Service struct {
	DB       *sql.DB
	Projects *projects.Service
	Tasks    *tasks.Service
	Now      func() time.Time
}

// New returns a views service over the project and task services.
func New(projectService *projects.Service, taskService *tasks.Service) *Service {
	var db *sql.DB
	if projectService != nil {
		db = projectService.DB
	}
	return &Service{DB: db, Projects: projectService, Tasks: taskService, Now: time.Now}
}

// Overview returns the VIEW-01 overview for the current user.
func (s *Service) Overview(ctx context.Context, actor Actor) (Overview, error) {
	list, err := s.Projects.List(ctx)
	if err != nil {
		return Overview{}, fmt.Errorf("list projects for overview: %w", err)
	}
	mine, err := s.Tasks.Mine(ctx, actor, "open")
	if err != nil {
		return Overview{}, fmt.Errorf("list my tasks for overview: %w", err)
	}
	overdueTasks, overdueProjects, err := s.Tasks.CountOverdue(ctx)
	if err != nil {
		return Overview{}, err
	}

	lite := make([]domain.OverviewProject, 0, len(list.Items))
	attention := []projects.ProjectSummary{}
	dueThisWeek := []projects.ProjectSummary{}
	for _, item := range list.Items {
		lite = append(lite, domain.OverviewProject{
			Status: item.Status, Progress: item.Progress, DueDate: item.DueDate, RiskLevel: item.Risk.Level,
		})
		if domain.IsAttention(item.Risk.Level) {
			attention = append(attention, item)
		}
		if item.Status != domain.ProjectStatusDone && domain.DueThisWeek(item.DueDate, list.Today, list.WeekEnd) {
			dueThisWeek = append(dueThisWeek, item)
		}
	}

	myTasks := []tasks.TaskWithProject{}
	counts := domain.OverviewTaskCounts{}
	if mine.Buckets != nil {
		counts.Open = len(mine.Buckets.Overdue) + len(mine.Buckets.Today) +
			len(mine.Buckets.ThisWeek) + len(mine.Buckets.Later) + len(mine.Buckets.Unscheduled)
		counts.Overdue = len(mine.Buckets.Overdue)
		counts.DueToday = len(mine.Buckets.Today)
		myTasks = append(myTasks, mine.Buckets.Overdue...)
		myTasks = append(myTasks, mine.Buckets.Today...)
		myTasks = append(myTasks, mine.Buckets.ThisWeek...)
		myTasks = append(myTasks, mine.Buckets.Later...)
		myTasks = append(myTasks, mine.Buckets.Unscheduled...)
		sort.SliceStable(myTasks, func(i, j int) bool {
			return domain.TaskLess(tasks.TaskSortKey(myTasks[i].Task), tasks.TaskSortKey(myTasks[j].Task))
		})
	}
	numbers := domain.ComputeOverview(lite, counts, overdueTasks, overdueProjects, list.Today, list.WeekEnd)

	totalAttention := len(attention)
	if len(attention) > attentionLimit {
		attention = attention[:attentionLimit]
	}
	return Overview{
		Today:     list.Today,
		WeekStart: list.WeekStart,
		WeekEnd:   list.WeekEnd,
		KPIs: KPIs{
			TotalProjects:       numbers.TotalProjects,
			ActiveProjects:      numbers.ActiveProjects,
			BlockedProjects:     numbers.BlockedProjects,
			AttentionProjects:   numbers.AttentionProjects,
			DangerProjects:      numbers.DangerProjects,
			WatchProjects:       numbers.WatchProjects,
			DueThisWeekProjects: numbers.DueThisWeekProjects,
			OverdueTasks:        numbers.OverdueTasks,
			OverdueTaskProjects: numbers.OverdueTaskProjects,
			MyOpenTasks:         numbers.MyOpenTasks,
			MyOverdueTasks:      numbers.MyOverdueTasks,
			MyDueTodayTasks:     numbers.MyDueTodayTasks,
			AvgProgress:         numbers.AvgProgress,
		},
		Conclusion:  numbers.Conclusion,
		Attention:   Attention{Items: attention, Total: totalAttention},
		DueThisWeek: dueThisWeek,
		MyTasks:     myTasks,
	}, nil
}
