// Package engine holds hackdesk's placement rules. Pure functions: no I/O, no network, no model
// calls. The same input always gives the same teams, and every choice can be explained.
package engine

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/RKelln/hackdesk/internal/model"
)

// Result is a planned set of teams and plain-language notes on what the planner did.
type Result struct {
	Teams []model.Team `json:"teams"`
	Notes []string     `json:"notes,omitempty"`
}

type unit struct {
	ids    []string
	brief  string
	closed bool
	roles  []string
}

type pool struct {
	briefs []string
	units  []*unit
	n      int
}

func (p *pool) add(u *unit) { p.units = append(p.units, u); p.n += len(u.ids) }

// Validate checks the config and the roster, and says what is wrong in plain words.
func Validate(people []model.Person, cfg model.Config) error {
	cfg = cfg.WithDefaults()
	if cfg.TeamMin < 1 || cfg.TeamMin > cfg.TeamIdeal || cfg.TeamIdeal > cfg.TeamMax {
		return fmt.Errorf("team sizes must satisfy 1 <= teamMin <= teamIdeal <= teamMax (got %d, %d, %d)", cfg.TeamMin, cfg.TeamIdeal, cfg.TeamMax)
	}
	briefs := map[string]bool{}
	for _, b := range cfg.Briefs {
		if b.ID == "" || briefs[b.ID] {
			return fmt.Errorf("brief ids must be present and different (%q)", b.ID)
		}
		briefs[b.ID] = true
	}
	for _, b := range cfg.Briefs {
		for _, n := range b.Near {
			if !briefs[n] || n == b.ID {
				return fmt.Errorf("brief %q lists %q as near, which is not another brief", b.ID, n)
			}
		}
	}
	ids := map[string]bool{}
	for _, p := range people {
		if p.ID == "" || ids[p.ID] {
			return fmt.Errorf("person ids must be present and different (%q)", p.ID)
		}
		ids[p.ID] = true
	}
	for _, p := range people {
		if p.Brief != "" && !briefs[p.Brief] {
			return fmt.Errorf("person %s chose brief %q, which is not in the config", p.ID, p.Brief)
		}
		for _, w := range p.With {
			if !ids[w] {
				return fmt.Errorf("person %s asks to be with %q, who is not on the roster", p.ID, w)
			}
		}
	}
	return nil
}

