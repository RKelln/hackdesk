// Package board builds the offline check-in board: one HTML file with the roster and teams inside.
// It needs no server and no network. The file holds real names, so keep it private.
package board

import (
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/RKelln/hackdesk/internal/model"
)

//go:embed board.template.html
var tmpl string

//go:embed engine.mjs
var engine string

type boardPerson struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Brief string `json:"brief"`
	Note  string `json:"note"`
}

var exportWord = regexp.MustCompile(`(?m)^export `)

// Build returns the HTML. It refuses a plan that loses or doubles a person.
func Build(people []model.Person, teams []model.Team, cfg model.Config) (string, error) {
	cfg = cfg.WithDefaults()
	label := map[string]string{}
	for _, b := range cfg.Briefs {
		label[b.ID] = b.Label
	}
	ids := map[string]bool{}
	var roster []boardPerson
	for _, p := range people {
		ids[p.ID] = true
		roster = append(roster, boardPerson{p.ID, p.Name, label[p.Brief], p.Role})
	}
	seen := map[string]string{}
	tids := map[string]bool{}
	for _, t := range teams {
		tids[t.ID] = true
	}
	for _, t := range teams {
		if t.Existing {
			return "", fmt.Errorf("team %s is an existing team; the offline board does not support those yet", t.ID)
		}
		for _, id := range t.Members {
			if !ids[id] {
				return "", fmt.Errorf("team %s names %s, who is not on the roster", t.ID, id)
			}
			if o, ok := seen[id]; ok {
				return "", fmt.Errorf("%s is on two teams: %s and %s", id, o, t.ID)
			}
			seen[id] = t.ID
		}
		for _, m := range t.Merge {
			if !tids[m] {
				return "", fmt.Errorf("team %s merges into %s, which does not exist", t.ID, m)
			}
		}
	}
	for _, p := range people {
		if _, ok := seen[p.ID]; !ok {
			return "", fmt.Errorf("%s is on no team", p.ID)
		}
	}
	sum := sha256.New()
	for _, p := range people {
		sum.Write([]byte(p.ID))
	}
	for _, t := range teams {
		sum.Write([]byte(t.ID))
	}
	data, _ := json.Marshal(map[string]any{
		"title": cfg.Title, "key": hex.EncodeToString(sum.Sum(nil))[:8],
		"config": map[string]int{"teamMin": cfg.TeamMin, "teamMax": cfg.TeamMax},
		"roster": roster, "teams": teams,
	})
	safe := strings.ReplaceAll(string(data), "<", `<`)
	clean := strings.NewReplacer("<", "", ">", "", "&", "", `"`, "", "__", "")
	title := clean.Replace(cfg.Title)
	mt := clean.Replace(cfg.MergeTime)
	if mt == "" {
		mt = "the merge time"
	}
	// The program text goes in first and the data last, so nothing in a name can be mistaken for a placeholder.
	out := strings.Replace(tmpl, "__ENGINE__", exportWord.ReplaceAllString(engine, ""), 1)
	out = strings.ReplaceAll(out, "__TITLE__", title)
	out = strings.Replace(out, "__MERGETIME__", mt, 1)
	// A content security policy that allows only this page's own script and no network at all, so
	// "it makes no request" is enforced by the browser and not only promised.
	start := strings.Index(out, "<script>\n") + len("<script>")
	end := start + strings.Index(out[start:], "</script>")
	h := sha256.Sum256([]byte(out[start:end]))
	out = strings.Replace(out, "__CSPHASH__", "sha256-"+base64.StdEncoding.EncodeToString(h[:]), 1)
	out = strings.Replace(out, "__DATA__", safe, 1)
	return out, nil
}
