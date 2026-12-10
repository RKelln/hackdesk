// Package importer turns a form export into a roster. It reads only the columns the import config
// names, so emails, phone numbers, dietary and accessibility answers are never read.
//
// Accepted inputs: delimited text (comma, tab, semicolon or pipe, found from the header line) and a
// JSON array of objects. A column is named by its exact header, the same in any case, or by position
// ("#3"). Excel files: save as CSV first.
package importer

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/RKelln/hackdesk/internal/model"
)

// Cols is one column name or several (a JSON string or an array of strings).
type Cols []string

// UnmarshalJSON accepts "Name" or ["First name", "Last name"].
func (c *Cols) UnmarshalJSON(b []byte) error {
	var one string
	if err := json.Unmarshal(b, &one); err == nil {
		if one == "" {
			*c = nil
		} else {
			*c = Cols{one}
		}
		return nil
	}
	var many []string
	if err := json.Unmarshal(b, &many); err != nil {
		return fmt.Errorf("a column must be a name or a list of names")
	}
	*c = many
	return nil
}

// Config says which columns hold what. Only these columns are read.
type Config struct {
	IDPrefix string `json:"idPrefix,omitempty"` // default "p"
	Name     Cols   `json:"name"`               // required; several columns are joined with a space ("First", "Last")
	Brief    string `json:"brief,omitempty"`    // the theme they chose
	Role     string `json:"role,omitempty"`     // the role they chose
	// RoleDelimiter: only the text before it is the role ("Builder: makes it" -> "Builder"). Default ":".
	// Set to "none" to keep the whole answer.
	RoleDelimiter string `json:"roleDelimiter,omitempty"`
	// NoRole lists answers that mean no role (any case). Default: not sure, no preference, none, n/a.
	NoRole []string `json:"noRole,omitempty"`
	With   Cols     `json:"with,omitempty"` // free text naming the people they want to be with
	Closed *Closed  `json:"closed,omitempty"`
	// Duplicates says what to do when two rows have the same name:
	//   "error" (default): stop and list them, so nobody is merged or lost by a guess. Make the names
	//       different in the export (add a number or a detail), or choose one of the next two.
	//   "latest": it is one person who registered twice; the latest answers win.
	//   "separate": they are different people; each gets a suffix, "Ann Lee (2)", or the value of the
	//       Disambiguate column in brackets when there is one.
	Duplicates string `json:"duplicates,omitempty"`
	// Disambiguate is a column whose value tells same-named people apart (a team, a neighbourhood).
	// Do not use an email address: it would put one on the roster.
	Disambiguate string `json:"disambiguate,omitempty"`
}

// Closed marks people who asked to stay as a team: the answer in Column contains Contains (any case),
// or equals Equals.
type Closed struct {
	Column   string `json:"column"`
	Contains string `json:"contains,omitempty"`
	Equals   string `json:"equals,omitempty"`
}

// Result is a roster plus plain-language notes for the person running the import.
type Result struct {
	People []model.Person
	Briefs []model.Brief // set only when the config had none: the distinct themes found
	Notes  []string
}

var space = regexp.MustCompile(`\s+`)

func norm(s string) string { return strings.ToLower(space.ReplaceAllString(strings.TrimSpace(s), " ")) }

func tidy(s string) string {
	s = space.ReplaceAllString(strings.TrimSpace(s), " ")
	if s == strings.ToUpper(s) || s == strings.ToLower(s) {
		parts := strings.Split(s, " ")
		for i, p := range parts {
			if r := []rune(p); len(r) > 0 {
				parts[i] = strings.ToUpper(string(r[0])) + strings.ToLower(string(r[1:]))
			}
		}
		s = strings.Join(parts, " ")
	}
	return s
}

// table is a header and rows.
type table struct {
	header []string
	rows   [][]string
}

