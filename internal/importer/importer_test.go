package importer

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/RKelln/hackdesk/internal/model"
)

// Invented people and answers.
const form = "\xef\xbb\xbfName,Email,Theme,Role,Teammates,Participation,Diet\n" +
	"Ann Fakelee,a@x.test,Privacy,Designer: shapes the look,,solo,vegan\n" +
	"bo fakeson,b@x.test,Access,Not sure,,solo,\n" +
	"CY FAKEWOOD,c@x.test,Privacy,Builder: makes it,\"Ann Fakelee\nDi Fakeland Smith\",I already have a team,\n" +
	"Di Fakeland,d@x.test,Privacy,,Cy Fakewood and Zed Nobody,I already have a team,\n" +
	"Ann Fakelee,a@x.test,Equality,Builder: makes it,,solo,\n"

var briefs = []model.Brief{{ID: "priv", Label: "Privacy"}, {ID: "access", Label: "Access"}, {ID: "equal", Label: "Equality"}}
var ic = Config{Duplicates: "latest", Name: Cols{"Name"}, Brief: "Theme", Role: "Role", With: Cols{"Teammates"}, Closed: &Closed{Column: "Participation", Contains: "already have a team"}}

func TestImportReadsOnlyNamedColumnsAndTidiesNames(t *testing.T) {
	r, err := Import(strings.NewReader(form), ic, briefs)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.People) != 4 {
		t.Fatalf("%d people", len(r.People))
	}
	names := []string{}
	for _, p := range r.People {
		names = append(names, p.Name)
	}
	if strings.Join(names, "|") != "Ann Fakelee|Bo Fakeson|Cy Fakewood|Di Fakeland" {
		t.Fatalf("%v", names)
	}
	// nothing from the email or diet columns anywhere
	for _, p := range r.People {
		if strings.Contains(p.Name+p.Brief+p.Role, "x.test") || strings.Contains(p.Role, "vegan") {
			t.Fatalf("leak: %+v", p)
		}
	}
}

func TestLatestRegistrationWinsAndRoleIsTrimmed(t *testing.T) {
	r, _ := Import(strings.NewReader(form), ic, briefs)
	ann := r.People[0]
	if ann.Brief != "equal" || ann.Role != "Builder" {
		t.Fatalf("%+v", ann)
	}
	if r.People[1].Role != "" {
		t.Fatalf("'Not sure' should be no role: %+v", r.People[1])
	}
	if !strings.Contains(strings.Join(r.Notes, "\n"), "1 rows were a second") {
		t.Fatalf("notes %v", r.Notes)
	}
}

func TestTeammatesLinkBothWaysAndUnmatchedAreReported(t *testing.T) {
	r, _ := Import(strings.NewReader(form), ic, briefs)
	by := map[string]model.Person{}
	for _, p := range r.People {
		by[p.Name] = p
	}
	cy, di, ann := by["Cy Fakewood"], by["Di Fakeland"], by["Ann Fakelee"]
	if !contains(cy.With, di.ID) || !contains(di.With, cy.ID) || !contains(cy.With, ann.ID) || !contains(ann.With, cy.ID) {
		t.Fatalf("links: cy %v di %v ann %v", cy.With, di.With, ann.With)
	}
	if !cy.Closed || !di.Closed || ann.Closed {
		t.Fatal("closed flags")
	}
	// "Di Fakeland Smith" contains Di Fakeland's words, so it matches; "Zed Nobody" does not
	notes := strings.Join(r.Notes, "\n")
	if !strings.Contains(notes, `"Zed Nobody"`) || strings.Contains(notes, `"Di Fakeland Smith"`) {
		t.Fatalf("notes %v", r.Notes)
	}
}

func TestMissingColumnListsTheColumns(t *testing.T) {
	bad := ic
	bad.Role = "Nope"
	_, err := Import(strings.NewReader(form), bad, briefs)
	if err == nil || !strings.Contains(err.Error(), `no column named "Nope"`) || !strings.Contains(err.Error(), "Teammates") {
		t.Fatalf("%v", err)
	}
}

func TestUnknownBriefIsReported(t *testing.T) {
	r, _ := Import(strings.NewReader(strings.Replace(form, "Access", "Space travel", 1)), ic, briefs)
	if r.People[1].Brief != "" || !strings.Contains(strings.Join(r.Notes, "\n"), "Space travel") {
		t.Fatalf("%+v %v", r.People[1], r.Notes)
	}
}

func contains(xs []string, x string) bool { return has(xs, x) }

