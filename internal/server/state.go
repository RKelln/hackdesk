// Package server is the shared check-in state and the HTTP front for it. Several desks tick people
// in on their own devices; this keeps one answer. State is an append-only log of events, so a restart
// replays it, and ticks only ever add except for an explicit undo.
package server

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Limits on what one request or one log can hold.
const (
	MaxNameLen   = 80
	MaxEvents    = 200000
	MaxWalkins   = 2000
	maxLineBytes = 1 << 20
)

// Event is one change. Types: arrive, unarrive, selfarrive (the person did it themselves), walkin, merge, unmerge,
// move (one person, or one walk-in by key, to another team, which may be a new one), walkins (whether a team
// that came together takes walk-ins: says "yes", "no", or "" to ask them).
type Event struct {
	Type  string `json:"type"`
	ID    string `json:"id,omitempty"`    // person id (arrive, unarrive, move) or the team that was merged away (merge, unmerge)
	Team  string `json:"team,omitempty"`  // walkin and move: their team; merge: the team it joins
	Name  string `json:"name,omitempty"`  // walkin
	Brief string `json:"brief,omitempty"` // walkin
	Role  string `json:"role,omitempty"`  // walkin, optional
	Says  string `json:"says,omitempty"`  // walkins: "yes", "no" or "" (ask)
	Key   string `json:"key,omitempty"`   // walkin: chosen by the device, so a retry is not a second person; move: the walk-in to move
}

type logLine struct {
	N  int   `json:"n"`
	At int64 `json:"at"`
	Event
}

// Walkin is someone not on the roster.
type Walkin struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Name  string `json:"name"`
	Brief string `json:"brief,omitempty"`
	Role  string `json:"role,omitempty"`
	Team  string `json:"team"`
	// Gone marks a walk-in who left (unticked); they stay on the list and can be ticked again.
	Gone bool `json:"gone,omitempty"`
}

// State is what every desk sees.
type State struct {
	Seq     int               `json:"seq"`
	Arrived map[string]bool   `json:"arrived"`
	Walkins []Walkin          `json:"walkins"`
	Merged  map[string]string `json:"merged"`
	// Moved is where a listed person was moved to by staff (person id to team id). NewTeams are the teams staff
	// made on the day, in order; they are numbered after the planned teams.
	Moved    map[string]string `json:"moved"`
	NewTeams []string          `json:"newteams"`
	// Self marks people who checked themselves in on their phone, so staff can tell them from desk
	// check-ins. It is information only: they count as here.
	Self map[string]bool `json:"self"`
	// Open is what a team that came together said about walk-ins: "yes" or "no" (missing: ask them).
	Open map[string]string `json:"open"`
}

// Store holds the state and its log.
type Store struct {
	mu      sync.Mutex
	st      State
	people  map[string]bool
	teams   map[string]bool
	dir     string
	f       *os.File
	n       int
	started time.Time
}

const header = `{"hackdesk":1,"started":%d}` + "\n"

// Open reads or starts the log in dir. It makes dir private (0700) and the log 0600. If the log is
// older than expire (when expire > 0) it is wiped and started again.
func Open(dir string, personIDs, teamIDs []string, expire time.Duration) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	_ = os.Chmod(dir, 0o700)
	s := &Store{dir: dir, people: map[string]bool{}, teams: map[string]bool{}, started: time.Now()}
	for _, id := range personIDs {
		s.people[id] = true
	}
	for _, id := range teamIDs {
		s.teams[id] = true
	}
	path := filepath.Join(dir, "state.jsonl")
	s.reset()
	if f, err := os.Open(path); err == nil {
		s.replay(f)
		f.Close()
		if expire > 0 && time.Since(s.started) > expire {
			if err := os.Remove(path); err != nil {
				return nil, err
			}
			s.reset()
			s.started = time.Now()
			s.n = 0
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	_ = os.Chmod(path, 0o600)
	s.f = f
	_ = os.WriteFile(filepath.Join(dir, "server.pid"), []byte(fmt.Sprint(os.Getpid())), 0o600)
	if info, _ := f.Stat(); info.Size() == 0 {
		if _, err := fmt.Fprintf(f, header, s.started.Unix()); err != nil {
			return nil, err
		}
		_ = f.Sync()
	} else if info.Size() > 0 {
		// a crash can leave the last line without its newline: start the next on a new line
		if b, err := os.ReadFile(path); err == nil && len(b) > 0 && b[len(b)-1] != '\n' {
			_, _ = f.WriteString("\n")
		}
	}
	return s, nil
}

func (s *Store) reset() {
	s.st = State{Arrived: map[string]bool{}, Walkins: []Walkin{}, Merged: map[string]string{}, Moved: map[string]string{}, NewTeams: []string{}, Self: map[string]bool{}, Open: map[string]string{}}
}

// replay rebuilds the state. Lines that do not parse (a cut last line, junk) and events that no
// longer fit the roster are skipped; it never fails the start.
func (s *Store) replay(f *os.File) {
	r := bufio.NewReaderSize(f, 64*1024)
	count := 0
	for count < MaxEvents+1 {
		line, err := r.ReadBytes('\n')
		if len(line) > maxLineBytes {
			line = nil
		}
		if len(strings.TrimSpace(string(line))) > 0 {
			var h struct {
				Hackdesk int   `json:"hackdesk"`
				Started  int64 `json:"started"`
			}
			if json.Unmarshal(line, &h) == nil && h.Hackdesk == 1 {
				s.started = time.Unix(h.Started, 0)
			} else {
				var l logLine
				if json.Unmarshal(line, &l) == nil && l.Type != "" {
					if _, err := s.apply(l.Event, false); err == nil {
						count++
						s.n++
					}
				}
			}
		}
		if err != nil {
			break
		}
	}
}

// Snapshot returns a copy of the state.
func (s *Store) Snapshot() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.copy()
}

