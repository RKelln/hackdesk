package engine

import (
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"

	"github.com/RKelln/hackdesk/internal/model"
)

// All names and briefs here are invented.

var cfg = model.Config{
	Title: "Test", TeamMin: 4, TeamIdeal: 5, TeamMax: 6,
	Briefs: []model.Brief{
		{ID: "priv", Label: "Privacy", Near: []string{"sec", "access"}},
		{ID: "sec", Label: "Security", Near: []string{"priv"}},
		{ID: "access", Label: "Access", Near: []string{"equal", "priv"}},
		{ID: "equal", Label: "Equality", Near: []string{"access"}},
	},
}

func people(brief string, n int, start int) []model.Person {
	var ps []model.Person
	for i := 0; i < n; i++ {
		ps = append(ps, model.Person{ID: fmt.Sprintf("p%d", start+i), Name: fmt.Sprintf("Person %d", start+i), Brief: brief})
	}
	return ps
}

func sizes(r Result) []int {
	var s []int
	for _, t := range r.Teams {
		s = append(s, len(t.Members))
	}
	return s
}

func checkOnce(t *testing.T, ps []model.Person, r Result) {
	t.Helper()
	seen := map[string]int{}
	for _, tm := range r.Teams {
		for _, id := range tm.Members {
			seen[id]++
		}
	}
	for _, p := range ps {
		if seen[p.ID] != 1 {
			t.Fatalf("%s placed %d times", p.ID, seen[p.ID])
		}
	}
	if len(seen) != len(ps) {
		t.Fatalf("%d placed, %d registered", len(seen), len(ps))
	}
}

func TestPlanFillsBriefsAndFoldsThinOnes(t *testing.T) {
	ps := append(append(people("priv", 9, 1), people("access", 6, 10)...), people("equal", 2, 20)...)
	r, err := Plan(ps, cfg)
	if err != nil {
		t.Fatal(err)
	}
	checkOnce(t, ps, r)
	// equality (2) is thin and folds into access (its nearest): 8 people, two teams of 4. privacy 9: 5 + 4.
	if !reflect.DeepEqual(sizes(r), []int{5, 4, 4, 4}) {
		t.Fatalf("sizes %v", sizes(r))
	}
	if !strings.Contains(strings.Join(r.Notes, "\n"), "Equality has 2 people") {
		t.Fatalf("notes %v", r.Notes)
	}
	if r.Teams[2].Brief != "Access / Equality" {
		t.Fatalf("brief %q", r.Teams[2].Brief)
	}
}

func TestPlanKeepsAskedTogetherPeopleTogether(t *testing.T) {
	ps := append(people("priv", 10, 1), people("access", 5, 20)...)
	ps[0].With = []string{"p2", "p3"}
	ps[7].With = []string{"p9"} // asked in one direction only
	r, _ := Plan(ps, cfg)
	checkOnce(t, ps, r)
	team := map[string]string{}
	for _, tm := range r.Teams {
		for _, id := range tm.Members {
			team[id] = tm.ID
		}
	}
	if team["p1"] != team["p2"] || team["p1"] != team["p3"] || team["p8"] != team["p9"] {
		t.Fatalf("a group was split: %v", team)
	}
}

func TestClosedGroupIsItsOwnTeamAtAnySize(t *testing.T) {
	ps := append(people("priv", 8, 1), model.Person{ID: "g1", Name: "G One", With: []string{"g2"}, Closed: true}, model.Person{ID: "g2", Name: "G Two"})
	r, _ := Plan(ps, cfg)
	checkOnce(t, ps, r)
	last := r.Teams[len(r.Teams)-1]
	if !last.Together || len(last.Members) != 2 || !strings.HasPrefix(last.Label, "Arrived together") {
		t.Fatalf("closed group: %+v", last)
	}
	for _, tm := range r.Teams[:len(r.Teams)-1] {
		for _, id := range tm.Members {
			if id == "g1" || id == "g2" {
				t.Fatal("closed group was mixed")
			}
		}
	}
}

// 7 people cannot be split into teams of 4 to 6. One team of 7 beats a team of 3.
func TestNoValidSplitMakesOneBiggerTeam(t *testing.T) {
	ps := people("priv", 7, 1)
	r, _ := Plan(ps, cfg)
	if !reflect.DeepEqual(sizes(r), []int{7}) {
		t.Fatalf("sizes %v", sizes(r))
	}
	for n, want := range map[int]int{1: 1, 3: 1, 4: 1, 6: 1, 8: 2, 11: 2, 12: 3, 13: 3, 16: 4, 19: 4} {
		if got := teamCount(n, cfg); got != want {
			t.Errorf("teamCount(%d) = %d, want %d", n, got, want)
		}
	}
}

