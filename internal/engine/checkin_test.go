package engine

import (
	"reflect"
	"testing"

	"github.com/RKelln/hackdesk/internal/model"
)

func three() []model.Team {
	return []model.Team{
		{ID: "t1", Label: "Team 1", Brief: "Privacy", Members: []string{"a", "b", "c", "d"}, Merge: []string{"t2"}},
		{ID: "t2", Label: "Team 2", Brief: "Access", Members: []string{"e", "f", "g", "h"}, Merge: []string{"t1", "t3"}},
		{ID: "t3", Label: "Team 3", Brief: "", Members: []string{"i", "j"}, Merge: []string{"t2", "t1"}},
	}
}

func here(ids ...string) *State {
	s := NewState()
	for _, id := range ids {
		s.Arrived[id] = true
	}
	return s
}

func views(ts []model.Team, merged map[string]string) []View { return MergedView(ts, merged) }

func TestOnlyTheSmallTeamMerges(t *testing.T) {
	m := SuggestMerges(views(three(), nil), here("a", "b", "c", "d", "e", "f", "g", "h", "i", "j"), cfg)
	if !reflect.DeepEqual(m, []Merge{{"t3", "t2", 6}}) {
		t.Fatalf("%v", m)
	}
}

func TestTwoWeakTeamsJoinBeforeAHealthyOne(t *testing.T) {
	ts := three()
	ts[0].Merge = []string{"t3", "t2"}
	ts[2].Merge = []string{"t1", "t2"}
	m := SuggestMerges(views(ts, nil), here("a", "b", "e", "f", "g", "h"), cfg)
	if !reflect.DeepEqual(m, []Merge{{"t3", "t1", 2}, {"t1", "t2", 6}}) {
		t.Fatalf("%v", m)
	}
}

func TestAClosedGroupIsNeverMergedAwayButTakesOthersIn(t *testing.T) {
	ts := three()
	ts[2].Together = true
	ts[0].Merge = []string{"t3"}
	st := here("a", "b", "e", "f", "g", "h", "i")
	if Low(views(ts, nil)[2], st, cfg) {
		t.Fatal("a closed group is never short")
	}
	m := SuggestMerges(views(ts, nil), st, cfg)
	if !reflect.DeepEqual(m, []Merge{{"t1", "t3", 3}}) {
		t.Fatalf("%v", m)
	}
}

func TestRecordedMergeIsNotSuggestedAgain(t *testing.T) {
	ts := three()
	st := here("a", "b", "c", "d", "e", "f", "g", "h", "i")
	v := views(ts, map[string]string{"t3": "t2"})
	if len(v) != 2 {
		t.Fatalf("%d views", len(v))
	}
	if Present(v[1], st) != 5 {
		t.Fatalf("present %d", Present(v[1], st))
	}
	if m := SuggestMerges(v, st, cfg); len(m) != 0 {
		t.Fatalf("%v", m)
	}
}

func TestNobodyArrivedDoesNotCrash(t *testing.T) {
	m := SuggestMerges(views(three(), nil), NewState(), cfg)
	if len(m) < 1 || len(m) > 2 {
		t.Fatalf("%v", m)
	}
}

func TestWalkinPlacement(t *testing.T) {
	v := views(three(), nil)
	st := here("a", "b", "e", "f", "g", "h")
	if got := PlaceWalkin("Privacy", v, st, cfg); got != "t1" {
		t.Fatalf("privacy walk-in went to %s", got)
	}
	if got := PlaceWalkin("Nothing", v, st, cfg); got != "t3" { // low teams first, then fewest
		t.Fatalf("no-brief walk-in went to %s", got)
	}
	full := here("e", "f", "g", "h")
	full.Walkins = []Walkin{{ID: "w1", Team: "t2"}, {ID: "w2", Team: "t2"}}
	if got := PlaceWalkin("Access", v, full, cfg); got == "t2" {
		t.Fatal("a full team was chosen")
	}
}

func TestExistingTeamCountsItsHeadcount(t *testing.T) {
	ts := append(three(), model.Team{ID: "x1", Label: "Venue team", Brief: "Privacy", Existing: true, Headcount: 5})
	st := here("a", "b", "c", "d")
	st.ExistingHere["x1"] = 2
	v := views(ts, nil)
	if Present(v[3], st) != 2 || !Low(v[3], st, cfg) {
		t.Fatalf("existing team here %d", Present(v[3], st))
	}
	st.ExistingHere["x1"] = 4
	if Low(v[3], st, cfg) {
		t.Fatal("4 here is not short")
	}
}

func TestCombineDesksOnlyAdds(t *testing.T) {
	a, b := here("a", "b"), here("b", "c")
	a.Walkins = []Walkin{{ID: "w1", Name: "Zed", Team: "t1"}}
	b.Walkins = []Walkin{{ID: "w1", Name: "Zed", Team: "t1"}, {ID: "w2", Name: "Yan", Team: "t2"}}
	b.ExistingHere["x1"] = 3
	if n := a.Combine(b); n != 1+1+3 {
		t.Fatalf("new %d", n)
	}
	if n := a.Combine(b); n != 0 {
		t.Fatalf("repeat added %d", n)
	}
	if !a.Arrived["a"] || !a.Arrived["c"] || len(a.Walkins) != 2 {
		t.Fatalf("%+v", a)
	}
}

func TestSameNameWalkinsAreTwoPeopleWhenTheyHaveKeys(t *testing.T) {
	a, b := NewState(), NewState()
	a.Walkins = []Walkin{{ID: "w1", Name: "Sam Fakeson", Team: "t1", Key: "key-aaaa-1"}}
	b.Walkins = []Walkin{{ID: "w1", Name: "Sam Fakeson", Team: "t1", Key: "key-bbbb-2"}, {ID: "w2", Name: "Sam Fakeson", Team: "t1", Key: "key-aaaa-1"}}
	a.Combine(b)
	if len(a.Walkins) != 2 {
		t.Fatalf("%+v", a.Walkins)
	}
	// without keys the old rule holds: same name and team is the same person
	c, d := NewState(), NewState()
	c.Walkins = []Walkin{{ID: "w1", Name: "Sam", Team: "t1"}}
	d.Walkins = []Walkin{{ID: "w1", Name: "Sam", Team: "t1"}}
	c.Combine(d)
	if len(c.Walkins) != 1 {
		t.Fatalf("%+v", c.Walkins)
	}
}
