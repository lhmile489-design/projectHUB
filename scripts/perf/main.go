//go:build perf

// Command perf seeds the PRD scale dataset through the real migrations and
// service layer. The Node runner measures G06 against the seeded database.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"projecthub/internal/auth"
	"projecthub/internal/domain"
	"projecthub/internal/logs"
	"projecthub/internal/members"
	"projecthub/internal/projectaccess"
	"projecthub/internal/projects"
	"projecthub/internal/store"
	"projecthub/internal/tasks"
)

const (
	adminUsername  = "perf-admin"
	adminPassword  = "perf-admin-1234"
	memberPassword = "perf-member-1234"
)

type seedResult struct {
	DataDir        string `json:"dataDir"`
	AdminUsername  string `json:"adminUsername"`
	AdminPassword  string `json:"adminPassword"`
	MemberPassword string `json:"memberPassword"`
	Members        int    `json:"members"`
	Projects       int    `json:"projects"`
	Tasks          int    `json:"tasks"`
	Logs           int    `json:"logs"`
	SeedMS         int64  `json:"seedMs"`
}

func main() {
	dataDir := flag.String("data-dir", "", "directory for the temporary perf database")
	projectCount := flag.Int("projects", 500, "projects to seed")
	taskCount := flag.Int("tasks", 10000, "tasks to seed")
	logCount := flag.Int("logs", 50000, "progress logs to seed")
	memberCount := flag.Int("members", 20, "total users including the admin")
	flag.Parse()
	if *dataDir == "" {
		fmt.Fprintln(os.Stderr, "--data-dir is required")
		os.Exit(2)
	}
	if *memberCount < 2 || *memberCount > 20 {
		fmt.Fprintln(os.Stderr, "--members must be between 2 and 20")
		os.Exit(2)
	}
	if err := os.MkdirAll(*dataDir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	start := time.Now()
	result, err := seed(*dataDir, *projectCount, *taskCount, *logCount, *memberCount)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	result.SeedMS = time.Since(start).Milliseconds()
	encoded, err := json.Marshal(result)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("PERF_SEED " + string(encoded))
}

func seed(dataDir string, projectCount, taskCount, logCount, memberCount int) (seedResult, error) {
	ctx := context.Background()
	db, err := store.Open(filepath.Join(dataDir, "app.sqlite"))
	if err != nil {
		return seedResult{}, fmt.Errorf("open database: %w", err)
	}
	defer func() { _ = db.Close() }()
	if _, err := store.Migrate(ctx, db, nil); err != nil {
		return seedResult{}, fmt.Errorf("migrate: %w", err)
	}
	// The perf database is disposable; this only speeds up seeding.
	if _, err := db.ExecContext(ctx, "PRAGMA synchronous = OFF"); err != nil {
		return seedResult{}, fmt.Errorf("seed pragma: %w", err)
	}

	authService := auth.New(db)
	if _, err := authService.Setup(ctx, auth.SetupInput{
		TeamName: "性能团队", Username: adminUsername, DisplayName: "性能管理员", Password: adminPassword,
	}, uuidFor("setup", 1), "perf"); err != nil {
		return seedResult{}, fmt.Errorf("setup: %w", err)
	}
	memberService := members.New(db)
	for index := 2; index <= memberCount; index++ {
		if _, err := memberService.Create(ctx, members.CreateInput{
			RequestID:   uuidFor("member", index),
			Username:    fmt.Sprintf("perf-user-%02d", index-1),
			DisplayName: fmt.Sprintf("性能用户%02d", index-1),
			Role:        "member", InitialPassword: memberPassword,
		}, 1); err != nil {
			return seedResult{}, fmt.Errorf("create member %d: %w", index, err)
		}
	}
	if _, err := db.ExecContext(ctx, "UPDATE users SET must_change_password = 0"); err != nil {
		return seedResult{}, fmt.Errorf("clear must_change_password: %w", err)
	}

	actor := projectaccess.Actor{ID: 1, Admin: true}
	allUsers := make([]int64, 0, memberCount)
	for id := int64(1); id <= int64(memberCount); id++ {
		allUsers = append(allUsers, id)
	}
	today := domain.TodayIn(time.Now(), time.Local)
	projectService := projects.New(db)
	taskService := tasks.New(db)
	logService := logs.New(db)

	aliveProjects := make([]int64, 0, projectCount)
	for index := 0; index < projectCount; index++ {
		ownerID := int64(index%memberCount) + 1
		status := domain.ProjectStatusActive
		progress := (index * 7) % 101
		switch {
		case index%7 == 0:
			status = domain.ProjectStatusDone
			progress = 100
		case index%11 == 0:
			status = domain.ProjectStatusBlocked
		case index%17 == 0:
			status = domain.ProjectStatusPending
		}
		startDate, _ := domain.AddDays(today, -(index % 30))
		dueDate, _ := domain.AddDays(today, (index%45)-5)
		if dueDate < startDate {
			dueDate = startDate
		}
		description := fmt.Sprintf("性能样本项目 %03d", index+1)
		tags := []string{"perf", fmt.Sprintf("group-%d", index%3+1)}
		detail, err := projectService.Create(ctx, actor, projects.CreateInput{
			RequestID: uuidFor("project", index), Name: fmt.Sprintf("性能项目 %03d", index+1),
			GroupID: int64(index%3) + 1, Status: status, OwnerID: ownerID,
			StartDate: &startDate, DueDate: &dueDate, Progress: progress,
			Description: &description, Tags: tags,
		})
		if err != nil {
			return seedResult{}, fmt.Errorf("create project %d: %w", index, err)
		}
		others := make([]int64, 0, len(allUsers)-1)
		for _, userID := range allUsers {
			if userID != ownerID {
				others = append(others, userID)
			}
		}
		if _, err := projectService.AddMembers(ctx, actor, detail.ID, others); err != nil {
			return seedResult{}, fmt.Errorf("add project members %d: %w", index, err)
		}
		if index%50 == 0 {
			if err := projectService.Trash(ctx, actor, detail.ID); err != nil {
				return seedResult{}, fmt.Errorf("trash project %d: %w", index, err)
			}
			continue
		}
		aliveProjects = append(aliveProjects, detail.ID)
	}
	if len(aliveProjects) == 0 {
		return seedResult{}, fmt.Errorf("no live projects to seed")
	}

	for index := 0; index < taskCount; index++ {
		projectID := aliveProjects[index%len(aliveProjects)]
		assigneeID := int64(index%memberCount) + 1
		status := domain.TaskStatusTodo
		if index%10 == 0 {
			status = domain.TaskStatusDoing
		}
		if index%23 == 0 {
			status = domain.TaskStatusDone
		}
		priority := []string{domain.PriorityHigh, domain.PriorityMedium, domain.PriorityLow}[index%3]
		dueDate, _ := domain.AddDays(today, (index%60)-20)
		if _, err := taskService.Create(ctx, actor, projectID, tasks.CreateInput{
			Title: fmt.Sprintf("性能任务 %05d", index+1), AssigneeID: &assigneeID,
			DueDate: &dueDate, Priority: priority, Status: status,
		}, uuidFor("task", index)); err != nil {
			return seedResult{}, fmt.Errorf("create task %d: %w", index, err)
		}
	}

	for index := 0; index < logCount; index++ {
		projectID := aliveProjects[index%len(aliveProjects)]
		kind := domain.LogKindProgress
		if index%7 == 0 {
			kind = domain.LogKindNote
		}
		body := fmt.Sprintf("性能进展 %05d：用于规模数据读取与搜索测量", index+1)
		if _, err := logService.Append(ctx, actor, projectID, kind, body, uuidFor("log", index)); err != nil {
			return seedResult{}, fmt.Errorf("append log %d: %w", index, err)
		}
	}

	return seedResult{
		DataDir: dataDir, AdminUsername: adminUsername, AdminPassword: adminPassword,
		MemberPassword: memberPassword, Members: memberCount, Projects: projectCount,
		Tasks: taskCount, Logs: logCount,
	}, nil
}

func uuidFor(prefix string, index int) string {
	group := 0
	for _, char := range prefix {
		group = (group*31 + int(char)) & 0xffff
	}
	return fmt.Sprintf("%04x%04x-0000-4000-8000-%012x", group, index&0xffff, index+1)
}
