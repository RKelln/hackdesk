// Package board builds the offline check-in board: one HTML file with the roster and teams inside.
// It needs no server and no network. The file holds real names, so keep it private.
package board

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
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

//go:embed me.template.html
var meTmpl string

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
	return BuildEncrypted(people, teams, cfg, "")
}

// BuildEncrypted is Build with the roster and teams encrypted (AES-256-GCM, key from the passphrase
// by PBKDF2-SHA256), so a board file that is emailed or lost shows nothing without the passphrase.
// The page decrypts it in memory. An empty passphrase leaves the data readable.
func BuildEncrypted(people []model.Person, teams []model.Team, cfg model.Config, pass string) (string, error) {
	cfg = cfg.WithDefaults()
	data, err := Payload(people, teams, cfg)
	if err != nil {
		return "", err
	}
	if pass != "" {
		if data, err = seal(data, pass); err != nil {
			return "", err
		}
	}
	return render(data, cfg, "'none'"), nil
}

// BuildServer returns the page a server hands out: no roster in it, only a sign-in. After signing in
// the page fetches the roster from the same server, so its policy allows requests to its own origin
// and nowhere else.
func BuildServer(cfg model.Config) string {
	return render([]byte(`{"server":1}`), cfg.WithDefaults(), "'self'")
}

// Payload is the data the page runs on: roster, teams and settings. It refuses a plan that loses or
// doubles a person.
func Payload(people []model.Person, teams []model.Team, cfg model.Config) ([]byte, error) {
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
			return nil, fmt.Errorf("team %s is an existing team; the offline board does not support those yet", t.ID)
		}
		for _, id := range t.Members {
			if !ids[id] {
				return nil, fmt.Errorf("team %s names %s, who is not on the roster", t.ID, id)
			}
			if o, ok := seen[id]; ok {
				return nil, fmt.Errorf("%s is on two teams: %s and %s", id, o, t.ID)
			}
			seen[id] = t.ID
		}
		for _, m := range t.Merge {
			if !tids[m] {
				return nil, fmt.Errorf("team %s merges into %s, which does not exist", t.ID, m)
			}
		}
	}
	for _, p := range people {
		if _, ok := seen[p.ID]; !ok {
			return nil, fmt.Errorf("%s is on no team", p.ID)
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
		"config": map[string]any{"teamMin": cfg.TeamMin, "teamIdeal": cfg.TeamIdeal, "teamMax": cfg.TeamMax, "walkinsToTogether": cfg.TogetherTakesWalkins(), "mergeTime": cfg.MergeTime},
		"roster": roster, "teams": teams,
	})
	return data, nil
}

// render fills the page template. connect is the CSP connect-src value.
func render(data []byte, cfg model.Config, connect string) string {
	safe := string(data) // json.Marshal already escapes < > & as \u00xx, so nothing can close the script tag
	clean := strings.NewReplacer("<", "", ">", "", "&", "", `"`, "", "__", "")
	title := clean.Replace(cfg.Title)
	mt := clean.Replace(cfg.MergeTime)
	if mt == "" {
		mt = "the merge time"
	}
	// The program text goes in first and the data last, so nothing in a name can be mistaken for a placeholder.
	out := strings.Replace(tmpl, "__ENGINE__", exportWord.ReplaceAllString(engine, ""), 1)
	out = strings.ReplaceAll(out, "__TITLE__", title)
	out = strings.Replace(out, "__CONNECT__", connect, 1)
	out = strings.Replace(out, "__MERGETIME__", mt, 1)
	// A content security policy that allows only this page's own script and no network at all, so
	// "it makes no request" is enforced by the browser and not only promised.
	start := strings.Index(out, "<script>\n") + len("<script>")
	end := start + strings.Index(out[start:], "</script>")
	h := sha256.Sum256([]byte(out[start:end]))
	out = strings.Replace(out, "__CSPHASH__", "sha256-"+base64.StdEncoding.EncodeToString(h[:]), 1)
	out = strings.Replace(out, "__DATA__", safe, 1)
	return out
}

// PBKDF2Iterations is the work factor for the passphrase (OWASP 2023 figure for SHA-256).
const PBKDF2Iterations = 600000

func seal(plain []byte, pass string) ([]byte, error) {
	salt := make([]byte, 16)
	iv := make([]byte, 12)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	if _, err := rand.Read(iv); err != nil {
		return nil, err
	}
	key, err := pbkdf2.Key(sha256.New, pass, salt, PBKDF2Iterations, 32)
	if err != nil {
		return nil, err
	}
	blk, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, err
	}
	b := base64.StdEncoding.EncodeToString
	return json.Marshal(map[string]any{"enc": 1, "iter": PBKDF2Iterations, "salt": b(salt), "iv": b(iv), "ct": b(gcm.Seal(nil, iv, plain, nil))})
}

// BuildMe returns the page where a person types their name to find their own team. It holds no data:
// it asks the server, and its policy allows requests to its own origin only.
func BuildMe(cfg model.Config) string {
	clean := strings.NewReplacer("<", "", ">", "", "&", "", `"`, "", "__", "")
	out := strings.ReplaceAll(meTmpl, "__TITLE__", clean.Replace(cfg.Title))
	start := strings.Index(out, "<script>\n") + len("<script>")
	end := start + strings.Index(out[start:], "</script>")
	h := sha256.Sum256([]byte(out[start:end]))
	return strings.Replace(out, "__CSPHASH__", "sha256-"+base64.StdEncoding.EncodeToString(h[:]), 1)
}
