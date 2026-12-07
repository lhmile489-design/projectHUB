package projects

import (
	"context"
	"errors"
	"testing"
)

func TestAddAndRemoveMembers(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	project := createTestProject(t, service, "22222222-2222-4222-8222-222222222222", "Alpha", 1)
	members, err := service.AddMembers(ctx, Actor{ID: 1, Admin: true}, project.ID, []int64{2, 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(members) != 2 || members[0].User.ID != 1 || members[1].User.ID != 2 {
		t.Fatalf("members = %#v", members)
	}
	if _, err := service.AddMembers(ctx, Actor{ID: 2}, project.ID, []int64{1}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("member add = %v, want ErrForbidden", err)
	}
	if err := service.RemoveMember(ctx, Actor{ID: 1, Admin: true}, project.ID, 1); err == nil {
		t.Fatal("removing owner succeeded")
	} else {
		var rule *RuleViolationError
		if !errors.As(err, &rule) || rule.Rule != "remove_owner" {
			t.Fatalf("remove owner = %#v", err)
		}
	}
	if err := service.RemoveMember(ctx, Actor{ID: 1, Admin: true}, project.ID, 2); err != nil {
		t.Fatal(err)
	}
	detail, err := service.GetDetail(ctx, Actor{ID: 1, Admin: true}, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Version != project.Version || len(detail.MemberIDs) != 1 {
		t.Fatalf("detail = %#v", detail)
	}
	var logs int
	if err := db.QueryRow("SELECT count(*) FROM change_log WHERE entity = 'project_member' AND project_id = ?", project.ID).Scan(&logs); err != nil {
		t.Fatal(err)
	}
	if logs != 2 {
		t.Fatalf("member change logs = %d, want 2", logs)
	}
}

func TestTransferOwnerAndTrash(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	if _, err := db.Exec(`INSERT INTO users
		(id, username, username_key, display_name, role, password_hash, must_change_password,
		 created_at, created_by, updated_at, updated_by, version)
		VALUES (3, 'outsider', 'outsider', '外部成员', 'member', 'x', 0, 1, 1, 1, 1, 1)`); err != nil {
		t.Fatal(err)
	}
	project := createTestProject(t, service, "22222222-2222-4222-8222-222222222222", "Alpha", 1)
	if _, err := service.AddMembers(ctx, Actor{ID: 1, Admin: true}, project.ID, []int64{2}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.TransferOwner(ctx, Actor{ID: 1, Admin: true}, project.ID, 3); err == nil {
		t.Fatal("transfer to non-member succeeded")
	} else {
		var rule *RuleViolationError
		if !errors.As(err, &rule) || rule.Rule != "owner_not_member" {
			t.Fatalf("transfer non-member = %#v", err)
		}
	}
	transferred, err := service.TransferOwner(ctx, Actor{ID: 1, Admin: true}, project.ID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if transferred.Owner.ID != 2 || transferred.Version != 2 || len(transferred.MemberIDs) != 2 {
		t.Fatalf("transferred = %#v", transferred)
	}
	if _, err := service.TransferOwner(ctx, Actor{ID: 3}, project.ID, 1); !errors.Is(err, ErrForbidden) {
		t.Fatalf("outsider transfer = %v, want ErrForbidden", err)
	}
	if err := service.Trash(ctx, Actor{ID: 3}, project.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("member trash = %v, want ErrForbidden", err)
	}
	if err := service.Trash(ctx, Actor{ID: 1, Admin: true}, project.ID); err != nil {
		t.Fatal(err)
	}
	_, err = service.GetDetail(ctx, Actor{ID: 1, Admin: true}, project.ID)
	var trashed *TrashedError
	if !errors.As(err, &trashed) || trashed.By.ID != 1 {
		t.Fatalf("trashed detail = %#v", err)
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM projects WHERE trashed_at IS NOT NULL AND trashed_by = 1").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("trashed rows = %d", count)
	}
}