func TestSoloCannotBeClosed(t *testing.T) {
	ps := people("priv", 5, 1)
	ps[0].Closed = true
	r, _ := Plan(ps, cfg)
	if len(r.Teams) != 1 || r.Teams[0].Together {
		t.Fatalf("%+v", r.Teams)
	}
}

func TestPeopleWithNoBriefFillTheSmallestTeams(t *testing.T) {
	ps := append(people("priv", 9, 1), people("", 3, 30)...)
	r, _ := Plan(ps, cfg)
	checkOnce(t, ps, r)
	for _, tm := range r.Teams {
		if len(tm.Members) < 4 || len(tm.Members) > 6 {
			t.Fatalf("size %d", len(tm.Members))
		}
	}
}

func TestNobodyChoseABrief(t *testing.T) {
	ps := people("", 11, 1)
	r, _ := Plan(ps, cfg)
	checkOnce(t, ps, r)
	if len(r.Teams) != 2 {
		t.Fatalf("%v", sizes(r))
	}
}

func TestRolesAreSpread(t *testing.T) {
	var ps []model.Person
	for i := 0; i < 4; i++ {
		ps = append(ps, model.Person{ID: fmt.Sprintf("b%d", i), Brief: "priv", Role: "Builder"})
		ps = append(ps, model.Person{ID: fmt.Sprintf("d%d", i), Brief: "priv", Role: "Designer"})
	}
	r, _ := Plan(ps, cfg)
	for _, tm := range r.Teams {
		b, d := 0, 0
		for _, id := range tm.Members {
			if id[0] == 'b' {
				b++
			} else {
				d++
			}
		}
		if b != d {
			t.Fatalf("team %s has %d builders and %d designers", tm.ID, b, d)
		}
	}
}

func TestMergeNeighboursPreferSameBriefThenNear(t *testing.T) {
	ps := append(append(people("priv", 10, 1), people("sec", 5, 20)...), people("equal", 4, 40)...)
	r, _ := Plan(ps, cfg)
	var priv, other []string
	for _, tm := range r.Teams {
		if tm.Brief == "Privacy" {
			priv = append(priv, tm.ID)
		}
	}
	first := r.Teams[0]
	if first.Brief != "Privacy" || len(first.Merge) == 0 || first.Merge[0] != priv[1] {
		t.Fatalf("first team %v wants %v", first.ID, first.Merge)
	}
	_ = other
	// the security team's nearest is privacy
	for _, tm := range r.Teams {
		if tm.Brief == "Security" && !strings.Contains(strings.Join(priv, ","), tm.Merge[0]) {
			t.Fatalf("security merge list %v", tm.Merge)
		}
	}
}

func TestPlanIsDeterministic(t *testing.T) {
	ps := append(append(people("priv", 11, 1), people("access", 7, 20)...), people("equal", 3, 40)...)
	a, _ := Plan(ps, cfg)
	b, _ := Plan(ps, cfg)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("two runs differ")
	}
}

func TestValidateSaysWhatIsWrong(t *testing.T) {
	bad := func(ps []model.Person, c model.Config, want string) {
		t.Helper()
		if _, err := Plan(ps, c); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("want %q, got %v", want, err)
		}
	}
	bad(people("priv", 2, 1), model.Config{TeamMin: 5, TeamIdeal: 4, TeamMax: 6}, "teamMin")
	bad([]model.Person{{ID: "a"}, {ID: "a"}}, cfg, "different")
	bad([]model.Person{{ID: "a", Brief: "nope"}}, cfg, "not in the config")
	bad([]model.Person{{ID: "a", With: []string{"zz"}}}, cfg, "not on the roster")
}