func run(t *testing.T, in string, c Config, bs []model.Brief) Result {
	t.Helper()
	r, err := Import(strings.NewReader(in), c, bs)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestOtherFormatsAndColumnReferences(t *testing.T) {
	bs := []model.Brief{{ID: "priv", Label: "Privacy"}}
	want := func(r Result) {
		t.Helper()
		if len(r.People) != 2 || r.People[0].Name != "Ann Fakelee" || r.People[0].Brief != "priv" || r.People[1].Name != "Bo Fakeson" {
			t.Fatalf("%+v", r.People)
		}
	}
	c := Config{Name: Cols{"name"}, Brief: "THEME"}                                                    // different case from the header
	want(run(t, "Name\tTheme\nAnn Fakelee\tPrivacy\nBo Fakeson\t\n", c, bs))                           // tab
	want(run(t, "Name;Theme\nAnn Fakelee;Privacy\nBo Fakeson;\n", c, bs))                              // semicolon
	want(run(t, "Name|Theme\nAnn Fakelee|Privacy\nBo Fakeson|\n", c, bs))                              // pipe
	want(run(t, `[{"Name":"Ann Fakelee","Theme":"Privacy"},{"Name":"Bo Fakeson"}]`, c, bs))            // JSON
	want(run(t, "x,y\nAnn Fakelee,Privacy\nBo Fakeson,\n", Config{Name: Cols{"#1"}, Brief: "#2"}, bs)) // by position
}

func TestNameSplitAcrossColumns(t *testing.T) {
	r := run(t, "First,Last\nann,fakelee\nBo,Fakeson\n", Config{Name: Cols{"First", "Last"}}, nil)
	if r.People[0].Name != "Ann Fakelee" || r.People[1].Name != "Bo Fakeson" {
		t.Fatalf("%+v", r.People)
	}
	var c Config
	if err := json.Unmarshal([]byte(`{"name": ["First", "Last"], "with": "W"}`), &c); err != nil || len(c.Name) != 2 || len(c.With) != 1 {
		t.Fatalf("%v %+v", err, c)
	}
}

func TestAliasesDerivedBriefsAndMultiSelect(t *testing.T) {
	bs := []model.Brief{{ID: "priv", Label: "Privacy", Aliases: []string{"Keeping data private"}}, {ID: "sec", Label: "Security"}}
	r := run(t, "Name,Theme\nAnn,Keeping data private\nBo,\"Space; Security\"\nCy,priv\n", Config{Name: Cols{"Name"}, Brief: "Theme"}, bs)
	if r.People[0].Brief != "priv" || r.People[1].Brief != "sec" || r.People[2].Brief != "priv" {
		t.Fatalf("%+v", r.People)
	}
	d := run(t, "Name,Theme\nAnn,Alpha\nBo,Beta\nCy,alpha\n", Config{Name: Cols{"Name"}, Brief: "Theme"}, nil)
	if len(d.Briefs) != 2 || d.People[0].Brief != d.People[2].Brief || d.People[0].Brief == d.People[1].Brief {
		t.Fatalf("%+v %+v", d.Briefs, d.People)
	}
}

func TestRoleSettings(t *testing.T) {
	in := "Name,Role\nAnn,Builder: makes\nBo,Maybe\nCy,Anything\n"
	r := run(t, in, Config{Name: Cols{"Name"}, Role: "Role", NoRole: []string{"maybe"}}, nil)
	if r.People[0].Role != "Builder" || r.People[1].Role != "" || r.People[2].Role != "Anything" {
		t.Fatalf("%+v", r.People)
	}
	r = run(t, in, Config{Name: Cols{"Name"}, Role: "Role", RoleDelimiter: "none"}, nil)
	if r.People[0].Role != "Builder: makes" {
		t.Fatalf("%+v", r.People[0])
	}
}

func TestClosedEquals(t *testing.T) {
	r := run(t, "Name,Mode\nAnn,Team\nBo,team and more\n", Config{Name: Cols{"Name"}, Closed: &Closed{Column: "Mode", Equals: "team"}}, nil)
	if !r.People[0].Closed {
		t.Fatalf("%+v", r.People)
	}
}

func TestBadInputsSaySoPlainly(t *testing.T) {
	for in, want := range map[string]string{"": "empty", "Name\n": "no rows", "[1,2]": "JSON"} {
		if _, err := Import(strings.NewReader(in), Config{Name: Cols{"Name"}}, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", in, err)
		}
	}
}

func TestAccentedNamesDelimiterTiesAndUTF16(t *testing.T) {
	r := run(t, "Name\nözlem yılmaz\nÉLISE\n", Config{Name: Cols{"Name"}}, nil)
	if r.People[0].Name != "Özlem Yılmaz" || r.People[1].Name != "Élise" {
		t.Fatalf("%+v", r.People)
	}
	// a tab file whose header text has as many commas as tabs
	r = run(t, "Name\tWhat do you want, and why, really\tTheme\nAnn Fakelee\tx\tPrivacy\n", Config{Name: Cols{"Name"}, Brief: "Theme"}, []model.Brief{{ID: "priv", Label: "Privacy"}})
	if r.People[0].Brief != "priv" {
		t.Fatalf("%+v", r.People)
	}
	if _, err := Import(strings.NewReader("\xff\xfeN\x00"), Config{Name: Cols{"Name"}}, nil); err == nil || !strings.Contains(err.Error(), "UTF-16") {
		t.Fatal(err)
	}
	// checkbox answers come as "A, B"
	r = run(t, "Name,Theme\nAnn,\"Space, Privacy\"\n", Config{Name: Cols{"Name"}, Brief: "Theme"}, []model.Brief{{ID: "priv", Label: "Privacy"}})
	if r.People[0].Brief != "priv" {
		t.Fatalf("%+v", r.People)
	}
}

func TestSameNameStopsByDefaultAndSaysWhat(t *testing.T) {
	_, err := Import(strings.NewReader("Name,Theme\nAnn Lee,A\nBo Fakeson,A\nann lee,B\n"), Config{Name: Cols{"Name"}}, nil)
	if err == nil || !strings.Contains(err.Error(), "Ann Lee") || !strings.Contains(err.Error(), "separate") || !strings.Contains(err.Error(), "latest") {
		t.Fatalf("%v", err)
	}
	if _, err := Import(strings.NewReader("Name\nA\n"), Config{Name: Cols{"Name"}, Duplicates: "maybe"}, nil); err == nil {
		t.Fatal("accepted an unknown duplicates mode")
	}
}

func TestSeparateMakesDifferentPeopleAndNeverGuessesATeammate(t *testing.T) {
	in := "Name,Where,Friends\nAnn Lee,North,\nAnn Lee,South,\nBo Fakeson,North,Ann Lee\nCy Fakely,North,Ann Lee (2)\n"
	r := run(t, in, Config{Name: Cols{"Name"}, With: Cols{"Friends"}, Duplicates: "separate"}, nil)
	names := []string{r.People[0].Name, r.People[1].Name}
	if names[0] != "Ann Lee" || names[1] != "Ann Lee (2)" || len(r.People) != 4 || r.People[0].ID == r.People[1].ID {
		t.Fatalf("%+v", r.People)
	}
	if len(r.People[2].With) != 0 { // "Ann Lee" is two people: not guessed
		t.Fatalf("guessed a teammate: %+v", r.People[2])
	}
	notes := strings.Join(r.Notes, "\n")
	if !strings.Contains(notes, "2 people fit that name") || !strings.Contains(notes, "told apart") {
		t.Fatalf("notes: %s", notes)
	}
	if len(r.People[3].With) != 1 || r.People[3].With[0] != r.People[1].ID { // typed as listed
		t.Fatalf("a name typed as listed should match: %+v", r.People[3])
	}
}

func TestSeparateUsesTheDisambiguateColumn(t *testing.T) {
	in := "Name,Where\nAnn Lee,North\nAnn Lee,South\nBo Fakeson,North\n"
	r := run(t, in, Config{Name: Cols{"Name"}, Duplicates: "separate", Disambiguate: "Where"}, nil)
	if r.People[0].Name != "Ann Lee (North)" || r.People[1].Name != "Ann Lee (South)" || r.People[2].Name != "Bo Fakeson" {
		t.Fatalf("%+v", r.People)
	}
	// the same value for both falls back to numbers
	r = run(t, "Name,Where\nAnn Lee,North\nAnn Lee,North\n", Config{Name: Cols{"Name"}, Duplicates: "separate", Disambiguate: "Where"}, nil)
	if r.People[0].Name != "Ann Lee" || r.People[1].Name != "Ann Lee (2)" {
		t.Fatalf("%+v", r.People)
	}
}

func TestTeammateNamesIgnoreAccentsPunctuationAndOrder(t *testing.T) {
	in := "Name,Friends\nZoë O'Brien-Lee,\nBo Fakeson,\"lee, zoe obrien\"\nCy Fakely,Jean Luc Picard\nJean-Luc Picard,\n"
	r := run(t, in, Config{Name: Cols{"Name"}, With: Cols{"Friends"}}, nil)
	if len(r.People[1].With) != 1 || r.People[1].With[0] != r.People[0].ID {
		t.Fatalf("%+v", r.People[1])
	}
	if len(r.People[2].With) != 1 || r.People[2].With[0] != r.People[3].ID {
		t.Fatalf("%+v", r.People[2])
	}
}
