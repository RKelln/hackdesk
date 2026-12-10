// hackdesk helps run a community hackathon: import the registration form, plan teams, run check-in.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/RKelln/hackdesk/internal/board"
	"github.com/RKelln/hackdesk/internal/engine"
	"github.com/RKelln/hackdesk/internal/importer"
	"github.com/RKelln/hackdesk/internal/model"
)

var version = "dev"

// Event is event.json: the settings, the briefs, and how to read the form export.
type Event struct {
	model.Config
	Import importer.Config `json:"import"`
}

const usage = `hackdesk: run a community hackathon.

  hackdesk import --form export.csv     read the registration form into roster.json
  hackdesk plan                         form teams from roster.json into teams.json
  hackdesk board                        build the offline check-in board (board.html)
  hackdesk version

Files (in the current folder; change with flags): event.json, roster.json, teams.json.
roster.json and board.html hold real names: keep them in a private folder and out of git.
By default hackdesk never reads emails or any column event.json does not name.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Print(usage)
		return
	}
	var err error
	switch os.Args[1] {
	case "import":
		err = cmdImport(os.Args[2:])
	case "plan":
		err = cmdPlan(os.Args[2:])
	case "board":
		err = cmdBoard(os.Args[2:])
	case "version", "--version":
		fmt.Println("hackdesk", version)
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		err = fmt.Errorf("I do not know %q. Run `hackdesk help`", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Stopped:", err)
		os.Exit(2)
	}
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	return nil
}

func writeJSON(path string, v any, perm os.FileMode) error {
	b, _ := json.MarshalIndent(v, "", "  ")
	return os.WriteFile(path, append(b, '\n'), perm)
}

func cmdImport(args []string) error {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	form := fs.String("form", "", "the form export (CSV)")
	event := fs.String("event", "event.json", "event settings")
	out := fs.String("out", "roster.json", "where to write the roster")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *form == "" {
		return fmt.Errorf("--form needs the CSV file")
	}
	var ev Event
	if err := readJSON(*event, &ev); err != nil {
		return err
	}
	f, err := os.Open(*form)
	if err != nil {
		return err
	}
	defer f.Close()
	res, err := importer.Import(f, ev.Import, ev.Briefs)
	if err != nil {
		return err
	}
	if err := engine.Validate(res.People, ev.Config); err != nil {
		return err
	}
	if err := writeJSON(*out, res.People, 0o600); err != nil {
		return err
	}
	fmt.Printf("Read %d people into %s (it holds real names: keep it private).\n", len(res.People), *out)
	for _, n := range res.Notes {
		fmt.Println(" -", n)
	}
	return nil
}

func cmdPlan(args []string) error {
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	event := fs.String("event", "event.json", "event settings")
	roster := fs.String("roster", "roster.json", "the roster")
	out := fs.String("out", "teams.json", "where to write the teams")
	names := fs.Bool("names", false, "show names (default shows ids only, safe to share with an AI)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	var ev Event
	var people []model.Person
	if err := readJSON(*event, &ev); err != nil {
		return err
	}
	if err := readJSON(*roster, &people); err != nil {
		return err
	}
	res, err := engine.Plan(people, ev.Config)
	if err != nil {
		return err
	}
	if err := writeJSON(*out, res.Teams, 0o600); err != nil {
		return err
	}
	name := map[string]string{}
	for _, p := range people {
		name[p.ID] = p.ID
		if *names {
			name[p.ID] = p.Name
		}
	}
	fmt.Printf("%d people into %d teams (%s).\n", len(people), len(res.Teams), *out)
	for _, t := range res.Teams {
		var ms []string
		for _, id := range t.Members {
			ms = append(ms, name[id])
		}
		sort.Strings(ms)
		tag := ""
		if t.Together {
			tag = " [closed group]"
		}
		fmt.Printf("%s  %-22s %d%s  %s\n   merge: %s\n", t.ID, t.Label+" · "+t.Brief, len(t.Members), tag, strings.Join(ms, ", "), strings.Join(t.Merge, " "))
	}
	for _, n := range res.Notes {
		fmt.Println(" -", n)
	}
	return nil
}

func cmdBoard(args []string) error {
	fs := flag.NewFlagSet("board", flag.ContinueOnError)
	event := fs.String("event", "event.json", "event settings")
	roster := fs.String("roster", "roster.json", "the roster")
	teams := fs.String("teams", "teams.json", "the teams")
	out := fs.String("out", "board.html", "where to write the board")
	if err := fs.Parse(args); err != nil {
		return err
	}
	var ev Event
	var people []model.Person
	var ts []model.Team
	for p, v := range map[string]any{*event: &ev, *roster: &people, *teams: &ts} {
		if err := readJSON(p, v); err != nil {
			return err
		}
	}
	html, err := board.Build(people, ts, ev.Config)
	if err != nil {
		return err
	}
	if err := os.WriteFile(*out, []byte(html), 0o600); err != nil {
		return err
	}
	fmt.Printf("Wrote %s (%d people, %d teams). It holds real names: keep it private.\n", *out, len(people), len(ts))
	return nil
}
