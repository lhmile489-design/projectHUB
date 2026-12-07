package domain

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestWeekRange(t *testing.T) {
	start, end, err := WeekRange("2026-12-06")
	if err != nil {
		t.Fatal(err)
	}
	if start != "2026-11-30" || end != "2026-12-06" {
		t.Fatalf("Sunday week = %s..%s", start, end)
	}

	start, end, err = WeekRange("2026-12-07")
	if err != nil {
		t.Fatal(err)
	}
	if start != "2026-12-07" || end != "2026-12-13" {
		t.Fatalf("Monday week = %s..%s", start, end)
	}

	if _, _, err := WeekRange("2026-02-30"); err == nil {
		t.Fatal("WeekRange accepted an invalid date")
	}
}

func TestDiffDays(t *testing.T) {
	days, err := DiffDays("2026-12-04", "2027-02-15")
	if err != nil {
		t.Fatal(err)
	}
	if days != 73 {
		t.Fatalf("DiffDays = %d, want 73", days)
	}
	if _, err := DiffDays("2026-12-04", "not-a-date"); err == nil {
		t.Fatal("DiffDays accepted an invalid date")
	}
}

func TestAddDays(t *testing.T) {
	value, err := AddDays("2028-02-28", 1)
	if err != nil {
		t.Fatal(err)
	}
	if value != "2028-02-29" {
		t.Fatalf("AddDays = %s, want 2028-02-29", value)
	}
	value, err = AddDays("2026-02-28", 1)
	if err != nil {
		t.Fatal(err)
	}
	if value != "2026-03-01" {
		t.Fatalf("AddDays = %s, want 2026-03-01", value)
	}
}

func TestIsCalendarDate(t *testing.T) {
	if IsCalendarDate("2026-02-30") {
		t.Fatal("accepted 2026-02-30")
	}
	if IsCalendarDate("2026-2-3") {
		t.Fatal("accepted a non-padded date")
	}
	if !IsCalendarDate("2028-02-29") {
		t.Fatal("rejected 2028-02-29")
	}
}

func TestTodayIn(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 4, 16, 30, 0, 0, time.UTC)
	if value := TodayIn(now, loc); value != "2026-12-05" {
		t.Fatalf("TodayIn = %s, want 2026-12-05", value)
	}
}

func TestText(t *testing.T) {
	if _, err := Text("   ", 1, 20); err == nil {
		t.Fatal("Text accepted whitespace")
	}
	value, err := Text("  张三 ", 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if value != "张三" {
		t.Fatalf("Text = %q", value)
	}
	if _, err := Text(strings.Repeat("中", 20), 1, 20); err != nil {
		t.Fatalf("20 Chinese characters rejected: %v", err)
	}
	if _, err := Text(strings.Repeat("中", 21), 1, 20); err == nil {
		t.Fatal("21 Chinese characters accepted")
	}
}

func TestHTTPURL(t *testing.T) {
	for _, value := range []string{"javascript:alert(1)", "ftp://x", "https://", "not a url"} {
		if err := HTTPURL(value, 500); err == nil {
			t.Errorf("HTTPURL accepted %q", value)
		}
	}
	if err := HTTPURL("https://git.lan.internal/a", 500); err != nil {
		t.Fatalf("HTTPURL rejected a valid URL: %v", err)
	}
	if err := HTTPURL("https://example.com/"+strings.Repeat("a", 20), 10); err == nil {
		t.Fatal("HTTPURL accepted an overlong URL")
	}
}

func TestErrorCodesMatchContract(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "contract", "error-codes.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		ErrorCodes []string `json:"errorCodes"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if len(ErrorCodes) != 19 {
		t.Fatalf("domain error code count = %d, want 19", len(ErrorCodes))
	}
	if !equalSets(ErrorCodes, file.ErrorCodes) {
		t.Fatalf("domain error codes differ from contract: %v vs %v", ErrorCodes, file.ErrorCodes)
	}
}

func TestEnumsMatchContract(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "contract", "enums.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file map[string][]string
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if len(Enums) != len(file) {
		t.Fatalf("domain enum groups = %d, contract = %d", len(Enums), len(file))
	}
	for key, want := range file {
		got, ok := Enums[key]
		if !ok {
			t.Errorf("domain is missing enum group %q", key)
			continue
		}
		if !equalSets(got, want) {
			t.Errorf("enum %q = %v, contract = %v", key, got, want)
		}
	}
}

func equalSets(a, b []string) bool {
	left := append([]string(nil), a...)
	right := append([]string(nil), b...)
	sort.Strings(left)
	sort.Strings(right)
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}