func (s *Store) copy() State {
	c := State{Seq: s.st.Seq, Arrived: map[string]bool{}, Walkins: append([]Walkin{}, s.st.Walkins...), Merged: map[string]string{}, Moved: map[string]string{}, NewTeams: append([]string{}, s.st.NewTeams...), Self: map[string]bool{}, Open: map[string]string{}}
	for k, v := range s.st.Open {
		c.Open[k] = v
	}
	for k, v := range s.st.Moved {
		c.Moved[k] = v
	}
	for k, v := range s.st.Self {
		c.Self[k] = v
	}
	for k, v := range s.st.Arrived {
		c.Arrived[k] = v
	}
	for k, v := range s.st.Merged {
		c.Merged[k] = v
	}
	return c
}

// Apply validates and applies events one at a time. An event that does not fit (unknown person, bad
// name, a merge that would loop) is skipped and counted, and the rest still apply, so one bad event can
// never stop a desk's ticks. An event that changes nothing (already here) is neither an error nor
// logged. Only changed events are written. It returns the new state and how many were skipped. A batch
// that is too long, or a full log, is an error and applies nothing.
func (s *Store) Apply(evs []Event) (State, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(evs) > 100 {
		return State{}, 0, fmt.Errorf("too many events in one request")
	}
	save := s.copy()
	var changed []Event
	rejected := 0
	for _, e := range evs {
		if s.n+len(changed) >= MaxEvents {
			s.st = save
			return State{}, 0, fmt.Errorf("the log is full")
		}
		ch, err := s.apply(e, true)
		if err != nil {
			rejected++
			continue
		}
		if ch {
			changed = append(changed, e)
		}
	}
	if len(changed) > 0 && s.f != nil {
		var sb strings.Builder
		for i, e := range changed {
			b, _ := json.Marshal(logLine{N: s.n + i + 1, At: time.Now().Unix(), Event: s.sanitized(e)})
			sb.WriteByte('\n') // a line cut short by an earlier failed write ends here, so it cannot swallow this one
			sb.Write(b)
		}
		sb.WriteByte('\n')
		if _, err := s.f.WriteString(sb.String()); err != nil {
			s.st = save
			return State{}, 0, err
		}
		_ = s.f.Sync()
		s.n += len(changed)
	}
	return s.copy(), rejected, nil
}

// sanitized is what goes in the log: the same cleaned values the state holds, so the log can never
// hold more than the state does.
func (s *Store) sanitized(e Event) Event {
	e.Name = cleanName(e.Name)
	e.Brief = cleanName(e.Brief)
	e.Role = cleanName(e.Role)
	return e
}

// cleanName removes control characters, collapses spaces and cuts to MaxNameLen runes.
func cleanName(n string) string {
	var out []rune
	for _, r := range n {
		switch {
		case unicode.IsControl(r) || r == ' ' || r == ' ':
			out = append(out, ' ')
		default:
			out = append(out, r)
		}
	}
	n = strings.Join(strings.Fields(string(out)), " ")
	if r := []rune(n); len(r) > MaxNameLen {
		n = string(r[:MaxNameLen])
	}
	return n
}

