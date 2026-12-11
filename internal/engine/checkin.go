package engine

import (
	"sort"
	"strings"

	"github.com/RKelln/hackdesk/internal/model"
)

// Walkin is someone who turned up and was not on the roster.
type Walkin struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Brief string `json:"brief,omitempty"`
	Team  string `json:"team"`
	// Key is chosen by the desk that added them. Two walk-ins with the same name are two people, told
	// apart by it; a list with no keys falls back to name and team.
	Key string `json:"key,omitempty"`
}

// State is what check-in records. Arrivals are only ever added, so two desks can be combined by
// taking the union and never clash.
type State struct {
	Arrived      map[string]bool   `json:"arrived"`
	Walkins      []Walkin          `json:"walkins"`
	ExistingHere map[string]int    `json:"existingHere,omitempty"` // headcount here for existing teams
	Merged       map[string]string `json:"merged,omitempty"`       // recorded merges: from team -> into team
}

// NewState returns an empty state.
func NewState() *State {
	return &State{Arrived: map[string]bool{}, ExistingHere: map[string]int{}, Merged: map[string]string{}}
}

// Combine adds another desk's arrivals. It reports how many were new.
func (s *State) Combine(o *State) int {
	n := 0
	if s.Arrived == nil {
		s.Arrived = map[string]bool{}
	}
	if s.ExistingHere == nil {
		s.ExistingHere = map[string]int{}
	}
	if s.Merged == nil {
		s.Merged = map[string]string{}
	}
	for from, into := range o.Merged { // recorded merges are only added too
		if _, ok := s.Merged[from]; !ok {
			s.Merged[from] = into
		}
	}
	for id, v := range o.Arrived {
		if v && !s.Arrived[id] {
			s.Arrived[id] = true
			n++
		}
	}
	for _, w := range o.Walkins {
		dup := false
		for _, x := range s.Walkins {
			if w.Key != "" {
				dup = dup || x.Key == w.Key
			} else if x.Key == "" && x.Name == w.Name && x.Team == w.Team {
				dup = true
			}
		}
		if !dup {
			w.ID = "w" + itoa(len(s.Walkins)+1)
			s.Walkins = append(s.Walkins, w)
			n++
		}
	}
	for id, c := range o.ExistingHere { // counts only go up
		if c > s.ExistingHere[id] {
			n += c - s.ExistingHere[id]
			s.ExistingHere[id] = c
		}
	}
	return n
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// View is a team as it stands after the merges people recorded. A merged team keeps every member
// of its parts, so nobody is split.
type View struct {
	model.Team
	IDs []string `json:"ids"`
}

// MergedView applies recorded merges.
func MergedView(teams []model.Team, merged map[string]string) []View {
	head := func(id string) string {
		seen := map[string]bool{}
		for merged[id] != "" && !seen[id] {
			seen[id] = true
			id = merged[id]
		}
		return id
	}
	idx := map[string]int{}
	var out []View
	for _, t := range teams {
		h := head(t.ID)
		i, ok := idx[h]
		if !ok {
			i = len(out)
			idx[h] = i
			out = append(out, View{Team: model.Team{ID: h, Together: true}})
		}
		v := &out[i]
		if v.Label == "" {
			v.Label = t.Label
		} else {
			v.Label += " + " + t.Label
		}
		if t.Brief != "" && !contains(v.Brief, t.Brief) {
			if v.Brief != "" {
				v.Brief += " / "
			}
			v.Brief += t.Brief
		}
		v.Members = append(v.Members, t.Members...)
		v.Expected += t.Expected
		v.Headcount += t.Headcount
		v.Existing = v.Existing || t.Existing
		v.Together = v.Together && t.Together
		v.Merge = append(v.Merge, t.Merge...)
		v.IDs = append(v.IDs, t.ID)
	}
	for i := range out {
		var m []string
		seen := map[string]bool{out[i].ID: true}
		for _, x := range out[i].Merge {
			x = head(x)
			if !seen[x] {
				seen[x] = true
				m = append(m, x)
			}
		}
		out[i].Merge = m
	}
	return out
}

// contains reports whether sub is one of the parts of a " / "-joined brief, exactly.
func contains(s, sub string) bool {
	for _, part := range strings.Split(s, " / ") {
		if part == sub {
			return true
		}
	}
	return false
}

// Present counts the people of a team who are here.
func Present(v View, st *State) int {
	n := 0
	for _, id := range v.Members {
		if st.Arrived[id] {
			n++
		}
	}
	for _, id := range v.IDs {
		n += st.ExistingHere[id]
	}
	for _, w := range st.Walkins {
		for _, id := range v.IDs {
			if w.Team == id {
				n++
			}
		}
	}
	return n
}

// Low reports whether a team is short. A closed group is never short.
func Low(v View, st *State, cfg model.Config) bool {
	cfg = cfg.WithDefaults()
	return !v.Together && Present(v, st) < cfg.TeamMin
}

// Full reports whether a team is at teamMax.
func Full(v View, st *State, cfg model.Config) bool {
	cfg = cfg.WithDefaults()
	return Present(v, st) >= cfg.TeamMax
}

// Merge is a suggested merge of one whole team into another.
type Merge struct {
	From string `json:"from"`
	Into string `json:"into"`
	Size int    `json:"size"`
}

// SuggestMerges proposes whole-team merges so no team is under teamMin. The smallest short team
// joins the first neighbour that is itself short (two weak teams make one viable team), else the
// first neighbour that would stay within teamMax, else the first neighbour. A closed group is
// never merged away but may be a destination.
func SuggestMerges(views []View, st *State, cfg model.Config) []Merge {
	cfg = cfg.WithDefaults()
	type u struct {
		id       string
		size     int
		together bool
		merge    []string
	}
	live := map[string]*u{}
	var order []string
	for _, v := range views {
		live[v.ID] = &u{v.ID, Present(v, st), v.Together, v.Merge}
		order = append(order, v.ID)
	}
	var out []Merge
	into := map[string]string{}
	resolve := func(id string) string {
		for {
			if _, ok := live[id]; ok {
				return id
			}
			n, ok := into[id]
			if !ok {
				return ""
			}
			id = n
		}
	}
	for len(live) > 1 {
		var lows []*u
		for _, id := range order {
			if x, ok := live[id]; ok && !x.together && x.size < cfg.TeamMin {
				lows = append(lows, x)
			}
		}
		if len(lows) == 0 {
			break
		}
		sort.SliceStable(lows, func(i, j int) bool { return lows[i].size < lows[j].size })
		x := lows[0]
		var opts []*u
		seen := map[string]bool{x.id: true}
		for _, m := range x.merge {
			if r := resolve(m); r != "" && !seen[r] {
				seen[r] = true
				opts = append(opts, live[r])
			}
		}
		var target *u
		for _, o := range opts {
			if !o.together && o.size < cfg.TeamMin {
				target = o
				break
			}
		}
		if target == nil {
			for _, o := range opts {
				if o.size+x.size <= cfg.TeamMax {
					target = o
					break
				}
			}
		}
		if target == nil && len(opts) > 0 {
			target = opts[0]
		}
		if target == nil {
			for _, id := range order {
				if o, ok := live[id]; ok && o != x && (target == nil || o.size < target.size) {
					target = o
				}
			}
		}
		if target == nil {
			break
		}
		target.size += x.size
		delete(live, x.id)
		into[x.id] = target.id
		out = append(out, Merge{x.id, target.id, target.size})
	}
	return out
}

// PlaceWalkin picks a team for someone who was not on the roster; it mirrors placeWalkin in
// internal/board/engine.mjs. A team with nobody here is chosen only when no team has anyone. Otherwise:
// a short team (one that came together included: staff ask them first), then a team that stays at or
// under teamIdeal, then one that stays at or under teamMax. Within each: teams that came together after
// the others, the walk-in's brief, the team closest to the size being filled, plan order. With
// walkinsToTogether false, a team that came together takes walk-ins only while short. Teams at teamMax
// are skipped; it returns "" when every team is full.
func PlaceWalkin(briefLabel string, views []View, st *State, cfg model.Config) string {
	cfg = cfg.WithDefaults()
	toTogether := cfg.TogetherTakesWalkins()
	best, bestKey := "", [5]int{}
	for i, v := range views {
		p := Present(v, st)
		if p >= cfg.TeamMax {
			continue
		}
		short := p > 0 && p < cfg.TeamMin
		if v.Together && !short && !toTogether && p > 0 {
			continue
		}
		k := [5]int{1, 0, 1, -p, i}
		switch {
		case p == 0:
			k[0], k[3] = 3, len(v.Members)
		case short:
			k[0] = 0
		case p+1 > cfg.TeamIdeal:
			k[0] = 2
		}
		if v.Together {
			k[1] = 1
		}
		if briefLabel != "" && contains(v.Brief, briefLabel) {
			k[2] = 0
		}
		if best == "" || less(k, bestKey) {
			best, bestKey = v.ID, k
		}
	}
	return best
}

func less(a, b [5]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}