// Plan forms teams. Rules: people who asked to be together stay together; a closed group is its
// own team, never split and never mixed; people with the same brief fill teams of about
// teamIdeal; a brief too small for a team folds, whole, into the nearest brief; people with no
// brief fill the smallest teams; roles are spread where they can be.
func Plan(people []model.Person, cfg model.Config) (Result, error) {
	if err := Validate(people, cfg); err != nil {
		return Result{}, err
	}
	cfg = cfg.WithDefaults()
	var res Result
	units := components(people, cfg)
	label := map[string]string{}
	rank := map[string]int{}
	for i, b := range cfg.Briefs {
		label[b.ID] = b.Label
		rank[b.ID] = i
	}

	var closed, fillers []*unit
	byBrief := map[string]*pool{}
	for _, u := range units {
		switch {
		case u.closed:
			closed = append(closed, u)
		case u.brief == "":
			fillers = append(fillers, u)
		default:
			p := byBrief[u.brief]
			if p == nil {
				p = &pool{briefs: []string{u.brief}}
				byBrief[u.brief] = p
			}
			p.add(u)
		}
	}
	var pools []*pool
	for _, b := range cfg.Briefs {
		if p := byBrief[b.ID]; p != nil {
			pools = append(pools, p)
		}
	}

	// Fold thin pools, smallest first, into the nearest brief that has people.
	for len(pools) > 1 {
		sort.SliceStable(pools, func(i, j int) bool { return pools[i].n < pools[j].n })
		t := pools[0]
		if t.n >= cfg.TeamMin {
			break
		}
		dest := -1
	search:
		for _, b := range t.briefs {
			for _, near := range nearOf(cfg, b) {
				for i := 1; i < len(pools); i++ {
					for _, pb := range pools[i].briefs {
						if pb == near {
							dest = i
							break search
						}
					}
				}
			}
		}
		if dest < 0 {
			dest = 1 // no near brief has people: join the next smallest
		}
		d := pools[dest]
		res.Notes = append(res.Notes, fmt.Sprintf("%s has %d people, under the minimum of %d, so it joins %s.", joinLabels(t.briefs, label), t.n, cfg.TeamMin, joinLabels(d.briefs, label)))
		for _, u := range t.units {
			d.add(u)
		}
		d.briefs = append(d.briefs, t.briefs...)
		pools = pools[1:]
	}
	sort.SliceStable(pools, func(i, j int) bool { return firstRank(pools[i], rank) < firstRank(pools[j], rank) })

	var teams []*built
	n := 0
	for pi, p := range pools {
		k := teamCount(p.n, cfg)
		bs := make([]*built, k)
		for i := range bs {
			n++
			bs[i] = &built{team: model.Team{ID: fmt.Sprintf("t%d", n), Label: fmt.Sprintf("Team %d", n), Brief: joinLabels(p.briefs, label)}, pool: pi, role: map[string]int{}}
		}
		us := append([]*unit(nil), p.units...)
		sort.SliceStable(us, func(i, j int) bool { return len(us[i].ids) > len(us[j].ids) })
		for _, u := range us {
			put(bs, u, cfg)
		}
		teams = append(teams, bs...)
	}
	// Fillers (no brief) go to the smallest regular teams.
	if len(fillers) > 0 {
		if len(teams) == 0 {
			var all []*unit
			all = append(all, fillers...)
			k := teamCount(countIDs(all), cfg)
			bs := make([]*built, k)
			for i := range bs {
				n++
				bs[i] = &built{team: model.Team{ID: fmt.Sprintf("t%d", n), Label: fmt.Sprintf("Team %d", n), Brief: "Open"}, pool: 0, role: map[string]int{}}
			}
			for _, u := range all {
				put(bs, u, cfg)
			}
			teams = append(teams, bs...)
			res.Notes = append(res.Notes, "Nobody chose a brief, so teams were made from the order people registered.")
		} else {
			for _, u := range fillers {
				put(teams, u, cfg)
			}
			res.Notes = append(res.Notes, fmt.Sprintf("%d people chose no brief and fill the smallest teams.", countIDs(fillers)))
		}
	}
	for _, t := range teams {
		if t.sz > cfg.TeamMax {
			res.Notes = append(res.Notes, fmt.Sprintf("%s has %d people, over the maximum of %d, because no team had room for the last group placed.", t.team.Label, t.sz, cfg.TeamMax))
		}
	}
	// Closed groups: their own teams, any size.
	for _, u := range closed {
		n++
		b := &built{team: model.Team{ID: fmt.Sprintf("t%d", n), Label: fmt.Sprintf("Team %d", n), Brief: label[u.brief], Together: true}, pool: -1, role: map[string]int{}}
		b.team.Members = append(b.team.Members, u.ids...)
		b.sz = len(u.ids)
		teams = append(teams, b)
		res.Notes = append(res.Notes, fmt.Sprintf("A group of %d asked to stay as they are: %s stays whole, at any size.", len(u.ids), b.team.Label))
	}
	for _, t := range teams {
		if len(t.team.Members) == 0 { // a pool of big groups can leave a team unused
			continue
		}
		res.Teams = append(res.Teams, t.team)
	}
	res.Notes = renumber(res.Teams, res.Notes)
	Neighbours(res.Teams, cfg)
	return res, nil
}

type built struct {
	team model.Team
	pool int // index in pools, -1 for a closed group
	sz   int
	role map[string]int
}

// put adds a unit to the team where it fits best: the smallest, with the fewest repeats of its
// roles, and never over teamMax unless every team would be.
func put(bs []*built, u *unit, cfg model.Config) {
	best, bestCost := -1, 0
	for i, t := range bs {
		if t.team.Together {
			continue
		}
		cost := t.sz * 10
		switch {
		case t.sz+len(u.ids) > cfg.TeamMax:
			cost += 1000
		case t.sz+len(u.ids) > cfg.TeamMax-cfg.Reserve():
			cost += 40 // keeps a seat free for a walk-in where there is a choice
		}
		for _, r := range u.roles {
			cost += t.role[r] * 3
		}
		if best < 0 || cost < bestCost {
			best, bestCost = i, cost
		}
	}
	if best < 0 {
		return
	}
	t := bs[best]
	t.team.Members = append(t.team.Members, u.ids...)
	t.sz += len(u.ids)
	for _, r := range u.roles {
		t.role[r]++
	}
}

// components groups people who asked for each other (in either direction) into units.
func components(people []model.Person, cfg model.Config) []*unit {
	idx := map[string]int{}
	for i, p := range people {
		idx[p.ID] = i
	}
	parent := make([]int, len(people))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	for i, p := range people {
		for _, w := range p.With {
			a, b := find(i), find(idx[w])
			if a != b {
				if a < b {
					parent[b] = a
				} else {
					parent[a] = b
				}
			}
		}
	}
	rank := map[string]int{}
	for i, b := range cfg.Briefs {
		rank[b.ID] = i
	}
	var order []int
	groups := map[int][]int{}
	for i := range people {
		r := find(i)
		if _, ok := groups[r]; !ok {
			order = append(order, r)
		}
		groups[r] = append(groups[r], i)
	}
	var out []*unit
	for _, r := range order {
		u := &unit{}
		count := map[string]int{}
		for _, i := range groups[r] {
			p := people[i]
			u.ids = append(u.ids, p.ID)
			if p.Role != "" {
				u.roles = append(u.roles, p.Role)
			}
			if p.Brief != "" {
				count[p.Brief]++
			}
			if p.Closed {
				u.closed = true
			}
		}
		if len(u.ids) == 1 {
			u.closed = false
		}
		for b, c := range count {
			if u.brief == "" || c > count[u.brief] || (c == count[u.brief] && rank[b] < rank[u.brief]) {
				u.brief = b
			}
		}
		out = append(out, u)
	}
	return out
}

