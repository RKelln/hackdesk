package board

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/RKelln/hackdesk/internal/model"
)

var cfg = model.Config{Title: "Test <b>", TeamMin: 4, TeamIdeal: 5, TeamMax: 6, MergeTime: "10:15", Briefs: []model.Brief{{ID: "a", Label: "Alpha"}}}
var ps = []model.Person{{ID: "p1", Name: "Ann Fakelee", Brief: "a", Role: "Builder"}, {ID: "p2", Name: "Bo </script> Fakeson"}}

func TestBuildEmbedsDataAndStaysSafe(t *testing.T) {
	html, err := Build(ps, []model.Team{{ID: "t1", Label: "Team 1", Members: []string{"p1", "p2"}}}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, "Ann Fakelee") || strings.Contains(html, "__DATA__") || strings.Contains(html, "__ENGINE__") {
		t.Fatal("not filled in")
	}
	if strings.Contains(html, "Bo </script>") || strings.Contains(html, "<b>") {
		t.Fatal("unescaped markup")
	}
	if strings.Contains(html, "\nexport ") {
		t.Fatal("export left in the page script")
	}
	// The page's code is shared with the served version (which does fetch), so what keeps the offline
	// file off the network is the browser-enforced policy, not the absence of code.
	for _, bad := range []string{"http://", "https://", "XMLHttpRequest", "WebSocket"} {
		if strings.Contains(html, bad) {
			t.Fatalf("the board must make no network request: found %q", bad)
		}
	}
	if !strings.Contains(html, "connect-src 'none'") || strings.Contains(html, "__CONNECT__") {
		t.Fatal("the offline board must forbid every connection")
	}
}

func TestServedPageHasNoRosterAndOnlyTalksToItself(t *testing.T) {
	html := BuildServer(cfg)
	if strings.Contains(html, "Fakelee") || strings.Contains(html, `"roster"`) || !strings.Contains(html, `{"server":1}`) {
		t.Fatal("the sign-in page must carry no roster")
	}
	if !strings.Contains(html, "connect-src 'self'") || strings.Contains(html, "unsafe-eval") {
		t.Fatal("the served page may talk to its own origin only")
	}
}

func TestBuildRefusesBadPlans(t *testing.T) {
	cases := map[string][]model.Team{
		"on no team":    {{ID: "t1", Members: []string{"p1"}}},
		"on two teams":  {{ID: "t1", Members: []string{"p1", "p2"}}, {ID: "t2", Members: []string{"p1"}}},
		"not on the":    {{ID: "t1", Members: []string{"p1", "p2", "zz"}}},
		"does not exis": {{ID: "t1", Members: []string{"p1", "p2"}, Merge: []string{"t9"}}},
	}
	for want, teams := range cases {
		if _, err := Build(ps, teams, cfg); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
}

func TestCSPHashMatchesTheScript(t *testing.T) {
	html, err := Build([]model.Person{{ID: "p1", Name: "Ann Fakelee"}}, []model.Team{{ID: "t1", Label: "T", Members: []string{"p1"}}}, model.Config{})
	if err != nil {
		t.Fatal(err)
	}
	i := strings.Index(html, "<script>") + len("<script>")
	j := i + strings.Index(html[i:], "</script>")
	sum := sha256.Sum256([]byte(html[i:j]))
	want := "sha256-" + base64.StdEncoding.EncodeToString(sum[:])
	if !strings.Contains(html, "script-src '"+want+"'") || !strings.Contains(html, "connect-src 'none'") {
		t.Fatal("the policy does not name this page's script")
	}
}

func TestEncryptedBoardHidesNamesAndOpensWithThePassphrase(t *testing.T) {
	html, err := BuildEncrypted(ps, []model.Team{{ID: "t1", Label: "Team 1", Members: []string{"p1", "p2"}}}, cfg, "correct-horse-1")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, "Fakelee") || strings.Contains(html, "Fakeson") || strings.Contains(html, "Alpha") {
		t.Fatal("names or briefs are readable in an encrypted board")
	}
	i := strings.Index(html, `"enc"`)
	if i < 0 {
		t.Fatal("no encrypted blob")
	}
	start := strings.LastIndex(html[:i], "{")
	var m map[string]any
	end := start + strings.Index(html[start:], "}") + 1
	if err := json.Unmarshal([]byte(html[start:end]), &m); err != nil {
		t.Fatal(err)
	}
	dec := func(pass string) ([]byte, error) {
		salt, _ := base64.StdEncoding.DecodeString(m["salt"].(string))
		iv, _ := base64.StdEncoding.DecodeString(m["iv"].(string))
		ct, _ := base64.StdEncoding.DecodeString(m["ct"].(string))
		key, _ := pbkdf2.Key(sha256.New, pass, salt, int(m["iter"].(float64)), 32)
		b, _ := aes.NewCipher(key)
		g, _ := cipher.NewGCM(b)
		return g.Open(nil, iv, ct, nil)
	}
	if _, err := dec("wrong"); err == nil {
		t.Fatal("opened with the wrong passphrase")
	}
	plain, err := dec("correct-horse-1")
	if err != nil || !strings.Contains(string(plain), "Ann Fakelee") {
		t.Fatalf("%v %s", err, plain)
	}
	// the policy still names the page's script, and still allows no network
	if !strings.Contains(html, "connect-src 'none'") {
		t.Fatal("no policy")
	}
}

