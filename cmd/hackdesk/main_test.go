package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/RKelln/hackdesk/internal/model"
)

// import -> plan -> board on an invented form, the way a person would run it.
func TestImportPlanBoard(t *testing.T) {
	dir := t.TempDir()
	ev := filepath.Join(dir, "event.json")
	copyFile(t, "../../testdata/event.json", ev)
	roster, teams, html := filepath.Join(dir, "roster.json"), filepath.Join(dir, "teams.json"), filepath.Join(dir, "board.html")

	if err := cmdImport([]string{"--form", "../../testdata/form.csv", "--event", ev, "--out", roster}); err != nil {
		t.Fatal(err)
	}
	var people []model.Person
	read(t, roster, &people)
	if len(people) != 22 {
		t.Fatalf("%d people", len(people))
	}
	if b, _ := os.ReadFile(roster); strings.Contains(string(b), "example.test") {
		t.Fatal("an email reached the roster")
	}
	if err := cmdPlan([]string{"--event", ev, "--roster", roster, "--out", teams}); err != nil {
		t.Fatal(err)
	}
	var ts []model.Team
	read(t, teams, &ts)
	seen := map[string]int{}
	for _, tm := range ts {
		for _, id := range tm.Members {
			seen[id]++
		}
	}
	if len(seen) != 22 {
		t.Fatalf("%d placed", len(seen))
	}
	for id, n := range seen {
		if n != 1 {
			t.Fatalf("%s placed %d times", id, n)
		}
	}
	if err := cmdBoard([]string{"--event", ev, "--roster", roster, "--teams", teams, "--out", html}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(html); !strings.Contains(string(b), "Ann Fakename") {
		t.Fatal("board has no names")
	}
	if info, _ := os.Stat(html); info.Mode().Perm() != 0o600 {
		t.Fatalf("board mode %v", info.Mode().Perm())
	}
}

func TestPlanRefusesBadSettings(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "event.json"), []byte(`{"teamMin": 6, "teamTarget": 5, "teamMax": 4, "briefs": []}`), 0o600)
	os.WriteFile(filepath.Join(dir, "roster.json"), []byte(`[]`), 0o600)
	err := cmdPlan([]string{"--event", filepath.Join(dir, "event.json"), "--roster", filepath.Join(dir, "roster.json"), "--out", filepath.Join(dir, "t.json")})
	if err == nil || !strings.Contains(err.Error(), "teamMin") {
		t.Fatalf("%v", err)
	}
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	b, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string, v any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatal(err)
	}
}
