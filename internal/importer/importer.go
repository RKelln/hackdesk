// Package importer turns a form export (CSV) into a roster. It reads only the columns the import
// config names, so emails, phone numbers, dietary and accessibility answers are never read.
package importer

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"

	"github.com/RKelln/hackdesk/internal/model"
)

// Config says which columns hold what. Only these columns are read.
type Config struct {
	IDPrefix string  `json:"idPrefix,omitempty"` // default "p"
	Name     string  `json:"name"`               // column with the person's name (required)
	Brief    string  `json:"brief,omitempty"`    // column with the theme they chose
	Role     string  `json:"role,omitempty"`     // column with the role they chose (text before ":" is used)
	With     string  `json:"with,omitempty"`     // free text naming the people they want to be with
	Closed   *Closed `json:"closed,omitempty"`   // when the answer in Column contains Contains (any case), they want to stay as they are
}

// Closed marks people who asked to stay as a team.
type Closed struct {
	Column   string `json:"column"`
	Contains string `json:"contains"`
}

// Result is a roster plus plain-language notes for the person running the import.
type Result struct {
	People []model.Person
	Notes  []string
}

var space = regexp.MustCompile(`\s+`)

func norm(s string) string { return strings.ToLower(space.ReplaceAllString(strings.TrimSpace(s), " ")) }

func tidy(s string) string {
	s = space.ReplaceAllString(strings.TrimSpace(s), " ")
	if s == strings.ToUpper(s) || s == strings.ToLower(s) {
		parts := strings.Split(s, " ")
		for i, p := range parts {
			if p != "" {
				parts[i] = strings.ToUpper(p[:1]) + strings.ToLower(p[1:])
			}
		}
		s = strings.Join(parts, " ")
	}
	return s
}

