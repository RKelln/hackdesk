// Package names matches names the way a person would: ignoring capitals, accents, spaces, hyphens,
// apostrophes, dots and other punctuation, and word order. "Zoë O'Brien-Lee", "zoe obrien lee" and
// "Lee, Zoe O'Brien" are the same name. It never guesses between two different people: when more than
// one fits, it says so.
package names

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
)

var extra = map[rune]string{'ß': "ss", 'æ': "ae", 'œ': "oe", 'ø': "o", 'ł': "l", 'đ': "d", 'ð': "d", 'þ': "th", 'ı': "i", 'ħ': "h", 'ŧ': "t"}

// Words folds s to lower case ASCII where it can (accents removed, other scripts kept as they are, with
// their marks removed) and splits it into words at anything that is not a letter or a digit.
func Words(s string) []string {
	var sb strings.Builder
	for _, r := range s {
		r = unicode.ToLower(r)
		switch {
		case unicode.Is(unicode.Mn, r) || r == '​' || r == '‍' || r == '­': // combining marks, zero-width, soft hyphen
			continue
		}
		if a, ok := accents[r]; ok {
			sb.WriteString(a)
		} else if a, ok := extra[r]; ok {
			sb.WriteString(a)
		} else if r == '\'' || r == '’' || r == '‘' || r == '`' || r == '´' { // O'Brien is one word
			continue
		} else if unicode.IsLetter(r) || unicode.IsDigit(r) {
			sb.WriteRune(r)
		} else {
			sb.WriteByte(' ')
		}
	}
	return strings.Fields(sb.String())
}

// Key is the words joined with nothing between them: "Jean-Luc", "Jean Luc" and "JeanLuc" agree.
func Key(s string) string { return strings.Join(Words(s), "") }

// SortedKey is Key with the words in alphabetical order, so "Lee, Ann" and "Ann Lee" agree.
func SortedKey(s string) string {
	w := Words(s)
	sort.Strings(w)
	return strings.Join(w, "")
}

var suffix = regexp.MustCompile(`\s*\([^)]*\)\s*$`)

// Base removes a trailing bracket added to tell people with the same name apart: "Ann Lee (2)" is "Ann Lee".
func Base(s string) string { return strings.TrimSpace(suffix.ReplaceAllString(s, "")) }

type entry struct {
	id            string
	full, base    string
	sfull, sbase  string
	words, bwords []string
}

// Index finds people by name.
type Index struct{ es []entry }

// NewIndex makes an index of ids and the names they are listed under.
func NewIndex(ids, listed []string) *Index {
	ix := &Index{}
	for i, id := range ids {
		b := Base(listed[i])
		ix.es = append(ix.es, entry{id: id, full: Key(listed[i]), base: Key(b), sfull: SortedKey(listed[i]), sbase: SortedKey(b), words: Words(listed[i]), bwords: Words(b)})
	}
	return ix
}

// Find returns the ids that fit the typed name, from the first of these that fits anyone:
//  1. the same letters (a person listed as "Ann Lee (2)" also answers to "Ann Lee", so a shared name
//     gives more than one id),
//  2. the same words in any order,
//  3. one name's words all inside the other's, with at least two different words each and at most one
//     word between them ("Tim Nie" for "Tim Bowen Nie"). Nothing looser is accepted, so a name cannot
//     be found by typing only a first name, by repeating a word, or by listing guesses.
//
// Zero ids means nobody fits; more than one means it is not clear who is meant.
func (ix *Index) Find(typed string) []string {
	k, sk, tw := Key(typed), SortedKey(typed), Words(typed)
	if k == "" {
		return nil
	}
	pick := func(f func(e entry) bool) []string {
		var out []string
		for _, e := range ix.es {
			if f(e) {
				out = append(out, e.id)
			}
		}
		return out
	}
	if r := pick(func(e entry) bool { return e.full == k || e.base == k }); len(r) > 0 {
		return r
	}
	if r := pick(func(e entry) bool { return e.sfull == sk || e.sbase == sk }); len(r) > 0 {
		return r
	}
	// Looser: one name's words are all inside the other's. It needs two different words on each side
	// and the two names may differ by one word only (a middle name). So a first name typed twice,
	// or a string stuffed with guessed names, matches nobody.
	td := distinct(tw)
	if len(td) < 2 {
		return nil
	}
	return pick(func(e entry) bool {
		bd := distinct(e.bwords)
		if len(bd) < 2 || len(bd)-len(td) > 1 || len(td)-len(bd) > 1 {
			return false
		}
		return within(bd, td) || within(td, bd)
	})
}

func distinct(ws []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, w := range ws {
		if !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	return out
}

func within(a, b []string) bool {
	set := map[string]bool{}
	for _, x := range b {
		set[x] = true
	}
	for _, x := range a {
		if !set[x] {
			return false
		}
	}
	return len(a) > 0
}