func nearOf(cfg model.Config, id string) []string {
	for _, b := range cfg.Briefs {
		if b.ID == id {
			return b.Near
		}
	}
	return nil
}

func nearRank(cfg model.Config, from, to []string) int {
	best := 99
	for _, f := range from {
		for i, n := range nearOf(cfg, f) {
			for _, t := range to {
				if t == n && i < best {
					best = i
				}
			}
		}
	}
	return best
}

func joinLabels(ids []string, label map[string]string) string {
	var out []string
	seen := map[string]bool{}
	for _, id := range ids {
		if l := label[id]; l != "" && !seen[l] {
			seen[l] = true
			out = append(out, l)
		}
	}
	return strings.Join(out, " / ")
}

func firstRank(p *pool, rank map[string]int) int {
	best := 1 << 30
	for _, b := range p.briefs {
		if r := rank[b]; r < best {
			best = r
		}
	}
	return best
}

// teamCount is how many teams a pool of n people makes: about n/ideal, every team within
// [min, max] when that is possible, and (when there is room to) planned at most max minus the
// walk-in reserve so each team can take a walk-in. When no split fits (7 people, sizes 4 to 6),
// fewer and bigger teams win: a team over the maximum is better than one under the minimum.
func teamCount(n int, cfg model.Config) int {
	hi := n / cfg.TeamMin
	if hi < 1 {
		return 1
	}
	loMax := (n + cfg.TeamMax - 1) / cfg.TeamMax
	if loMax > hi {
		return hi
	}
	cap := cfg.TeamMax - cfg.Reserve()
	lo := (n + cap - 1) / cap
	if lo > hi {
		lo = hi
	}
	k := (n + cfg.TeamIdeal/2) / cfg.TeamIdeal
	if k < lo {
		k = lo
	}
	if k > hi {
		k = hi
	}
	return k
}

func countIDs(us []*unit) int {
	n := 0
	for _, u := range us {
		n += len(u.ids)
	}
	return n
}

func indexOf(ts []*built, t *built) int {
	for i := range ts {
		if ts[i] == t {
			return i
		}
	}
	return -1
}

// Neighbours sets each team's Merge list: where it should go if it turns out short. Same brief
// first, then nearer briefs, then the rest, the smallest first. A closed group goes to other closed
// groups first. It uses the planned sizes, so call it again after teams are changed.
func Neighbours(teams []model.Team, cfg model.Config) {
	labelID := map[string]string{}
	for _, b := range cfg.Briefs {
		labelID[b.Label] = b.ID
	}
	idsOf := func(brief string) []string {
		var out []string
		for _, l := range strings.Split(brief, " / ") {
			if id := labelID[l]; id != "" {
				out = append(out, id)
			}
		}
		return out
	}
	for i := range teams {
		t := &teams[i]
		type cand struct {
			id   string
			keys [4]int
		}
		var cs []cand
		for j, o := range teams {
			if j == i {
				continue
			}
			var k [4]int
			switch {
			case t.Together:
				if !o.Together {
					k[0] = 1
				}
			case o.Together:
				k[0] = 2
			case o.Brief == t.Brief:
				k[0] = 0
			default:
				k[0] = 1
				k[1] = nearRank(cfg, idsOf(t.Brief), idsOf(o.Brief))
			}
			k[2] = len(o.Members)
			k[3] = j
			cs = append(cs, cand{o.ID, k})
		}
		sort.SliceStable(cs, func(a, b int) bool {
			for x := 0; x < 4; x++ {
				if cs[a].keys[x] != cs[b].keys[x] {
					return cs[a].keys[x] < cs[b].keys[x]
				}
			}
			return false
		})
		t.Merge = t.Merge[:0]
		for _, c := range cs {
			t.Merge = append(t.Merge, c.id)
		}
	}
}

// renumber gives the planned teams ids t1, t2, ... and labels "Team 1", "Team 2", ... in order after
// empty ones were dropped, and rewrites the team numbers in the notes to match. Every team has a
// number, because people are told a number and tables carry one.
func renumber(ts []model.Team, notes []string) []string {
	m := map[string]string{}
	for i := range ts {
		old := ts[i].Label
		ts[i].ID = fmt.Sprintf("t%d", i+1)
		ts[i].Label = fmt.Sprintf("Team %d", i+1)
		m[old] = ts[i].Label
	}
	re := regexp.MustCompile(`Team \d+`)
	out := make([]string, len(notes))
	for i, n := range notes {
		out[i] = re.ReplaceAllStringFunc(n, func(x string) string {
			if v, ok := m[x]; ok {
				return v
			}
			return x
		})
	}
	return out
}