// readTable reads delimited text or a JSON array of objects.
func readTable(raw []byte) (*table, error) {
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	trim := bytes.TrimSpace(raw)
	if len(trim) == 0 {
		return nil, fmt.Errorf("the file is empty")
	}
	if trim[0] == '[' {
		var objs []map[string]any
		dec := json.NewDecoder(bytes.NewReader(trim))
		dec.UseNumber()
		if err := dec.Decode(&objs); err != nil {
			return nil, fmt.Errorf("the file looks like JSON but is not an array of objects: %w", err)
		}
		t := &table{}
		idx := map[string]int{}
		for _, o := range objs {
			keys := make([]string, 0, len(o))
			for k := range o {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				if _, ok := idx[k]; !ok {
					idx[k] = len(t.header)
					t.header = append(t.header, k)
				}
			}
		}
		for _, o := range objs {
			row := make([]string, len(t.header))
			for k, v := range o {
				row[idx[k]] = jsonString(v)
			}
			t.rows = append(t.rows, row)
		}
		if len(t.rows) == 0 {
			return nil, fmt.Errorf("the JSON array is empty")
		}
		return t, nil
	}
	if len(raw) >= 2 && (raw[0] == 0xff && raw[1] == 0xfe || raw[0] == 0xfe && raw[1] == 0xff) {
		return nil, fmt.Errorf("the file is UTF-16 (Excel's \"Unicode text\"). Save it again as CSV UTF-8")
	}
	// The delimiter is the one under which the most rows have as many fields as the header, then the
	// one that splits the header into the most fields. Quotes are read properly.
	comma, bestRows, bestFields := ',', -1, 0
	for _, d := range []rune{',', '\t', ';', '|'} {
		hr := csv.NewReader(bytes.NewReader(raw))
		hr.Comma, hr.LazyQuotes, hr.FieldsPerRecord = d, true, -1
		recs, _ := hr.ReadAll()
		if len(recs) == 0 || len(recs[0]) < 2 {
			continue
		}
		rows := 0
		for _, r := range recs[1:] {
			if len(r) == len(recs[0]) {
				rows++
			}
		}
		if rows > bestRows || rows == bestRows && len(recs[0]) > bestFields {
			comma, bestRows, bestFields = d, rows, len(recs[0])
		}
	}
	cr := csv.NewReader(bytes.NewReader(raw))
	cr.Comma = comma
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("could not read the file as delimited text: %w", err)
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("the file has a header and no rows")
	}
	return &table{header: rows[0], rows: rows[1:]}, nil
}

func jsonString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case []any:
		var parts []string
		for _, e := range x {
			parts = append(parts, jsonString(e))
		}
		return strings.Join(parts, "; ")
	case json.Number:
		return x.String()
	case bool:
		return strconv.FormatBool(x)
	default:
		return ""
	}
}

// col finds a column by exact header, the same in any case, or position ("#3").
func (t *table) col(name string) (int, error) {
	n := strings.TrimSpace(name)
	for i, h := range t.header {
		if strings.TrimSpace(h) == n {
			return i, nil
		}
	}
	for i, h := range t.header {
		if strings.EqualFold(strings.TrimSpace(h), n) {
			return i, nil
		}
	}
	if strings.HasPrefix(n, "#") {
		if k, err := strconv.Atoi(n[1:]); err == nil && k >= 1 && k <= len(t.header) {
			return k - 1, nil
		}
	}
	return -1, fmt.Errorf("no column named %q. The columns are: %s", name, strings.Join(t.header, " | "))
}

func (t *table) cols(names []string) ([]int, error) {
	var out []int
	for _, n := range names {
		i, err := t.col(n)
		if err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, nil
}

func cell(row []string, i int) string {
	if i < 0 || i >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[i])
}