// Whatever the roster, nobody is lost or doubled, and with no groups and no fillers every team is
// within the size limits whenever the numbers allow it.
func TestPlanInvariantsOnRandomRosters(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	briefs := []string{"priv", "sec", "access", "equal", ""}
	for n := 0; n < 300; n++ {
		count := 1 + rng.Intn(60)
		var ps []model.Person
		for i := 0; i < count; i++ {
			ps = append(ps, model.Person{ID: fmt.Sprintf("p%d", i), Brief: briefs[rng.Intn(4)]})
		}
		r, err := Plan(ps, cfg)
		if err != nil {
			t.Fatal(err)
		}
		checkOnce(t, ps, r)
		if count >= cfg.TeamMin {
			for _, tm := range r.Teams {
				if len(tm.Members) < cfg.TeamMin || len(tm.Members) > cfg.TeamMax+1 {
					t.Fatalf("roster %d (%d people): team %s has %d", n, count, tm.ID, len(tm.Members))
				}
			}
		}
	}
	// with groups and fillers mixed in: still nobody lost or doubled
	for n := 0; n < 300; n++ {
		count := 2 + rng.Intn(60)
		var ps []model.Person
		for i := 0; i < count; i++ {
			p := model.Person{ID: fmt.Sprintf("p%d", i), Brief: briefs[rng.Intn(5)]}
			if i > 0 && rng.Intn(6) == 0 {
				p.With = []string{fmt.Sprintf("p%d", rng.Intn(i))}
				p.Closed = rng.Intn(2) == 0
			}
			ps = append(ps, p)
		}
		r, err := Plan(ps, cfg)
		if err != nil {
			t.Fatal(err)
		}
		checkOnce(t, ps, r)
	}
}

func TestDefaultsApplyWhenSizesAreLeftOut(t *testing.T) {
	c := model.Config{Briefs: cfg.Briefs}
	r, err := Plan(people("priv", 10, 1), c)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(sizes(r), []int{5, 5}) {
		t.Fatalf("sizes %v", sizes(r))
	}
	d := c.WithDefaults()
	if d.TeamMin != 3 || d.TeamIdeal != 5 || d.TeamMax != 6 || d.Reserve() != 1 {
		t.Fatalf("%+v", d)
	}
}

func TestWalkInReserveKeepsASeatFreeWhenThereIsAChoice(t *testing.T) {
	zero := 0
	ps := people("priv", 12, 1)
	r, _ := Plan(ps, model.Config{TeamMin: 3, TeamIdeal: 5, TeamMax: 6, Briefs: cfg.Briefs})
	for _, tm := range r.Teams {
		if len(tm.Members) > 5 {
			t.Fatalf("a team has %d, no seat for a walk-in: %v", len(tm.Members), sizes(r))
		}
	}
	r, _ = Plan(ps, model.Config{TeamMin: 3, TeamIdeal: 5, TeamMax: 6, WalkInReserve: &zero, Briefs: cfg.Briefs})
	if !reflect.DeepEqual(sizes(r), []int{6, 6}) {
		t.Fatalf("reserve 0 should fill to the maximum: %v", sizes(r))
	}
}

func TestReserveNeverForcesTeamsBelowTheMinimum(t *testing.T) {
	big := 99
	c := model.Config{TeamMin: 4, TeamIdeal: 5, TeamMax: 6, WalkInReserve: &big}
	if c.WithDefaults().Reserve() != 2 { // max - min
		t.Fatalf("reserve %d", c.Reserve())
	}
}

func TestNoEmptyTeamsWhenBigGroupsCannotBeSplit(t *testing.T) {
	ps := people("priv", 12, 1)
	for i := 1; i < 6; i++ {
		ps[0].With = append(ps[0].With, ps[i].ID)
		ps[i].With = []string{ps[0].ID}
		ps[6].With = append(ps[6].With, ps[6+i].ID)
		ps[6+i].With = []string{ps[6].ID}
	}
	r, err := Plan(ps, model.Config{TeamMin: 3, TeamIdeal: 4, TeamMax: 6, Briefs: cfg.Briefs})
	if err != nil {
		t.Fatal(err)
	}
	for _, tm := range r.Teams {
		if len(tm.Members) == 0 {
			t.Fatalf("empty team %s: %v", tm.ID, sizes(r))
		}
	}
	checkOnce(t, ps, r)
}

func TestExactBriefMatchAndCombineWithNilMaps(t *testing.T) {
	if contains("Smart cities", "Art") || !contains("Art / Smart cities", "Art") {
		t.Fatal("brief match must be exact")
	}
	s := &State{}
	o := NewState()
	o.Arrived["p1"] = true
	o.Merged["t2"] = "t1"
	if n := s.Combine(o); n != 1 || s.Merged["t2"] != "t1" {
		t.Fatalf("%d %+v", n, s)
	}
}
