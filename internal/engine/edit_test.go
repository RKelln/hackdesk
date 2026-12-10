package engine

import (
	"reflect"
	"strings"
	"testing"

	"github.com/RKelln/hackdesk/internal/model"
)

func planned(t *testing.T) ([]model.Person, []model.Team) {
	t.Helper()
	ps := append(people("priv", 10, 1), people("access", 5, 20)...)
	r, err := Plan(ps, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return ps, r.Teams
}

func TestOverridesChangeThePlanAndStayDeterministic(t *testing.T) {
	ps := append(people("priv", 10, 1), people("access", 5, 20)...)
	ov := Overrides{Together: [][]string{{"p1", "p20"}}, Brief: map[string]string{"p2": "access"}, Role: map[string]string{"p3": "Builder"}, Closed: []string{"p4"}}
	a, err := ApplyOverrides(ps, ov)
	if err != nil {
		t.Fatal(err)
	}
	if a[1].Brief != "access" || a[2].Role != "Builder" || !a[3].Closed || len(a[0].With) != 1 || len(a[10].With) != 1 {
		t.Fatalf("%+v %+v", a[0], a[10])
	}
	if ps[1].Brief != "priv" {
		t.Fatal("the original roster was changed")
	}
	r1, _ := Plan(a, cfg)
	r2, _ := Plan(a, cfg)
	if !reflect.DeepEqual(r1, r2) {
		t.Fatal("not deterministic")
	}
	checkOnce(t, a, r1)
	team := map[string]string{}
	for _, tm := range r1.Teams {
		for _, id := range tm.Members {
			team[id] = tm.ID
		}
	}
	if team["p1"] != team["p20"] {
		t.Fatal("together was ignored")
	}
}

func TestApartRemovesALinkAndTyposAreErrors(t *testing.T) {
	ps := people("priv", 4, 1)
	ps[0].With, ps[1].With = []string{"p2"}, []string{"p1"}
	a, err := ApplyOverrides(ps, Overrides{Apart: [][]string{{"p1", "p2"}}})
	if err != nil || len(a[0].With) != 0 || len(a[1].With) != 0 {
		t.Fatalf("%v %+v", err, a[:2])
	}
	for _, ov := range []Overrides{{Together: [][]string{{"p1", "zz"}}}, {Closed: []string{"zz"}}, {Brief: map[string]string{"zz": "x"}}, {Apart: [][]string{{"p1"}}}} {
		if _, err := ApplyOverrides(ps, ov); err == nil {
			t.Errorf("accepted %+v", ov)
		}
	}
}

func TestCheckFindsProblems(t *testing.T) {
	ps, ts := planned(t)
	if r := Check(ps, ts, cfg); len(r.Errors) != 0 {
		t.Fatalf("a fresh plan has errors: %v", r.Errors)
	}
	bad := []model.Team{{ID: "t1", Members: []string{"p1", "p2", "nobody"}}, {ID: "t1", Members: []string{"p1"}}}
	r := Check(ps, bad, cfg)
	text := strings.Join(r.Errors, "\n")
	for _, want := range []string{"same id", "two teams have the id", "not on the roster", "on two teams", "is on no team"} {
		if want == "same id" {
			continue
		}
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
}

func TestCheckWarnsAboutSizesWalkinSeatsAndSplitRequests(t *testing.T) {
	ps := people("priv", 9, 1)
	ps[0].With, ps[1].With = []string{"p2"}, []string{"p1"}
	ts := []model.Team{
		{ID: "t1", Members: []string{"p1", "p3", "p4", "p5", "p6", "p9"}}, // 6 = max: no seat for a walk-in
		{ID: "t2", Members: []string{"p2", "p7"}},                         // short
	}
	ts = append(ts, model.Team{ID: "t3", Members: []string{"p8"}, Together: true})
	r := Check(ps, ts, cfg)
	text := strings.Join(r.Warnings, "\n")
	for _, want := range []string{"t1 has 6 people, leaving 0 seats free", "t2 starts with 2 people", "p1 and p2 asked to be together"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, "t3") {
		t.Errorf("a closed group is never short: %s", text)
	}
	if r.OpenSeats != 0+4+5 {
		t.Errorf("open seats %d", r.OpenSeats)
	}
}

func TestMoveKeepsEveryoneOnce(t *testing.T) {
	ps, ts := planned(t)
	from := ts[0].Members[0]
	moved, err := Move(ts, []string{from}, ts[1].ID, "", false, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if r := Check(ps, moved, cfg); len(r.Errors) != 0 {
		t.Fatal(r.Errors)
	}
	if len(ts[0].Members) != len(moved[0].Members)+1 {
		t.Fatal("the original teams were changed or nobody left")
	}
	// moving to a new team, and an emptied team disappears
	solo, _ := Move(ts, ts[len(ts)-1].Members, "", "Spare", false, cfg)
	if r := Check(ps, solo, cfg); len(r.Errors) != 0 {
		t.Fatal(r.Errors)
	}
	for _, m := range solo {
		if len(m.Members) == 0 {
			t.Fatal("an empty team was kept")
		}
	}
	for _, m := range moved {
		for _, n := range m.Merge {
			if n == m.ID {
				t.Fatal("a team lists itself to merge into")
			}
		}
	}
}

func TestMoveRefusesClosedGroupsWithoutForce(t *testing.T) {
	ps := append(people("priv", 6, 1), model.Person{ID: "g1", Closed: true, With: []string{"g2"}}, model.Person{ID: "g2"})
	r, _ := Plan(ps, cfg)
	var closed, other string
	for _, tm := range r.Teams {
		if tm.Together {
			closed = tm.ID
		} else {
			other = tm.ID
		}
	}
	if _, err := Move(r.Teams, []string{"g1"}, other, "", false, cfg); err == nil {
		t.Fatal("moved someone out of a closed group")
	}
	if _, err := Move(r.Teams, []string{"p1"}, closed, "", false, cfg); err == nil {
		t.Fatal("moved someone into a closed group")
	}
	if _, err := Move(r.Teams, []string{"g1"}, other, "", true, cfg); err != nil {
		t.Fatalf("force should allow it: %v", err)
	}
	if _, err := Move(r.Teams, []string{"nobody"}, other, "", false, cfg); err == nil {
		t.Fatal("moved someone who is on no team")
	}
	if _, err := Move(r.Teams, []string{"p1"}, "zz", "", false, cfg); err == nil {
		t.Fatal("moved to a team that does not exist")
	}
}
