package board

import (
	"strings"
	"testing"

	"github.com/RKelln/hackdesk/internal/model"
)

var cfg = model.Config{Title: "Test <b>", TeamMin: 4, TeamTarget: 5, TeamMax: 6, MergeTime: "10:15", Briefs: []model.Brief{{ID: "a", Label: "Alpha"}}}
var ps = []model.Person{{ID: "p1", Name: "Ann Fakelee", Brief: "a", Role: "Builder"}, {ID: "p2", Name: "Bo </script> Fakeson"}}

func TestBuildEmbedsDataAndStaysSafe(t *testing.T) {
	html, err := Build(ps, []model.Team{{ID: "t1", Label: "Team 1", Members: []string{"p1", "p2"}}}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, "Ann Fakelee") || strings.Contains(html, "__DATA__") || strings.Contains(html, "__ENGINE__") {
		t.Fatal("not filled in")
	}
	if strings.Contains(html, "Bo </script>") || strings.Contains(html, "<b>") {
		t.Fatal("unescaped markup")
	}
	if strings.Contains(html, "\nexport ") {
		t.Fatal("export left in the page script")
	}
	for _, bad := range []string{"http://", "https://", "fetch(", "XMLHttpRequest", "WebSocket"} {
		if strings.Contains(html, bad) {
			t.Fatalf("the board must make no network request: found %q", bad)
		}
	}
}

func TestBuildRefusesBadPlans(t *testing.T) {
	cases := map[string][]model.Team{
		"on no team":    {{ID: "t1", Members: []string{"p1"}}},
		"on two teams":  {{ID: "t1", Members: []string{"p1", "p2"}}, {ID: "t2", Members: []string{"p1"}}},
		"not on the":    {{ID: "t1", Members: []string{"p1", "p2", "zz"}}},
		"does not exis": {{ID: "t1", Members: []string{"p1", "p2"}, Merge: []string{"t9"}}},
	}
	for want, teams := range cases {
		if _, err := Build(ps, teams, cfg); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
}
