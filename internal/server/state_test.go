package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var pids = []string{"p1", "p2", "p3"}
var tids = []string{"t1", "t2", "t3"}

func open(t *testing.T, dir string, expire time.Duration) *Store {
	t.Helper()
	s, err := Open(dir, pids, tids, expire)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestApplyIsIdempotentAndReplays(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir, 0)
	st, _, err := s.Apply([]Event{{Type: "arrive", ID: "p1"}, {Type: "arrive", ID: "p1"}, {Type: "walkin", Name: "  Wally\tWalkin ", Team: "t2", Key: "key-aaaa-1"}, {Type: "walkin", Name: "Wally Again", Team: "t2", Key: "key-aaaa-1"}, {Type: "merge", ID: "t3", Team: "t1"}})
	if err != nil {
		t.Fatal(err)
	}
	if !st.Arrived["p1"] || len(st.Walkins) != 1 || st.Walkins[0].Name != "Wally Walkin" || st.Walkins[0].ID != "w1" || st.Merged["t3"] != "t1" || st.Seq != 3 {
		t.Fatalf("%+v", st)
	}
	st, _, _ = s.Apply([]Event{{Type: "unarrive", ID: "p1"}, {Type: "unmerge", ID: "t3"}, {Type: "unarrive", ID: "p2"}})
	if st.Arrived["p1"] || len(st.Merged) != 0 {
		t.Fatalf("%+v", st)
	}
	want := s.Snapshot()
	s.Close()
	again := open(t, dir, 0)
	got := again.Snapshot()
	if got.Seq != want.Seq || len(got.Walkins) != 1 || got.Arrived["p1"] {
		t.Fatalf("replay differs: %+v vs %+v", got, want)
	}
}

func TestBadEventsAreSkippedAndTheRestStillApply(t *testing.T) {
	s := open(t, t.TempDir(), 0)
	bad := []Event{
		{Type: "arrive", ID: "nobody"},
		{Type: "walkin", Name: "", Team: "t1", Key: "key-aaaa-1"},
		{Type: "walkin", Name: "\a\a", Team: "t1", Key: "key-aaaa-2"}, // cleans to nothing
		{Type: "walkin", Name: "X", Team: "zz", Key: "key-aaaa-3"},
		{Type: "walkin", Name: "X", Team: "t1", Key: "short"},
		{Type: "walkin", Name: "X", Team: "t1", Key: "has space in it"},
		{Type: "merge", ID: "t1", Team: "t1"},
		{Type: "merge", ID: "t1", Team: "zz"},
		{Type: "teleport", ID: "p1"},
	}
	evs := append(append([]Event{{Type: "arrive", ID: "p1"}}, bad...), Event{Type: "arrive", ID: "p2"})
	st, rejected, err := s.Apply(evs)
	if err != nil || rejected != len(bad) || !st.Arrived["p1"] || !st.Arrived["p2"] || st.Seq != 2 {
		t.Fatalf("%v %d %+v", err, rejected, st)
	}
	if _, _, err := s.Apply(make([]Event, 101)); err == nil {
		t.Fatal("accepted 101 events")
	}
}

func TestOneBadEventCannotBlockCrossingMerges(t *testing.T) {
	s := open(t, t.TempDir(), 0)
	s.Apply([]Event{{Type: "merge", ID: "t2", Team: "t3"}})
	st, rejected, _ := s.Apply([]Event{{Type: "arrive", ID: "p1"}, {Type: "merge", ID: "t3", Team: "t2"}})
	if rejected != 1 || !st.Arrived["p1"] {
		t.Fatalf("%d %+v", rejected, st)
	}
}

func TestLogHoldsOnlyWhatTheStateHolds(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir, 0)
	s.Apply([]Event{{Type: "walkin", Name: "Ann", Brief: strings.Repeat("b", 60000), Team: "t1", Key: "key-aaaa-1"}})
	s.Close()
	b, _ := os.ReadFile(filepath.Join(dir, "state.jsonl"))
	if len(b) > 2000 {
		t.Fatalf("a %d byte log for one walk-in", len(b))
	}
}

func TestWalkinsAreCapped(t *testing.T) {
	s := open(t, t.TempDir(), 0)
	for i := 0; i < MaxWalkins+5; i++ {
		s.Apply([]Event{{Type: "walkin", Name: "W", Team: "t1", Key: fmt.Sprintf("key-%08d", i)}})
	}
	if n := len(s.Snapshot().Walkins); n != MaxWalkins {
		t.Fatalf("%d walk-ins", n)
	}
}

func TestWipeRefusesWhileAServerRuns(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir, 0)
	if err := Wipe(dir, false); err == nil {
		t.Fatal("wiped under a running server")
	}
	s.Close() // removes the pid file
	if err := Wipe(dir, false); err != nil {
		t.Fatal(err)
	}
}