// Import reads a CSV. If the same person (same name, ignoring case and spacing) appears more
// than once, the latest row wins, and the notes say so.
func Import(r io.Reader, ic Config, briefs []model.Brief) (Result, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return Result{}, err
	}
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	cr := csv.NewReader(bytes.NewReader(raw))
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1
	rows, err := cr.ReadAll()
	if err != nil {
		return Result{}, fmt.Errorf("could not read the CSV: %w", err)
	}
	if len(rows) < 2 {
		return Result{}, fmt.Errorf("the CSV has no rows")
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[strings.TrimSpace(h)] = i
	}
	find := func(name string, required bool) (int, error) {
		if name == "" {
			return -1, nil
		}
		i, ok := col[strings.TrimSpace(name)]
		if !ok {
			var hs []string
			for h := range col {
				hs = append(hs, h)
			}
			sort.Strings(hs)
			return -1, fmt.Errorf("no column named %q. The columns are: %s", name, strings.Join(hs, " | "))
		}
		return i, nil
	}
	cName, err := find(ic.Name, true)
	if err != nil || cName < 0 {
		if err == nil {
			err = fmt.Errorf("the import config needs a name column")
		}
		return Result{}, err
	}
	cBrief, err := find(ic.Brief, false)
	if err != nil {
		return Result{}, err
	}
	cRole, err := find(ic.Role, false)
	if err != nil {
		return Result{}, err
	}
	cWith, err := find(ic.With, false)
	if err != nil {
		return Result{}, err
	}
	cClosed := -1
	if ic.Closed != nil {
		if cClosed, err = find(ic.Closed.Column, false); err != nil {
			return Result{}, err
		}
	}
	get := func(row []string, i int) string {
		if i < 0 || i >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[i])
	}

	byLabel := map[string]string{}
	for _, b := range briefs {
		byLabel[norm(b.Label)] = b.ID
	}
	type rec struct {
		name, brief, role, with string
		closed                  bool
	}
	var order []string
	latest := map[string]rec{}
	dupes := 0
	var notes []string
	unknown := map[string]int{}
	for _, row := range rows[1:] {
		name := tidy(get(row, cName))
		if name == "" {
			continue
		}
		k := norm(name)
		if _, ok := latest[k]; ok {
			dupes++
		} else {
			order = append(order, k)
		}
		rc := rec{name: name, with: get(row, cWith)}
		if b := get(row, cBrief); b != "" {
			if id, ok := byLabel[norm(b)]; ok {
				rc.brief = id
			} else {
				unknown[b]++
			}
		}
		if ro := get(row, cRole); ro != "" {
			ro = strings.TrimSpace(strings.SplitN(ro, ":", 2)[0])
			if !strings.EqualFold(ro, "not sure") {
				rc.role = ro
			}
		}
		if ic.Closed != nil && cClosed >= 0 && strings.Contains(strings.ToLower(get(row, cClosed)), strings.ToLower(ic.Closed.Contains)) {
			rc.closed = true
		}
		latest[k] = rc
	}
	if dupes > 0 {
		notes = append(notes, fmt.Sprintf("%d form rows were a second or later registration by the same name; the latest answers are used.", dupes))
	}
	for b, n := range unknown {
		notes = append(notes, fmt.Sprintf("%d people chose %q, which matches no brief label in the config, so they have no brief.", n, b))
	}
	prefix := ic.IDPrefix
	if prefix == "" {
		prefix = "p"
	}
	var res Result
	idOf := map[string]string{}
	for i, k := range order {
		idOf[k] = fmt.Sprintf("%s%d", prefix, i+1)
	}
	for _, k := range order {
		rc := latest[k]
		p := model.Person{ID: idOf[k], Name: rc.name, Brief: rc.brief, Role: rc.role, Closed: rc.closed}
		for _, part := range splitNames(rc.with) {
			if id, why := match(part, order, idOf); id != "" {
				if id != p.ID {
					p.With = append(p.With, id)
				}
			} else {
				notes = append(notes, fmt.Sprintf("%s (%s) named %q: %s", p.Name, p.ID, part, why))
			}
		}
		res.People = append(res.People, p)
	}
	// Asked-for links go both ways, so a group is one group however it was named.
	byID := map[string]*model.Person{}
	for i := range res.People {
		byID[res.People[i].ID] = &res.People[i]
	}
	for _, p := range res.People {
		for _, w := range p.With {
			q := byID[w]
			if !has(q.With, p.ID) {
				q.With = append(q.With, p.ID)
			}
		}
	}
	res.Notes = notes
	return res, nil
}

func has(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

var splitter = regexp.MustCompile(`[\n\r;,]+|\band\b|&`)

func splitNames(s string) []string {
	var out []string
	for _, p := range splitter.Split(s, -1) {
		p = strings.TrimSpace(p)
		if p == "" || strings.EqualFold(p, "n/a") || strings.EqualFold(p, "none") || strings.EqualFold(p, "na") {
			continue
		}
		out = append(out, p)
	}
	return out
}

// match finds the one registrant a typed name means: the same name, or a name whose words all
// appear in the typed one ("Tim Bowen Nie" for "Tim Nie"), as long as only one person fits and at
// least two words agree. Anything else is reported for a person to fix.
func match(typed string, order []string, idOf map[string]string) (id, why string) {
	n := norm(typed)
	if id, ok := idOf[n]; ok {
		return id, ""
	}
	words := strings.Fields(strings.Map(func(r rune) rune {
		if r == '.' || r == '\'' {
			return -1
		}
		return r
	}, n))
	var hits []string
	for _, k := range order {
		kw := strings.Fields(strings.Map(func(r rune) rune {
			if r == '.' || r == '\'' {
				return -1
			}
			return r
		}, k))
		if len(kw) >= 2 && subset(kw, words) {
			hits = append(hits, k)
		}
	}
	if len(hits) == 1 {
		return idOf[hits[0]], ""
	}
	if len(hits) > 1 {
		return "", "fits more than one registrant; set `with` by hand"
	}
	return "", "matches nobody registered (a different spelling, or not registered); set `with` by hand if they are"
}

func subset(a, b []string) bool {
	for _, x := range a {
		if !has(b, x) {
			return false
		}
	}
	return true
}
