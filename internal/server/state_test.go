package server

import (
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
	st, err := s.Apply([]Event{{Type: "arrive", ID: "p1"}, {Type: "arrive", ID: "p1"}, {Type: "walkin", Name: "  Wally\tWalkin ", Team: "t2", Key: "key-aaaa-1"}, {Type: "walkin", Name: "Wally Again", Team: "t2", Key: "key-aaaa-1"}, {Type: "merge", ID: "t3", Team: "t1"}})
	if err != nil {
		t.Fatal(err)
	}
	if !st.Arrived["p1"] || len(st.Walkins) != 1 || st.Walkins[0].Name != "Wally Walkin" || st.Walkins[0].ID != "w1" || st.Merged["t3"] != "t1" || st.Seq != 3 {
		t.Fatalf("%+v", st)
	}
	st, _ = s.Apply([]Event{{Type: "unarrive", ID: "p1"}, {Type: "unmerge", ID: "t3"}, {Type: "unarrive", ID: "p2"}})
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

func TestBadEventsChangeNothing(t *testing.T) {
	s := open(t, t.TempDir(), 0)
	bad := [][]Event{
		{{Type: "arrive", ID: "nobody"}},
		{{Type: "walkin", Name: "", Team: "t1", Key: "key-aaaa-1"}},
		{{Type: "walkin", Name: "X", Team: "zz", Key: "key-aaaa-1"}},
		{{Type: "walkin", Name: "X", Team: "t1", Key: "short"}},
		{{Type: "walkin", Name: "X", Team: "t1", Key: "has space in it"}},
		{{Type: "merge", ID: "t1", Team: "t1"}},
		{{Type: "merge", ID: "t1", Team: "zz"}},
		{{Type: "teleport", ID: "p1"}},
		{{Type: "arrive", ID: "p1"}, {Type: "arrive", ID: "nobody"}}, // the first must not stick
	}
	for _, evs := range bad {
		if _, err := s.Apply(evs); err == nil {
			t.Errorf("accepted %+v", evs)
		}
	}
	if st := s.Snapshot(); st.Seq != 0 || len(st.Arrived) != 0 {
		t.Fatalf("a bad batch left something behind: %+v", st)
	}
	if _, err := s.Apply(make([]Event, 101)); err == nil {
		t.Fatal("accepted 101 events")
	}
}

func TestMergeCyclesAreRefused(t *testing.T) {
	s := open(t, t.TempDir(), 0)
	if _, err := s.Apply([]Event{{Type: "merge", ID: "t1", Team: "t2"}, {Type: "merge", ID: "t2", Team: "t3"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apply([]Event{{Type: "merge", ID: "t3", Team: "t1"}}); err == nil {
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
	if _, err := s2.Apply([]Event{{Type: "arrive", ID: "p3"}}); err != nil {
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
	if err := Wipe(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Fatal("wipe left the folder")
	}
}
