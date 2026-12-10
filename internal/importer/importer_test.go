package importer

import (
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
var ic = Config{Name: "Name", Brief: "Theme", Role: "Role", With: "Teammates", Closed: &Closed{Column: "Participation", Contains: "already have a team"}}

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
	if !strings.Contains(strings.Join(r.Notes, "\n"), "1 form rows were a second") {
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
