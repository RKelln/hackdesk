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
	if got := PlaceWalkin("Privacy", v, st, cfg, WalkinOpts{}); got != "t1" {
		t.Fatalf("privacy walk-in went to %s", got)
	}
	if got := PlaceWalkin("Nothing", v, st, cfg, WalkinOpts{}); got != "t1" { // the short team, never the empty t3
		t.Fatalf("no-brief walk-in went to %s", got)
	}
	full := here("e", "f", "g", "h")
	full.Walkins = []Walkin{{ID: "w1", Team: "t2"}, {ID: "w2", Team: "t2"}}
	if got := PlaceWalkin("Access", v, full, cfg, WalkinOpts{}); got == "t2" {
		t.Fatal("a full team was chosen")
	}
}

func TestWalkinRules(t *testing.T) {
	no := false
	ts := []model.Team{
		{ID: "t1", Brief: "Privacy", Members: []string{"a1", "a2", "a3", "a4", "a5"}},
		{ID: "t2", Brief: "Access", Members: []string{"b1", "b2", "b3", "b4"}},
		{ID: "t3", Brief: "Privacy", Members: []string{"c1", "c2", "c3", "c4"}, Together: true},
		{ID: "t4", Brief: "Access", Members: []string{"d1"}, Together: true},
	}
	v := views(ts, nil)
	if got := PlaceWalkin("", v, NewState(), cfg, WalkinOpts{BeforeMerge: true}); got != "t2" { // nobody anywhere: the empty team with most room
		t.Fatalf("all empty: %s", got)
	}
	// t1 has 5 (ideal), t2 has 4, t3 (together) has 4, t4 (together) nobody: emptied out
	st := here("a1", "a2", "a3", "a4", "a5", "b1", "b2", "b3", "b4", "c1", "c2", "c3", "c4")
	if got := PlaceWalkin("Privacy", v, st, cfg, WalkinOpts{}); got != "t2" { // to ideal first, before a together team or a match
		t.Fatalf("to ideal: %s", got)
	}
	st.Walkins = []Walkin{{ID: "w1", Team: "t2"}}                      // t2 now at ideal
	if got := PlaceWalkin("", v, st, cfg, WalkinOpts{}); got != "t3" { // the together team is the only one under ideal: ask them
		t.Fatalf("together to ideal: %s", got)
	}
	off := cfg
	off.WalkinsToTogether = &no
	if got := PlaceWalkin("", v, st, off, WalkinOpts{}); got != "t1" { // not together teams: the closest to full, under max
		t.Fatalf("option off: %s", got)
	}
	if got := PlaceWalkin("", v, st, cfg, WalkinOpts{Says: map[string]string{"t3": "no"}}); got != "t1" { // t3 said no
		t.Fatalf("said no: %s", got)
	}
	if got := PlaceWalkin("", v, st, off, WalkinOpts{Says: map[string]string{"t3": "yes"}}); got != "t3" { // said yes: like any team
		t.Fatalf("said yes: %s", got)
	}
	mv := views([]model.Team{{ID: "t1", Members: []string{"a1"}}, {ID: "t3", Members: []string{"c1", "c2", "c3", "c4"}, Together: true}}, map[string]string{"t1": "t3"})
	if got := PlaceWalkin("", mv, here("a1", "c1", "c2", "c3", "c4"), cfg, WalkinOpts{Says: map[string]string{"t3": "no"}}); got != "t3" { // merged: no say
		t.Fatalf("merged team kept its no: %q", got)
	}
	short := here("a1", "a2", "a3", "a4", "a5", "b1", "b2", "b3", "b4", "c1", "c2", "c3")
	if got := PlaceWalkin("Access", v, short, off, WalkinOpts{}); got != "t3" { // a short together team is always topped up
		t.Fatalf("short together: %s", got)
	}
}

func TestWalkinWaitsForListedPeopleRolesAndNo(t *testing.T) {
	ts := []model.Team{
		{ID: "t1", Brief: "Privacy", Members: []string{"a1", "a2", "a3", "a4", "a5"}},
		{ID: "t2", Brief: "Privacy", Members: []string{"b1", "b2", "b3", "b4"}},
		{ID: "t3", Brief: "Privacy", Members: []string{"c1", "c2", "c3", "c4"}},
	}
	v := views(ts, nil)
	// 4 here in each team; t1 also has 1 on the way.
	st := here("a1", "a2", "a3", "a4", "b1", "b2", "b3", "b4", "c1", "c2", "c3", "c4")
	if got := PlaceWalkin("", v, st, cfg, WalkinOpts{}); got != "t1" { // after the merge time: no-shows free seats
		t.Fatalf("after merge: %s", got)
	}
	if got := PlaceWalkin("", v, st, cfg, WalkinOpts{BeforeMerge: true}); got != "t2" { // t1 and t3 keep a seat
		t.Fatalf("before merge: %s", got)
	}
	roles := map[string]string{"a1": "Designer", "b1": "Designer"}
	if got := PlaceWalkin("", v, st, cfg, WalkinOpts{Role: "Designer", RoleOf: roles}); got != "t3" { // no designer there yet
		t.Fatalf("role: %s", got)
	}
	all := here("a1", "b1", "c1")
	if got := PlaceWalkin("", views([]model.Team{{ID: "t1", Members: []string{"a1", "a2", "a3", "a4", "a5", "a6"}}}, nil), all, cfg, WalkinOpts{BeforeMerge: true}); got != "t1" {
		t.Fatalf("every team full of expected people: want a fallback, got %q", got)
	}
	withW := here("a1", "a2", "a3", "a4", "b1", "b2", "b3", "b4", "c1", "c2", "c3", "c4")
	withW.Walkins = []Walkin{{ID: "w", Team: "t2", Role: "Designer"}, {ID: "x", Team: "t1"}, {ID: "y", Team: "t3"}}
	if got := PlaceWalkin("", v, withW, cfg, WalkinOpts{Role: "Designer", RoleOf: map[string]string{"a1": "Designer"}}); got != "t3" { // a walk-in's role counts
		t.Fatalf("walk-in role: %s", got)
	}
	if got := PlaceWalkin("", v, st, cfg, WalkinOpts{Skip: map[string]bool{"t1": true}}); got != "t2" {
		t.Fatalf("a team that said no was chosen: %s", got)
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

func TestAWalkinWhoLeftDoesNotCount(t *testing.T) {
	v := views(three(), nil)
	st := here("a")
	st.Walkins = []Walkin{{ID: "w1", Team: "t1"}, {ID: "w2", Team: "t1", Gone: true}}
	if got := Present(v[0], st); got != 2 {
		t.Fatalf("present %d", got)
	}
}