// Import reads a form export. If the same person (same name, ignoring case and spacing) appears
// more than once, the latest row wins, and the notes say so.
func Import(r io.Reader, ic Config, briefs []model.Brief) (Result, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return Result{}, err
	}
	t, err := readTable(raw)
	if err != nil {
		return Result{}, err
	}
	if len(ic.Name) == 0 {
		return Result{}, fmt.Errorf("the import config needs a name column")
	}
	cName, err := t.cols(ic.Name)
	if err != nil {
		return Result{}, err
	}
	cWith, err := t.cols(ic.With)
	if err != nil {
		return Result{}, err
	}
	one := func(name string) (int, error) {
		if name == "" {
			return -1, nil
		}
		return t.col(name)
	}
	cBrief, err := one(ic.Brief)
	if err != nil {
		return Result{}, err
	}
	cRole, err := one(ic.Role)
	if err != nil {
		return Result{}, err
	}
	cClosed := -1
	if ic.Closed != nil {
		if cClosed, err = one(ic.Closed.Column); err != nil {
			return Result{}, err
		}
	}

	var notes []string
	derived := false
	if len(briefs) == 0 && cBrief >= 0 {
		seen := map[string]bool{}
		for _, row := range t.rows {
			v := cell(row, cBrief)
			if v != "" && !seen[norm(v)] {
				seen[norm(v)] = true
				briefs = append(briefs, model.Brief{ID: fmt.Sprintf("b%d", len(briefs)+1), Label: v})
			}
		}
		derived = true
		notes = append(notes, fmt.Sprintf("The config had no briefs, so %d were made from the answers in the theme column. Edit their labels and add `near` lists if you like.", len(briefs)))
	}
	byLabel := map[string]string{}
	for _, b := range briefs {
		byLabel[norm(b.Label)] = b.ID
		byLabel[norm(b.ID)] = b.ID
		for _, a := range b.Aliases {
			byLabel[norm(a)] = b.ID
		}
	}
	noRole := map[string]bool{}
	nr := ic.NoRole
	if nr == nil {
		nr = []string{"not sure", "no preference", "none", "n/a"}
	}
	for _, x := range nr {
		noRole[norm(x)] = true
	}
	delim := ic.RoleDelimiter
	if delim == "" {
		delim = ":"
	}

	cDis, err := one(ic.Disambiguate)
	if err != nil {
		return Result{}, err
	}
	mode := ic.Duplicates
	switch mode {
	case "", "error", "latest", "separate":
	default:
		return Result{}, fmt.Errorf(`"duplicates" must be "error", "latest" or "separate" (got %q)`, mode)
	}
	type rec struct {
		name, base, dis, brief, role string
		with                         []string
		closed                       bool
	}
	var order []string
	latest := map[string]rec{}
	seenName := map[string]int{}
	dupNames := map[string]bool{}
	var dupList []string
	dupes, multi := 0, 0
	unknown := map[string]int{}
	for _, row := range t.rows {
		var parts []string
		for _, c := range cName {
			if v := cell(row, c); v != "" {
				parts = append(parts, v)
			}
		}
		name := tidy(strings.Join(parts, " "))
		if name == "" {
			continue
		}
		k := norm(name)
		base := k
		seenName[base]++
		switch {
		case mode == "separate":
			k = fmt.Sprintf("%s#%d", base, seenName[base])
			order = append(order, k)
		case seenName[base] > 1 && (mode == "" || mode == "error"):
			if !dupNames[base] {
				dupNames[base] = true
				dupList = append(dupList, name)
			}
			continue
		case seenName[base] > 1: // latest
			dupes++
		default:
			order = append(order, k)
		}
		rc := rec{name: name, base: base, dis: cell(row, cDis)}
		for _, c := range cWith {
			rc.with = append(rc.with, cell(row, c))
		}
		if b := cell(row, cBrief); b != "" {
			// a multi-select answer ("A; B") takes the first part that matches a brief
			cands := []string{b}
			if _, whole := byLabel[norm(b)]; !whole && strings.ContainsAny(b, ";|\n,") {
				cands = strings.FieldsFunc(b, func(r rune) bool { return r == ';' || r == '|' || r == '\n' || r == ',' })
				multi++
			}
			for _, c := range cands {
				if id, ok := byLabel[norm(c)]; ok {
					rc.brief = id
					break
				}
			}
			if rc.brief == "" {
				unknown[b]++
			}
		}
		if ro := cell(row, cRole); ro != "" {
			if delim != "none" {
				ro = strings.SplitN(ro, delim, 2)[0]
			}
			ro = strings.TrimSpace(ro)
			if !noRole[norm(ro)] {
				rc.role = ro
			}
		}
		if ic.Closed != nil && cClosed >= 0 {
			v := strings.ToLower(cell(row, cClosed))
			if (ic.Closed.Contains != "" && strings.Contains(v, strings.ToLower(ic.Closed.Contains))) ||
				(ic.Closed.Equals != "" && v == strings.ToLower(ic.Closed.Equals)) {
				rc.closed = true
			}
		}
		latest[k] = rc
	}
	if len(dupList) > 0 {
		sort.Strings(dupList)
		return Result{}, fmt.Errorf("these names are on more than one row, and a name must be one person: %s.\nFix the names in the export (add a number or a detail so each is different), or set \"duplicates\" in the import config to \"latest\" (the same person registered twice; the latest answers win) or \"separate\" (different people; they are told apart by (2), (3), or by the \"disambiguate\" column)", strings.Join(dupList, ", "))
	}
	if dupes > 0 {
		notes = append(notes, fmt.Sprintf("%d rows were a second or later registration by the same name; the latest answers are used.", dupes))
	}
	if mode == "separate" {
		groups := map[string][]string{}
		for _, k := range order {
			groups[latest[k].base] = append(groups[latest[k].base], k)
		}
		var names []string
		for base, ks := range groups {
			if len(ks) < 2 {
				continue
			}
			names = append(names, latest[ks[0]].name)
			distinct := map[string]bool{}
			for _, k := range ks {
				distinct[norm(latest[k].dis)] = true
			}
			useCol := len(distinct) == len(ks) && !distinct[""]
			for i, k := range ks {
				r := latest[k]
				switch {
				case useCol:
					r.name = fmt.Sprintf("%s (%s)", r.name, r.dis)
				case i > 0:
					r.name = fmt.Sprintf("%s (%d)", r.name, i+1)
				}
				latest[k] = r
			}
			_ = base
		}
		sort.Strings(names)
		if len(names) > 0 {
			notes = append(notes, fmt.Sprintf("%d names are shared by more than one person and were told apart: %s. Check who is who before teams go out; a teammate typed with a shared name cannot be matched.", len(names), strings.Join(names, ", ")))
		}
	}
	if multi > 0 {
		notes = append(notes, fmt.Sprintf("%d people gave more than one theme; the first one that matches a brief is used.", multi))
	}
	var us []string
	for b := range unknown {
		us = append(us, b)
	}
	sort.Strings(us)
	for _, b := range us {
		notes = append(notes, fmt.Sprintf("%d people chose %q, which matches no brief label, id or alias in the config, so they have no brief.", unknown[b], b))
	}
	prefix := ic.IDPrefix
	if prefix == "" {
		prefix = "p"
	}
	var res Result
	if derived {
		res.Briefs = briefs
	}
	idOf := map[string]string{}
	ix := &index{byDisplay: map[string]string{}, byBase: map[string][]string{}, baseWords: map[string][]string{}, display: map[string]string{}}
	for i, k := range order {
		id := fmt.Sprintf("%s%d", prefix, i+1)
		idOf[k] = id
		r := latest[k]
		ix.byDisplay[norm(r.name)] = id
		ix.byBase[r.base] = append(ix.byBase[r.base], id)
		ix.baseWords[id] = words(r.base)
		ix.display[id] = r.name
		ix.ids = append(ix.ids, id)
	}
	for _, k := range order {
		rc := latest[k]
		p := model.Person{ID: idOf[k], Name: rc.name, Brief: rc.brief, Role: rc.role, Closed: rc.closed}
		for _, text := range rc.with {
			for _, part := range splitNames(text) {
				if id, why := ix.match(part); id != "" {
					if id != p.ID && !has(p.With, id) {
						p.With = append(p.With, id)
					}
				} else {
					notes = append(notes, fmt.Sprintf("%s (%s) named %q: %s", p.Name, p.ID, part, why))
				}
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
			if q := byID[w]; !has(q.With, p.ID) {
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
		switch strings.ToLower(p) {
		case "", "n/a", "none", "na", "no", "nil", "-":
			continue
		}
		out = append(out, p)
	}
	return out
}

func words(s string) []string {
	return strings.Fields(strings.Map(func(r rune) rune {
		if r == '.' || r == '\'' {
			return -1
		}
		return r
	}, s))
}

type index struct {
	ids       []string
	byDisplay map[string]string   // the name as listed (with any suffix) -> id
	byBase    map[string][]string // the name as registered -> ids (more than one when shared)
	baseWords map[string][]string
	display   map[string]string
}

// match finds the one registrant a typed name means: the same name, or a name whose words all appear
// in the typed one ("Tim Bowen Nie" for "Tim Nie"), as long as only one person fits and at least two
// words agree. A name that more than one person has is never guessed. Anything else is reported for a
// person to fix.
func (ix *index) match(typed string) (id, why string) {
	n := norm(typed)
	if l := ix.byBase[n]; len(l) > 1 {
		return "", fmt.Sprintf("%d people have that name; type it as listed (for example %q), or set `with` by hand", len(l), ix.display[l[1]])
	}
	if id, ok := ix.byDisplay[n]; ok {
		return id, ""
	}
	if l := ix.byBase[n]; len(l) == 1 {
		return l[0], ""
	}
	tw := words(n)
	var hits []string
	for _, id := range ix.ids {
		kw := ix.baseWords[id]
		if len(kw) >= 2 && subset(kw, tw) {
			hits = append(hits, id)
		}
	}
	if len(hits) == 1 {
		return hits[0], ""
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