func TestSignsCarryNumbersAndThemesButNoNames(t *testing.T) {
	h := Signs([]model.Team{{ID: "t1", Label: "Team 1", Brief: "Privacy <x>", Members: []string{"p1"}}, {ID: "t2", Label: "Team 2", Members: []string{"p2"}}}, SignOptions{Spare: 2})
	for _, want := range []string{`<div class="num">1</div>`, `<div class="num">2</div>`, `<div class="num">3</div>`, `<div class="num">4</div>`, "Privacy &lt;x&gt;"} {
		if !strings.Contains(h, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(h, "p1") || strings.Contains(h, "Fakelee") {
		t.Fatal("a sign holds no people")
	}
}

func TestSignsTwoUpPairsSignsAndCanDropThemes(t *testing.T) {
	teams := []model.Team{{ID: "t1", Brief: "Privacy", Members: []string{"p1"}}, {ID: "t2", Brief: "Housing"}, {ID: "t3"}}
	h := Signs(teams, SignOptions{TwoUp: true, NoTheme: true})
	if got := strings.Count(h, `<div class="page">`); got != 2 {
		t.Fatalf("3 signs two-up: want 2 pages, got %d", got)
	}
	if strings.Count(h, `<section class="sign">`) != 3 {
		t.Fatal("want 3 signs")
	}
	if strings.Contains(h, "Privacy") || strings.Contains(h, "Housing") {
		t.Fatal("no-theme still shows a theme")
	}
	if strings.Contains(Signs(teams, SignOptions{}), `<div class="page">`) {
		t.Fatal("one-up should not pair")
	}
}

func TestMePageHoldsNoDataAndOnlyTalksToItself(t *testing.T) {
	h := BuildMe(model.Config{Title: "Day <b> __x__"})
	for _, bad := range []string{"Fakelee", `"roster"`, "__TITLE__", "__CSPHASH__", "innerHTML", "eval(", "<b>", "unsafe-eval"} {
		if strings.Contains(h, bad) {
			t.Errorf("found %q", bad)
		}
	}
	if !strings.Contains(h, "connect-src 'self'") || !strings.Contains(h, "/api/me") {
		t.Fatal("policy or endpoint missing")
	}
	i := strings.Index(h, "<script>") + len("<script>")
	j := i + strings.Index(h[i:], "</script>")
	sum := sha256.Sum256([]byte(h[i:j]))
	if !strings.Contains(h, "script-src 'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'") {
		t.Fatal("the policy does not name the script")
	}
}
