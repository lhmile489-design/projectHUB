package app

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestProjectListHTTP(t *testing.T) {
	handler, db, _ := newTestAppWithAuth(t)
	admin := setupAdmin(t, handler)
	now := time.Now().UnixMilli()
	if _, err := db.Exec(`INSERT INTO projects
		(group_id, owner_id, name, name_key, status, progress, start_date, due_date, tags,
		 created_at, created_by, updated_at, updated_by)
		VALUES (1, 1, '逾期项目', '逾期项目', 'active', 20, '2026-09-01', '2026-10-06', '["平台"]', ?, 1, ?, 1),
		       (2, 1, '正常项目', '正常项目', 'active', 50, '2026-09-01', '2026-11-01', '[]', ?, 1, ?, 1)`,
		now, now, now, now); err != nil {
		t.Fatal(err)
	}
	rec := doJSON(t, handler, "GET", "/api/projects", "", map[string]string{"Cookie": "ph_sid=" + admin})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body=%s", rec.Code, rec.Body)
	}
	var body struct {
		Today string `json:"today"`
		Items []struct {
			Name string `json:"name"`
			Risk struct {
				Level string `json:"level"`
			} `json:"risk"`
			Owner struct {
				DisplayName string `json:"displayName"`
			} `json:"owner"`
			MemberIDs []int64  `json:"memberIds"`
			Tags      []string `json:"tags"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Items) != 2 || body.Items[0].Name != "逾期项目" || body.Items[0].Risk.Level != "overdue" {
		t.Fatalf("items = %#v", body.Items)
	}
	if body.Items[0].Owner.DisplayName != "张三" || len(body.Items[0].Tags) != 1 {
		t.Fatalf("owner/tags = %#v", body.Items[0])
	}
	if len(body.Items[0].MemberIDs) != 0 {
		t.Fatalf("memberIds = %#v", body.Items[0].MemberIDs)
	}

	unauthorized := doJSON(t, handler, "GET", "/api/projects", "", nil)
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized = %d", unauthorized.Code)
	}
}
