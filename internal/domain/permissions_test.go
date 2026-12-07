package domain

import "testing"

func TestProjectPermissionMatrix(t *testing.T) {
	tests := []struct {
		role string
		want ProjectPermissions
	}{
		{"admin", ProjectPermissions{true, true, true, true, true, true, true}},
		{"owner", ProjectPermissions{true, true, true, true, true, true, false}},
		{"member", ProjectPermissions{false, false, false, true, false, true, false}},
		{"viewer", ProjectPermissions{}},
		{"unknown", ProjectPermissions{}},
	}
	for _, tt := range tests {
		t.Run(tt.role, func(t *testing.T) {
			if got := ProjectPermissionsFor(tt.role); got != tt.want {
				t.Fatalf("permissions = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestCanDeleteTaskAndLog(t *testing.T) {
	taskTests := []struct {
		role    string
		creator bool
		want    bool
	}{
		{"admin", false, true},
		{"owner", false, true},
		{"member", true, true},
		{"member", false, false},
		{"viewer", true, false},
	}
	for _, tt := range taskTests {
		if got := CanDeleteTask(tt.role, tt.creator); got != tt.want {
			t.Fatalf("CanDeleteTask(%q,%v) = %v, want %v", tt.role, tt.creator, got, tt.want)
		}
	}
	logTests := []struct {
		role   string
		author bool
		want   bool
	}{
		{"admin", false, true},
		{"owner", true, true},
		{"owner", false, false},
		{"member", true, true},
		{"member", false, false},
		{"viewer", true, false},
	}
	for _, tt := range logTests {
		if got := CanDeleteLog(tt.role, tt.author); got != tt.want {
			t.Fatalf("CanDeleteLog(%q,%v) = %v, want %v", tt.role, tt.author, got, tt.want)
		}
	}
}
