package projects

import (
	"context"
	"errors"
	"testing"

	"projecthub/internal/auth"
	"projecthub/internal/domain"
)

func createTestProject(t *testing.T, service *Service, requestID, name string, ownerID int64) ProjectDetail {
	t.Helper()
	start, due := "2026-10-01", "2026-10-31"
	detail, err := service.Create(context.Background(), Actor{ID: 1, Admin: true}, CreateInput{
		RequestID: requestID, Name: name, GroupID: 1, OwnerID: ownerID,
		StartDate: &start, DueDate: &due, Progress: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	return detail
}

func TestCreateProjectIdempotencyAndValidation(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	first := createTestProject(t, service, "22222222-2222-4222-8222-222222222222", "Alpha", 1)
	if first.Version != 1 || first.Role != "admin" || len(first.MemberIDs) != 1 || first.MemberIDs[0] != 1 {
		t.Fatalf("detail = %#v", first)
	}
	replay := createTestProject(t, service, "22222222-2222-4222-8222-222222222222", "Alpha", 1)
	if replay.ID != first.ID {
		t.Fatalf("replay id = %d, want %d", replay.ID, first.ID)
	}
	var rows int
	if err := db.QueryRow("SELECT count(*) FROM projects").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("projects = %d, want 1", rows)
	}

	start, due := "2026-10-01", "2026-10-31"
	_, err := service.Create(ctx, Actor{ID: 1, Admin: true}, CreateInput{
		RequestID: "33333333-3333-4333-8333-333333333333", Name: "alpha", GroupID: 1,
		StartDate: &start, DueDate: &due,
	})
	var taken *NameTakenError
	if !errors.As(err, &taken) || taken.Field != "name" {
		t.Fatalf("duplicate = %#v", err)
	}
	_, err = service.Create(ctx, Actor{ID: 1, Admin: true}, CreateInput{
		RequestID: "44444444-4444-4444-8444-444444444444", Name: "Bad Link", GroupID: 1,
		StartDate: &start, DueDate: &due, Link: stringPtr("javascript:alert(1)"),
	})
	if !isValidationPath(err, "link") {
		t.Fatalf("bad link = %#v", err)
	}
	badStart, badDue := "2026-10-10", "2026-10-09"
	_, err = service.Create(ctx, Actor{ID: 1, Admin: true}, CreateInput{
		RequestID: "55555555-5555-4555-8555-555555555555", Name: "Bad Dates", GroupID: 1,
		StartDate: &badStart, DueDate: &badDue,
	})
	if !isValidationPath(err, "dueDate") {
		t.Fatalf("bad dates = %#v", err)
	}

	owner2 := createTestProject(t, service, "66666666-6666-4666-8666-666666666666", "Owner Two", 2)
	if len(owner2.MemberIDs) != 2 || owner2.MemberIDs[0] != 2 || owner2.MemberIDs[1] != 1 {
		t.Fatalf("owner/creator members = %#v", owner2.MemberIDs)
	}
}

func TestUpdateProjectConflictsAndDoneConfirmation(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	project := createTestProject(t, service, "22222222-2222-4222-8222-222222222222", "Alpha", 1)
	name := "Alpha Updated"
	progress := 40
	updated, err := service.Update(ctx, Actor{ID: 1, Admin: true}, project.ID, PatchInput{
		BaseVersion: 1, Name: &name, Progress: &progress,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Version != 2 || updated.Name != name || updated.Progress != 40 {
		t.Fatalf("updated = %#v", updated)
	}
	_, err = service.Update(ctx, Actor{ID: 1, Admin: true}, project.ID, PatchInput{BaseVersion: 1, Name: &name})
	var conflict *VersionConflictError
	if !errors.As(err, &conflict) || conflict.Latest.Version != 2 {
		t.Fatalf("conflict = %#v", err)
	}
	if _, err := service.Update(ctx, Actor{ID: 2}, project.ID, PatchInput{BaseVersion: 2, Name: &name}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("viewer update = %v, want ErrForbidden", err)
	}

	now := int64(1)
	if _, err := db.Exec(`INSERT INTO tasks
		(project_id, title, status, priority, created_at, created_by, updated_at, updated_by, version)
		VALUES (?, 'open 1', 'todo', 'medium', ?, 1, ?, 1, 1), (?, 'open 2', 'doing', 'medium', ?, 1, ?, 1, 1)`,
		project.ID, now, now, project.ID, now, now); err != nil {
		t.Fatal(err)
	}
	done := "done"
	_, err = service.Update(ctx, Actor{ID: 1, Admin: true}, project.ID, PatchInput{BaseVersion: 2, Status: &done})
	var needs *NeedsConfirmError
	if !errors.As(err, &needs) || needs.OpenTaskCount != 2 {
		t.Fatalf("needs confirm = %#v", err)
	}
	confirmed, err := service.Update(ctx, Actor{ID: 1, Admin: true}, project.ID, PatchInput{
		BaseVersion: 2, Status: &done, ConfirmOpenTasks: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if confirmed.Status != "done" || confirmed.Progress != 100 {
		t.Fatalf("done = %#v", confirmed)
	}
	active := "active"
	reopened, err := service.Update(ctx, Actor{ID: 1, Admin: true}, project.ID, PatchInput{BaseVersion: 3, Status: &active})
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Progress != 100 {
		t.Fatalf("reopened progress = %d, want 100", reopened.Progress)
	}
}

func TestQuickStatusAndOwnerTransfer(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()
	project := createTestProject(t, service, "22222222-2222-4222-8222-222222222222", "Alpha", 1)
	status := "blocked"
	summary, err := service.QuickStatus(ctx, Actor{ID: 1, Admin: true}, project.ID, status, false)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Status != "blocked" || summary.Version != 2 {
		t.Fatalf("quick = %#v", summary)
	}
	owner := int64(2)
	_, err = service.Update(ctx, Actor{ID: 1, Admin: true}, project.ID, PatchInput{BaseVersion: 2, OwnerID: &owner})
	var rule *RuleViolationError
	if !errors.As(err, &rule) || rule.Rule != "owner_not_member" {
		t.Fatalf("owner not member = %#v", err)
	}
	withOwner2 := createTestProject(t, service, "33333333-3333-4333-8333-333333333333", "Owner Two", 2)
	owner = 1
	transferred, err := service.Update(ctx, Actor{ID: 1, Admin: true}, withOwner2.ID, PatchInput{BaseVersion: 1, OwnerID: &owner})
	if err != nil {
		t.Fatal(err)
	}
	if transferred.Owner.ID != 1 || len(transferred.MemberIDs) != 2 {
		t.Fatalf("transferred = %#v", transferred)
	}
}

func stringPtr(value string) *string { return &value }

func isValidationPath(err error, path string) bool {
	var validation *auth.ValidationError
	if !errors.As(err, &validation) {
		return false
	}
	for _, field := range validation.Fields {
		if field.Path == path {
			return true
		}
	}
	return false
}

func TestUpdateProjectClearsNullableDates(t *testing.T) {
	service, _ := newTestService(t)
	project := createTestProject(t, service, "77777777-7777-4777-8777-777777777777", "Clear Dates", 1)
	if project.StartDate == nil || project.DueDate == nil {
		t.Fatalf("precondition dates = %#v", project)
	}
	updated, err := service.Update(context.Background(), Actor{ID: 1, Admin: true}, project.ID, PatchInput{
		BaseVersion: project.Version,
		StartDate:   OptionalString{Set: true},
		DueDate:     OptionalString{Set: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.StartDate != nil || updated.DueDate != nil {
		t.Fatalf("cleared dates = %#v", updated)
	}
	if updated.Risk.Level != domain.RiskUnscheduled {
		t.Fatalf("risk = %#v, want unscheduled", updated.Risk)
	}
	kept, err := service.Update(context.Background(), Actor{ID: 1, Admin: true}, project.ID, PatchInput{
		BaseVersion: updated.Version, Name: stringPtr("Clear Dates Renamed"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if kept.StartDate != nil || kept.DueDate != nil {
		t.Fatalf("absent dates should not restore values: %#v", kept)
	}
}