func validKey(k string) bool {
	if len(k) < 8 || len(k) > 64 {
		return false
	}
	for _, r := range k {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// MaxNewTeams caps the teams staff can make on the day.
const MaxNewTeams = 30

// teamOK says whether id is a planned team or one staff made.
func (s *Store) teamOK(id string) bool {
	if s.teams[id] {
		return true
	}
	for _, t := range s.st.NewTeams {
		if t == id {
			return true
		}
	}
	return false
}

// validNewTeam is the shape of an id a device picks for a team it is making: x_ and a few letters or digits.
func validNewTeam(id string) bool {
	if len(id) < 8 || len(id) > 26 || id[:2] != "x_" {
		return false
	}
	for _, r := range id[2:] {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

// apply changes s.st. It reports whether anything changed.
func (s *Store) apply(e Event, live bool) (bool, error) {
	switch e.Type {
	case "arrive", "unarrive":
		if e.ID == "" && e.Key != "" { // a walk-in who left, or came back
			i := -1
			for j, w := range s.st.Walkins {
				if w.Key == e.Key {
					i = j
				}
			}
			if i < 0 {
				return false, fmt.Errorf("unknown walk-in")
			}
			gone := e.Type == "unarrive"
			if s.st.Walkins[i].Gone == gone {
				return false, nil
			}
			s.st.Walkins[i].Gone = gone
			break
		}
		if !s.people[e.ID] {
			return false, fmt.Errorf("unknown person")
		}
		want := e.Type == "arrive"
		if s.st.Arrived[e.ID] == want {
			return false, nil
		}
		if want {
			s.st.Arrived[e.ID] = true
		} else {
			delete(s.st.Arrived, e.ID)
			delete(s.st.Self, e.ID)
		}
	case "selfarrive":
		if !s.people[e.ID] {
			return false, fmt.Errorf("unknown person")
		}
		if s.st.Arrived[e.ID] {
			return false, nil
		}
		s.st.Arrived[e.ID] = true
		s.st.Self[e.ID] = true
	case "walkin":
		name := cleanName(e.Name)
		if name == "" || !s.teamOK(e.Team) || !validKey(e.Key) {
			return false, fmt.Errorf("a walk-in needs a name, a team and a key")
		}
		for _, w := range s.st.Walkins {
			if w.Key == e.Key {
				return false, nil
			}
		}
		if len(s.st.Walkins) >= MaxWalkins {
			return false, fmt.Errorf("too many walk-ins")
		}
		brief := cleanName(e.Brief)
		s.st.Walkins = append(s.st.Walkins, Walkin{ID: fmt.Sprintf("w%d", len(s.st.Walkins)+1), Key: e.Key, Name: name, Brief: brief, Role: cleanName(e.Role), Team: e.Team})
	case "move":
		if !s.teamOK(e.Team) && !(validNewTeam(e.Team) && len(s.st.NewTeams) < MaxNewTeams) {
			return false, fmt.Errorf("unknown team")
		}
		if (e.ID == "") == (e.Key == "") {
			return false, fmt.Errorf("a move needs a person or a walk-in")
		}
		if e.ID != "" {
			if !s.people[e.ID] {
				return false, fmt.Errorf("unknown person")
			}
			if s.st.Moved[e.ID] == e.Team {
				return false, nil
			}
		} else {
			i := -1
			for j, w := range s.st.Walkins {
				if w.Key == e.Key {
					i = j
				}
			}
			if i < 0 {
				return false, fmt.Errorf("unknown walk-in")
			}
			if s.st.Walkins[i].Team == e.Team {
				return false, nil
			}
			s.st.Walkins[i].Team = e.Team
		}
		if !s.teamOK(e.Team) {
			s.st.NewTeams = append(s.st.NewTeams, e.Team)
		}
		if e.ID != "" {
			s.st.Moved[e.ID] = e.Team
		}
	case "merge":
		if !s.teamOK(e.ID) || !s.teamOK(e.Team) || e.ID == e.Team {
			return false, fmt.Errorf("a merge needs two different teams")
		}
		if s.st.Merged[e.ID] == e.Team {
			return false, nil
		}
		for at, i := e.Team, 0; at != "" && i < 1000; i++ { // joining its own descendant would loop
			if at == e.ID {
				return false, fmt.Errorf("that merge would go round in a circle")
			}
			at = s.st.Merged[at]
		}
		s.st.Merged[e.ID] = e.Team
	case "walkins":
		if !s.teamOK(e.Team) {
			return false, fmt.Errorf("unknown team")
		}
		if e.Says != "" && e.Says != "yes" && e.Says != "no" {
			return false, fmt.Errorf("says is yes, no or empty")
		}
		if s.st.Open[e.Team] == e.Says {
			return false, nil
		}
		if e.Says == "" {
			delete(s.st.Open, e.Team)
		} else {
			s.st.Open[e.Team] = e.Says
		}
	case "unmerge":
		if !s.teamOK(e.ID) {
			return false, fmt.Errorf("unknown team")
		}
		if _, ok := s.st.Merged[e.ID]; !ok {
			return false, nil
		}
		delete(s.st.Merged, e.ID)
	default:
		return false, fmt.Errorf("unknown event type")
	}
	s.st.Seq++
	return true, nil
}

// Close closes the log.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = os.Remove(filepath.Join(s.dir, "server.pid"))
	if s.f != nil {
		f := s.f
		s.f = nil
		return f.Close()
	}
	return nil
}

// Started is when this log began (for expiry).
func (s *Store) Started() time.Time { return s.started }

// Wipe deletes the log and the data folder if it is then empty. It refuses while a server seems to be
// running on the folder (its pid file is there), because that server would keep writing to the deleted
// file; stop it first, or pass force after a crash left the file behind.
func Wipe(dir string, force bool) error {
	if _, err := os.Stat(filepath.Join(dir, "server.pid")); err == nil && !force {
		return fmt.Errorf("a server seems to be running on %s (server.pid is there): stop it first, or use --force if it crashed", dir)
	}
	_ = os.Remove(filepath.Join(dir, "server.pid"))
	if err := os.Remove(filepath.Join(dir, "state.jsonl")); err != nil && !os.IsNotExist(err) {
		return err
	}
	_ = os.Remove(dir)
	return nil
}