func TestMergeCyclesAreRefused(t *testing.T) {
	s := open(t, t.TempDir(), 0)
	if _, _, err := s.Apply([]Event{{Type: "merge", ID: "t1", Team: "t2"}, {Type: "merge", ID: "t2", Team: "t3"}}); err != nil {
		t.Fatal(err)
	}
	if st, n, _ := s.Apply([]Event{{Type: "merge", ID: "t3", Team: "t1"}}); n != 1 || st.Merged["t3"] != "" {
		t.Fatal("a circular merge was accepted")
	}
}

func TestNamesAreCleaned(t *testing.T) {
	if got := cleanName("a\u0000b\n c   " + strings.Repeat("é", 200)); strings.ContainsAny(got, "\x00\n ") || len([]rune(got)) != MaxNameLen {
		t.Fatalf("%q", got)
	}
}

func TestReplayToleratesJunkTruncationAndUnknownIds(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir, 0)
	s.Apply([]Event{{Type: "arrive", ID: "p1"}})
	s.Close()
	path := filepath.Join(dir, "state.jsonl")
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	f.WriteString("not json at all\n")
	f.WriteString(`{"n":9,"at":1,"type":"arrive","id":"ghost"}` + "\n")
	f.WriteString(strings.Repeat("x", 2<<20) + "\n")
	f.WriteString(`{"n":10,"at":1,"type":"arrive","id":"p2"}` + "\n")
	f.WriteString(`{"n":11,"at":1,"type":"arrive","id":"p3"`) // cut off, no newline
	f.Close()
	s2 := open(t, dir, 0)
	st := s2.Snapshot()
	if !st.Arrived["p1"] || !st.Arrived["p2"] || st.Arrived["p3"] || st.Arrived["ghost"] {
		t.Fatalf("%+v", st)
	}
	// and it can keep writing after a cut-off line
	if _, _, err := s2.Apply([]Event{{Type: "arrive", ID: "p3"}}); err != nil {
		t.Fatal(err)
	}
	s2.Close()
	if st := open(t, dir, 0).Snapshot(); !st.Arrived["p3"] {
		t.Fatalf("a write after a cut-off line was lost: %+v", st)
	}
}

func TestFilesArePrivateAndExpiryWipes(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s := open(t, dir, time.Hour)
	s.Apply([]Event{{Type: "arrive", ID: "p1"}})
	s.Close()
	if i, _ := os.Stat(dir); i.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode %v", i.Mode())
	}
	if i, _ := os.Stat(filepath.Join(dir, "state.jsonl")); i.Mode().Perm() != 0o600 {
		t.Fatalf("log mode %v", i.Mode())
	}
	// make the log look old
	b, _ := os.ReadFile(filepath.Join(dir, "state.jsonl"))
	old := `{"hackdesk":1,"started":1000}` + string(b[strings.Index(string(b), "\n"):])
	os.WriteFile(filepath.Join(dir, "state.jsonl"), []byte(old), 0o600)
	if st := open(t, dir, time.Hour).Snapshot(); len(st.Arrived) != 0 {
		t.Fatalf("an expired log was kept: %+v", st)
	}
	if err := Wipe(dir, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Fatal("wipe left the folder")
	}
}

func TestWalkinsWithTheSameNameAreSeparatePeople(t *testing.T) {
	s := open(t, t.TempDir(), 0)
	st, rej, _ := s.Apply([]Event{{Type: "walkin", Name: "Sam Fakeson", Team: "t1", Key: "key-aaaa-1"}, {Type: "walkin", Name: "Sam Fakeson", Team: "t1", Key: "key-bbbb-2"}})
	if rej != 0 || len(st.Walkins) != 2 || st.Walkins[0].ID == st.Walkins[1].ID {
		t.Fatalf("%d %+v", rej, st.Walkins)
	}
}

func TestSelfArriveIsMarkedAndUndoable(t *testing.T) {
	s := open(t, t.TempDir(), 0)
	st, _, _ := s.Apply([]Event{{Type: "selfarrive", ID: "p1"}, {Type: "selfarrive", ID: "p1"}, {Type: "selfarrive", ID: "ghost"}})
	if !st.Arrived["p1"] || !st.Self["p1"] || st.Seq != 1 {
		t.Fatalf("%+v", st)
	}
	// a person staff already ticked is not marked as self-checked
	s.Apply([]Event{{Type: "arrive", ID: "p2"}, {Type: "selfarrive", ID: "p2"}})
	if st := s.Snapshot(); st.Self["p2"] {
		t.Fatalf("%+v", st)
	}
	st, _, _ = s.Apply([]Event{{Type: "unarrive", ID: "p1"}})
	if st.Arrived["p1"] || st.Self["p1"] {
		t.Fatalf("%+v", st)
	}
	dir := t.TempDir()
	r := open(t, dir, 0)
	r.Apply([]Event{{Type: "selfarrive", ID: "p3"}})
	r.Close()
	if got := open(t, dir, 0).Snapshot(); !got.Self["p3"] {
		t.Fatalf("replay lost the self flag: %+v", got)
	}
}

