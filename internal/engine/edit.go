package engine

import (
	"fmt"
	"sort"

	"github.com/RKelln/hackdesk/internal/model"
)

// Overrides are lasting changes to the roster facts, applied before planning, so a person or an
// assistant can adjust a plan and plan again and get the same result every time.
type Overrides struct {
	Together [][]string        `json:"together,omitempty"` // groups to keep together (people ids)
	Closed   []string          `json:"closed,omitempty"`   // people whose group stays exactly as it is
	Brief    map[string]string `json:"brief,omitempty"`    // person id -> brief id ("" clears it)
	Role     map[string]string `json:"role,omitempty"`     // person id -> role ("" clears it)
	Apart    [][]string        `json:"apart,omitempty"`    // pairs that asked for each other but should not be together: removes the link
}

// ApplyOverrides returns a changed copy of the roster. Unknown ids are an error, so a typo is not
// silently ignored.
func ApplyOverrides(people []model.Person, ov Overrides) ([]model.Person, error) {
	out := make([]model.Person, len(people))
	idx := map[string]int{}
	for i, p := range people {
		out[i] = p
		out[i].With = append([]string(nil), p.With...)
		idx[p.ID] = i
	}
	need := func(id string) (int, error) {
		i, ok := idx[id]
		if !ok {
			return 0, fmt.Errorf("overrides name %q, who is not on the roster", id)
		}
		return i, nil
	}
	link := func(a, b int) {
		if !has(out[a].With, out[b].ID) {
			out[a].With = append(out[a].With, out[b].ID)
		}
		if !has(out[b].With, out[a].ID) {
			out[b].With = append(out[b].With, out[a].ID)
		}
	}
	for _, g := range ov.Together {
		for _, id := range g {
			if _, err := need(id); err != nil {
				return nil, err
			}
		}
		for i := 1; i < len(g); i++ {
			link(idx[g[0]], idx[g[i]])
		}
	}
	for _, pair := range ov.Apart {
		if len(pair) != 2 {
			return nil, fmt.Errorf("an `apart` entry must be a pair of ids")
		}
		a, err := need(pair[0])
		if err != nil {
			return nil, err
		}
		b, err := need(pair[1])
		if err != nil {
			return nil, err
		}
		out[a].With = without(out[a].With, out[b].ID)
		out[b].With = without(out[b].With, out[a].ID)
	}
	for _, id := range ov.Closed {
		i, err := need(id)
		if err != nil {
			return nil, err
		}
		out[i].Closed = true
	}
	for id, b := range ov.Brief {
		i, err := need(id)
		if err != nil {
			return nil, err
		}
		out[i].Brief = b
	}
	for id, r := range ov.Role {
		i, err := need(id)
		if err != nil {
			return nil, err
		}
		out[i].Role = r
	}
	return out, nil
}

