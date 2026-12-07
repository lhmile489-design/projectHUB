package projectaccess

import "testing"

func TestRole(t *testing.T) {
	members := []int64{1, 2}
	cases := []struct {
		name   string
		actor  Actor
		owner  int64
		member []int64
		want   string
	}{
		{"admin", Actor{ID: 9, Admin: true}, 1, members, "admin"},
		{"owner", Actor{ID: 1}, 1, members, "owner"},
		{"member", Actor{ID: 2}, 1, members, "member"},
		{"viewer", Actor{ID: 3}, 1, members, "viewer"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Role(tc.actor, tc.owner, tc.member); got != tc.want {
				t.Fatalf("Role = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestAccessIsMember(t *testing.T) {
	access := Access{MemberIDs: []int64{1, 2}}
	if !access.IsMember(2) || access.IsMember(3) {
		t.Fatalf("IsMember = %#v", access.MemberIDs)
	}
}