func TestMovingPeopleAndWalkinsAndMakingATeam(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir, 0)
	st, rej, err := s.Apply([]Event{
		{Type: "walkin", Name: "Wally Walkin", Team: "t2", Key: "key-aaaa-1"},
		{Type: "move", ID: "p1", Team: "t3"},
		{Type: "move", ID: "p1", Team: "t3"},                    // again: nothing changes
		{Type: "move", ID: "p2", Team: "x_abc123"},              // a team staff make
		{Type: "move", ID: "p3", Team: "x_abc123"},              // joins the same new team
		{Type: "move", Key: "key-aaaa-1", Team: "x_abc123"},     // a walk-in moves too
		{Type: "move", ID: "p1", Team: "nope"},                  // unknown team
		{Type: "move", ID: "zz", Team: "t1"},                    // unknown person
		{Type: "move", Team: "t1"},                              // neither
		{Type: "move", ID: "p1", Key: "key-aaaa-1", Team: "t1"}, // both
		{Type: "move", Key: "key-none-9", Team: "t1"},           // unknown walk-in
		{Type: "move", ID: "p1", Team: "x_bad!"},                // bad new id
	})
	if err != nil {
		t.Fatal(err)
	}
	if rej != 6 || st.Moved["p1"] != "t3" || st.Moved["p2"] != "x_abc123" || st.Moved["p3"] != "x_abc123" || st.Walkins[0].Team != "x_abc123" || len(st.NewTeams) != 1 {
		t.Fatalf("rejected %d: %+v", rej, st)
	}
	if st2, _, _ := s.Apply([]Event{{Type: "merge", ID: "x_abc123", Team: "t1"}}); st2.Merged["x_abc123"] != "t1" {
		t.Fatalf("a made team can be merged: %+v", st2)
	}
	want := s.Snapshot()
	s.Close()
	got := open(t, dir, 0).Snapshot()
	if got.Seq != want.Seq || got.Moved["p2"] != "x_abc123" || len(got.NewTeams) != 1 || got.Walkins[0].Team != "x_abc123" {
		t.Fatalf("replay differs: %+v vs %+v", got, want)
	}
}

func TestMadeTeamsAreCapped(t *testing.T) {
	s := open(t, t.TempDir(), 0)
	var evs []Event
	for i := 0; i < MaxNewTeams+5; i++ {
		evs = append(evs, Event{Type: "move", ID: "p1", Team: fmt.Sprintf("x_team%03d", i)})
	}
	st, _, _ := s.Apply(evs)
	if len(st.NewTeams) != MaxNewTeams {
		t.Fatalf("%d", len(st.NewTeams))
	}
}

func TestTeamsSayYesOrNoToWalkinsAndItReplays(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir, 0)
	st, rejected, err := s.Apply([]Event{{Type: "walkins", Team: "t1", Says: "no"}, {Type: "walkins", Team: "t2", Says: "yes"},
		{Type: "walkins", Team: "t2", Says: "yes"}, {Type: "walkins", Team: "t9", Says: "no"}, {Type: "walkins", Team: "t3", Says: "maybe"}})
	if err != nil || rejected != 2 || st.Open["t1"] != "no" || st.Open["t2"] != "yes" || len(st.Open) != 2 || st.Seq != 2 {
		t.Fatalf("%v %d %+v", err, rejected, st)
	}
	st, _, _ = s.Apply([]Event{{Type: "walkins", Team: "t1"}})
	if _, ok := st.Open["t1"]; ok {
		t.Fatal("empty says should go back to ask")
	}
	s.Close()
	again := open(t, dir, 0)
	if got := again.Snapshot(); got.Open["t2"] != "yes" || len(got.Open) != 1 {
		t.Fatalf("replay: %+v", got.Open)
	}
}

func TestAWalkinCanLeaveAndComeBack(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir, 0)
	st, rejected, _ := s.Apply([]Event{{Type: "walkin", Name: "Wally", Team: "t1", Key: "key-aaaa-1"}, {Type: "unarrive", Key: "key-aaaa-1"},
		{Type: "unarrive", Key: "key-aaaa-1"}, {Type: "unarrive", Key: "key-nobody-1"}})
	if rejected != 1 || len(st.Walkins) != 1 || !st.Walkins[0].Gone || st.Seq != 2 {
		t.Fatalf("%d %+v", rejected, st)
	}
	s.Close()
	again := open(t, dir, 0)
	st, _, _ = again.Apply([]Event{{Type: "arrive", Key: "key-aaaa-1"}})
	if st.Walkins[0].Gone || st.Seq != 3 {
		t.Fatalf("back: %+v", st)
	}
}
