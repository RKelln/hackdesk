package names

import (
	"reflect"
	"testing"
)

func TestFoldingIgnoresCapitalsAccentsPunctuationAndSpacing(t *testing.T) {
	same := []string{"Zoë O'Brien-Lee", "zoe obrien lee", "ZOË  O’BRIEN – LEE", "Zoe OBrien-Lee", "zoë o`brien.lee", "Zoë O'Brien Lee", "Zoe​ O'Brien Lee"}
	for _, s := range same[1:] {
		if Key(s) != Key(same[0]) {
			t.Errorf("%q -> %q, want %q", s, Key(s), Key(same[0]))
		}
	}
	for in, want := range map[string]string{"Ñandú Çelik": "nanducelik", "Łukasz Đorđević": "lukaszdordevic", "Straße": "strasse", "Ørsted Æble": "orstedaeble", "İpek Ünal": "ipekunal", "Jean-Luc": "jeanluc", "  ": ""} {
		if got := Key(in); got != want {
			t.Errorf("Key(%q) = %q, want %q", in, got, want)
		}
	}
	if SortedKey("Lee, Ann") != SortedKey("Ann Lee") {
		t.Error("word order should not matter")
	}
	if !reflect.DeepEqual(Words("A.B. Smith-Jones"), []string{"a", "b", "smith", "jones"}) {
		t.Errorf("%v", Words("A.B. Smith-Jones"))
	}
}

func TestOtherScriptsAreKeptNotDropped(t *testing.T) {
	if Key("Мария Иванова") == "" || Key("张伟") == "" || Key("محمد") == "" || Key("மணி") == "" {
		t.Fatal("a name in another script folded to nothing")
	}
	if Key("Мария") != Key("мария") {
		t.Fatal("case folding should work for Cyrillic")
	}
	if Key("张伟") == Key("王伟") {
		t.Fatal("different names must differ")
	}
}

func TestBase(t *testing.T) {
	for in, want := range map[string]string{"Ann Lee (2)": "Ann Lee", "Ann Lee (North)": "Ann Lee", "Ann Lee": "Ann Lee", "Ann (Annie) Lee": "Ann (Annie) Lee"} {
		if Base(in) != want {
			t.Errorf("%q -> %q", in, Base(in))
		}
	}
}

func idx() *Index {
	return NewIndex([]string{"p1", "p2", "p3", "p4", "p5", "p6"}, []string{"Zoë O'Brien-Lee", "Ann Lee", "Ann Lee (2)", "Tim Bowen Nie", "Cy Fakely", "Jean-Luc Picard"})
}

func TestFind(t *testing.T) {
	ix := idx()
	cases := []struct {
		typed string
		want  []string
	}{
		{"zoe obrien lee", []string{"p1"}},
		{"LEE, ZOE O'BRIEN", []string{"p1"}},
		{"Jean Luc Picard", []string{"p6"}},
		{"jeanluc picard", []string{"p6"}},
		{"Ann Lee (2)", []string{"p3"}},
		{"ann lee 2", []string{"p3"}},
		{"Ann Lee", []string{"p2", "p3"}}, // two people share the name: never guessed
		{"Tim Nie", []string{"p4"}},       // a middle name left out
		{"Tim Bowen Nie", []string{"p4"}},
		{"Nie Tim", []string{"p4"}},
		{"Cy", nil}, // one word is not enough to guess from
		{"Fakely", nil},
		{"Nobody Here", nil},
		{"", nil},
		{"!!!", nil},
	}
	for _, c := range cases {
		if got := ix.Find(c.typed); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Find(%q) = %v, want %v", c.typed, got, c.want)
		}
	}
}

func TestAWiderGuessNeverOverridesAnExactName(t *testing.T) {
	ix := NewIndex([]string{"a", "b"}, []string{"Ann Lee", "Ann Marie Lee"})
	if got := ix.Find("Ann Lee"); !reflect.DeepEqual(got, []string{"a"}) {
		t.Fatalf("%v", got)
	}
	if got := ix.Find("Ann Marie Lee"); !reflect.DeepEqual(got, []string{"b"}) {
		t.Fatalf("%v", got)
	}
}

func TestLooseMatchingCannotBeUsedToProbe(t *testing.T) {
	ix := NewIndex([]string{"p1", "p2", "p3"}, []string{"Ann Fakename", "Bo Fakename", "Cy Marie Fakely"})
	for _, typed := range []string{
		"Ann Ann",                       // one word repeated
		"Di Di Di", "Fakename Fakename", // same
		"Ann Fakename Smith Jones",               // two extra words
		"Ann Bo Cy Di Eli Fakename Fakely Marie", // a list of guesses
		"Ann Smith Jones Lee Park Fakename Bo",
		"Marie Fakely Cy Ann", // one extra word is the most allowed, and these are two
		"Fakename", "Ann",     // one word
	} {
		if got := ix.Find(typed); got != nil {
			t.Errorf("Find(%q) = %v, want nobody", typed, got)
		}
	}
	// what is still allowed: one middle name, either way
	for typed, want := range map[string]string{"Ann Marie Fakename": "p1", "Cy Fakely": "p3", "Fakely, Cy": "p3", "Marie Fakely Cy Ann": "p3"} {
		if got := ix.Find(typed); len(got) != 1 || got[0] != want {
			t.Errorf("Find(%q) = %v, want [%s]", typed, got, want)
		}
	}
}
