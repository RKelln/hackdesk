package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/RKelln/hackdesk/internal/model"
	"github.com/RKelln/hackdesk/internal/names"
)

// Directory lets a person find their own team by typing their name. It holds names, so it lives only
// in the server's memory, and what it gives back is limited to that one person's own team.
type Directory struct {
	ix     *names.Index
	ids    []string
	name   map[string]string // id -> name as listed
	teamOf map[string]string // person id -> team id
	team   map[string]model.Team
}

// NewDirectory indexes the roster and teams.
func NewDirectory(people []model.Person, teams []model.Team) *Directory {
	d := &Directory{name: map[string]string{}, teamOf: map[string]string{}, team: map[string]model.Team{}}
	var listed []string
	for _, p := range people {
		d.ids = append(d.ids, p.ID)
		listed = append(listed, p.Name)
		d.name[p.ID] = p.Name
	}
	d.ix = names.NewIndex(d.ids, listed)
	for _, t := range teams {
		d.team[t.ID] = t
		for _, m := range t.Members {
			d.teamOf[m] = t.ID
		}
	}
	return d
}

// newLabel is "Team N" for a team staff made: N counts on from the highest planned team number.
func (d *Directory) newLabel(made []string, id string) string {
	top := 0
	for _, t := range d.team {
		var n int
		if _, err := fmt.Sscanf(t.Label, "Team %d", &n); err == nil && n > top {
			top = n
		}
	}
	if top == 0 {
		top = len(d.team)
	}
	for i, x := range made {
		if x == id {
			return fmt.Sprintf("Team %d", top+1+i)
		}
	}
	return "Team"
}

// me answers "which team am I?". It needs no sign-in, so it gives away as little as it can: one answer
// for a name nobody has and a name two people share, nothing about anyone but the person the typed name
// fits, a wait before every answer, and a limit on how many it will answer a second.
func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	if s.o.Directory == nil {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "post only", http.StatusMethodNotAllowed)
		return
	}
	if !s.lookupAllowed() {
		http.Error(w, "busy, try again in a moment", http.StatusTooManyRequests)
		return
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	var in struct {
		Name string `json:"name"`
	}
	if err := dec.Decode(&in); err != nil || len(in.Name) > 200 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	d := s.o.Directory
	ids := d.ix.Find(in.Name)
	time.Sleep(s.o.LookupDelay) // the same wait for every answer, found or not
	if len(ids) != 1 {
		writeJSON(w, map[string]string{"status": "ask"})
		return
	}
	id := ids[0]
	st, _, err := s.st.Apply([]Event{{Type: "selfarrive", ID: id}})
	if err != nil {
		st = s.st.Snapshot() // the log being full must not stop anyone finding their team
	}
	tid := d.teamOf[id]
	if to := st.Moved[id]; to != "" { // staff moved them
		tid = to
	}
	for i := 0; i < 100 && st.Merged[tid] != ""; i++ { // a team that was merged away: the team they joined
		tid = st.Merged[tid]
	}
	t, ok := d.team[tid]
	if !ok { // a team staff made on the day: numbered after the planned ones, in the order it was made
		t.Label = d.newLabel(st.NewTeams, tid)
	}
	writeJSON(w, map[string]string{"status": "found", "name": d.name[id], "team": t.Label, "brief": t.Brief})
}

// lookupAllowed lets at most 30 lookups a second through for the whole server.
func (s *Server) lookupAllowed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().Truncate(time.Second)
	if !now.Equal(s.lookSec) {
		s.lookSec, s.lookN = now, 0
	}
	s.lookN++
	return s.lookN <= 30
}