func has(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

func without(xs []string, x string) []string {
	var out []string
	for _, y := range xs {
		if y != x {
			out = append(out, y)
		}
	}
	return out
}

// Report is what Check found. Errors mean the plan cannot be used; warnings are for a person to weigh.
type Report struct {
	Errors   []string `json:"errors"`
	Warnings []string `json:"warnings"`
	// OpenSeats is the total number of seats free across the teams, for walk-ins.
	OpenSeats int `json:"openSeats"`
}

// Check validates teams against the roster and settings.
func Check(people []model.Person, teams []model.Team, cfg model.Config) Report {
	cfg = cfg.WithDefaults()
	var rep Report
	ids := map[string]bool{}
	for _, p := range people {
		ids[p.ID] = true
	}
	where := map[string]string{}
	tids := map[string]bool{}
	for _, t := range teams {
		if tids[t.ID] {
			rep.Errors = append(rep.Errors, fmt.Sprintf("two teams have the id %s", t.ID))
		}
		tids[t.ID] = true
	}
	for _, t := range teams {
		for _, id := range t.Members {
			switch {
			case !ids[id]:
				rep.Errors = append(rep.Errors, fmt.Sprintf("%s names %s, who is not on the roster", t.ID, id))
			case where[id] != "":
				rep.Errors = append(rep.Errors, fmt.Sprintf("%s is on two teams: %s and %s", id, where[id], t.ID))
			default:
				where[id] = t.ID
			}
		}
		for _, m := range t.Merge {
			if !tids[m] {
				rep.Errors = append(rep.Errors, fmt.Sprintf("%s lists %s to merge into, which is not a team", t.ID, m))
			}
		}
	}
	for _, p := range people {
		if where[p.ID] == "" {
			rep.Errors = append(rep.Errors, fmt.Sprintf("%s is on no team", p.ID))
		}
	}
	reserve := cfg.Reserve()
	for _, t := range teams {
		n := len(t.Members)
		switch {
		case n == 0 && t.Existing:
		case n == 0:
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("%s is empty", t.ID))
		case !t.Together && n < cfg.TeamMin:
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("%s starts with %d people, under the minimum of %d", t.ID, n, cfg.TeamMin))
		case n > cfg.TeamMax:
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("%s has %d people, over the maximum of %d", t.ID, n, cfg.TeamMax))
		case !t.Together && reserve > 0 && n > cfg.TeamMax-reserve:
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("%s has %d people, leaving %d seats free for walk-ins (the reserve is %d)", t.ID, n, cfg.TeamMax-n, reserve))
		}
		if open := cfg.TeamMax - n; open > 0 {
			rep.OpenSeats += open
		}
	}
	// people who asked for each other but are on different teams
	pair := map[string]bool{}
	for _, p := range people {
		for _, w := range p.With {
			a, b := p.ID, w
			if a > b {
				a, b = b, a
			}
			k := a + "|" + b
			if where[p.ID] != "" && where[w] != "" && where[p.ID] != where[w] && !pair[k] {
				pair[k] = true
				rep.Warnings = append(rep.Warnings, fmt.Sprintf("%s and %s asked to be together but are on %s and %s", p.ID, w, where[p.ID], where[w]))
			}
		}
	}
	// a closed group's team holds only that group
	closed := map[string]bool{}
	for _, p := range people {
		if p.Closed && len(p.With) > 0 {
			closed[p.ID] = true
		}
	}
	for _, t := range teams {
		if !t.Together {
			for _, id := range t.Members {
				if closed[id] {
					rep.Warnings = append(rep.Warnings, fmt.Sprintf("%s asked to stay with their group but %s is not a closed-group team", id, t.ID))
				}
			}
		}
	}
	sort.Strings(rep.Warnings)
	return rep
}

// Move puts the people in ids on the team `to` (or on a new team with the label newLabel if to is
// ""), takes them off their old teams, drops teams left empty and recomputes merge neighbours.
// Moving someone out of a closed-group team needs force.
func Move(teams []model.Team, ids []string, to, newLabel string, force bool, cfg model.Config) ([]model.Team, error) {
	out := make([]model.Team, len(teams))
	for i, t := range teams {
		out[i] = t
		out[i].Members = append([]string(nil), t.Members...)
	}
	where := map[string]int{}
	for i, t := range out {
		for _, id := range t.Members {
			where[id] = i
		}
	}
	dest := -1
	if to != "" {
		for i, t := range out {
			if t.ID == to {
				dest = i
			}
		}
		if dest < 0 {
			return nil, fmt.Errorf("there is no team %q", to)
		}
		if out[dest].Together && !force {
			return nil, fmt.Errorf("%s is a closed group; adding people to it needs `--force`", to)
		}
	}
	for _, id := range ids {
		i, ok := where[id]
		if !ok {
			return nil, fmt.Errorf("%q is not on any team", id)
		}
		if out[i].Together && !force {
			return nil, fmt.Errorf("%s is on %s, a closed group that asked to stay as it is; moving them needs `--force`", id, out[i].ID)
		}
	}
	if dest < 0 {
		n := 0
		for _, t := range out {
			var k int
			if _, err := fmt.Sscanf(t.ID, "t%d", &k); err == nil && k > n {
				n = k
			}
		}
		l := newLabel
		if l == "" {
			l = fmt.Sprintf("Team %d", n+1)
		}
		out = append(out, model.Team{ID: fmt.Sprintf("t%d", n+1), Label: l})
		dest = len(out) - 1
	}
	moving := map[string]bool{}
	for _, id := range ids {
		moving[id] = true
	}
	for i := range out {
		var keep []string
		for _, id := range out[i].Members {
			if !moving[id] {
				keep = append(keep, id)
			}
		}
		out[i].Members = keep
	}
	out[dest].Members = append(out[dest].Members, ids...)
	var res []model.Team
	for _, t := range out {
		if len(t.Members) > 0 || t.Existing {
			res = append(res, t)
		}
	}
	Neighbours(res, cfg.WithDefaults())
	return res, nil
}
