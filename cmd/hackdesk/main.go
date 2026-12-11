// hackdesk helps run a community hackathon: import the registration form, plan teams, run check-in.
package main

import (
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/RKelln/hackdesk/internal/server"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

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
  hackdesk plan [--overrides o.json]    form teams from roster.json into teams.json
  hackdesk facts                        the roster without names (for an assistant to read)
  hackdesk check                        check teams.json: nobody lost or doubled, sizes, walk-in seats
  hackdesk move --to t2 p5 p7           move people between teams (or --new "Label"); --force for closed groups
  hackdesk board [--encrypt]            build the offline check-in board (board.html); --encrypt locks the names
  hackdesk signs [--spare 2] [--two-up] [--no-theme]
                                       printable table signs, one big team number each (no names)
  hackdesk serve                        run the check-in site for several desks (see docs/SERVE.md)
  hackdesk wipe --data ./data           delete the check-in data of an event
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
	case "signs":
		err = cmdSigns(os.Args[2:])
	case "serve":
		err = cmdServe(os.Args[2:])
	case "wipe":
		err = cmdWipe(os.Args[2:])
	case "facts":
		err = cmdFacts(os.Args[2:])
	case "check":
		err = cmdCheck(os.Args[2:])
	case "move":
		err = cmdMove(os.Args[2:])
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
	return writeFile(path, append(b, '\n'), perm)
}

// writeFile writes through a temporary file and renames it, so a crash never leaves half a file, sets
// the mode even when the file already existed (WriteFile only does so on creation), and keeps the
// previous version as path.bak so a re-run cannot silently destroy hand changes. The .bak keeps the
// same mode, so it is as private as the file.
func writeFile(path string, data []byte, perm os.FileMode) error {
	if old, err := os.ReadFile(path); err == nil {
		if err := os.WriteFile(path+".bak", old, perm); err != nil {
			return err
		}
		_ = os.Chmod(path+".bak", perm)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".hackdesk-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), perm); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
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
	if len(res.Briefs) > 0 {
		ev.Briefs = res.Briefs
		if err := saveBriefs(*event, res.Briefs); err != nil {
			return err
		}
		fmt.Printf("Saved %d briefs into %s.\n", len(res.Briefs), *event)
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
	overrides := fs.String("overrides", "", "lasting changes to the roster facts (together, closed, brief, role, apart)")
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
	if *overrides != "" {
		var ov engine.Overrides
		if err := readJSON(*overrides, &ov); err != nil {
			return err
		}
		var err error
		if people, err = engine.ApplyOverrides(people, ov); err != nil {
			return err
		}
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
	encrypt := fs.Bool("encrypt", false, "encrypt the names in the file; a passphrase is made and shown once")
	passFile := fs.String("passphrase-file", "", "with --encrypt: read the passphrase from this file instead of making one")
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
	pass := ""
	generated := false
	if *encrypt || *passFile != "" {
		if *passFile != "" {
			b, err := os.ReadFile(*passFile)
			if err != nil {
				return err
			}
			pass = strings.TrimSpace(string(b))
			if len(pass) < 8 {
				return fmt.Errorf("the passphrase in %s is shorter than 8 characters", *passFile)
			}
		} else {
			var err error
			if pass, err = newPassphrase(); err != nil {
				return err
			}
			generated = true
		}
	}
	html, err := board.BuildEncrypted(people, ts, ev.Config, pass)
	if err != nil {
		return err
	}
	if err := writeFile(*out, []byte(html), 0o600); err != nil {
		return err
	}
	if pass == "" {
		fmt.Printf("Wrote %s (%d people, %d teams). It holds real names in the clear: keep it private, or use --encrypt.\n", *out, len(people), len(ts))
		return nil
	}
	fmt.Printf("Wrote %s (%d people, %d teams), names encrypted.\n", *out, len(people), len(ts))
	if generated {
		fmt.Printf("\nPassphrase (shown once; give it to the desks by a different route than the file):\n\n    %s\n\n", pass)
	}
	return nil
}

// newPassphrase makes 20 random characters from an alphabet without look-alikes, in groups of five
// (about 100 bits), easy to read out and type.
func newPassphrase() (string, error) {
	const alpha = "abcdefghjkmnpqrstuvwxyz23456789"
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	var sb strings.Builder
	for i, x := range b {
		if i > 0 && i%5 == 0 {
			sb.WriteByte('-')
		}
		sb.WriteByte(alpha[int(x)%len(alpha)])
	}
	return sb.String(), nil
}

// saveBriefs writes derived briefs into event.json and keeps every other setting as it was.
func saveBriefs(path string, briefs []model.Brief) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	bb, _ := json.Marshal(briefs)
	m["briefs"] = bb
	out, _ := json.MarshalIndent(m, "", "  ")
	return writeFile(path, append(out, '\n'), 0o600)
}

func loadAll(event, roster, teams string) (Event, []model.Person, []model.Team, error) {
	var ev Event
	var people []model.Person
	var ts []model.Team
	for _, f := range []struct {
		p string
		v any
	}{{event, &ev}, {roster, &people}, {teams, &ts}} {
		if f.p == "" {
			continue
		}
		if err := readJSON(f.p, f.v); err != nil {
			return ev, nil, nil, err
		}
	}
	return ev, people, ts, nil
}

// cmdFacts prints the roster with no names, so an assistant can read the facts and suggest changes.
func cmdFacts(args []string) error {
	fs := flag.NewFlagSet("facts", flag.ContinueOnError)
	event := fs.String("event", "event.json", "event settings")
	roster := fs.String("roster", "roster.json", "the roster")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ev, people, _, err := loadAll(*event, *roster, "")
	if err != nil {
		return err
	}
	cfg := ev.Config.WithDefaults()
	label := map[string]string{}
	for _, b := range cfg.Briefs {
		label[b.ID] = b.Label
	}
	type fact struct {
		ID     string   `json:"id"`
		Brief  string   `json:"brief,omitempty"`
		Role   string   `json:"role,omitempty"`
		With   []string `json:"with,omitempty"`
		Closed bool     `json:"closed,omitempty"`
	}
	var fs2 []fact
	count := map[string]int{}
	for _, p := range people {
		fs2 = append(fs2, fact{p.ID, p.Brief, p.Role, p.With, p.Closed})
		k := p.Brief
		if k == "" {
			k = "(none)"
		}
		count[k]++
	}
	out := map[string]any{
		"settings": map[string]any{"teamMin": cfg.TeamMin, "teamIdeal": cfg.TeamIdeal, "teamMax": cfg.TeamMax, "walkInReserve": cfg.Reserve(), "mergeTime": cfg.MergeTime},
		"briefs":   cfg.Briefs, "peopleByBrief": count, "people": fs2,
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	fmt.Println(string(b))
	return nil
}

func cmdCheck(args []string) error {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	event := fs.String("event", "event.json", "event settings")
	roster := fs.String("roster", "roster.json", "the roster")
	teams := fs.String("teams", "teams.json", "the teams")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ev, people, ts, err := loadAll(*event, *roster, *teams)
	if err != nil {
		return err
	}
	rep := engine.Check(people, ts, ev.Config)
	for _, e := range rep.Errors {
		fmt.Println("ERROR  ", e)
	}
	for _, w := range rep.Warnings {
		fmt.Println("warning", w)
	}
	fmt.Printf("%d people, %d teams, %d seats free for walk-ins, %d errors, %d warnings.\n", len(people), len(ts), rep.OpenSeats, len(rep.Errors), len(rep.Warnings))
	if len(rep.Errors) > 0 {
		return fmt.Errorf("the teams cannot be used as they are")
	}
	return nil
}

func cmdMove(args []string) error {
	fs := flag.NewFlagSet("move", flag.ContinueOnError)
	event := fs.String("event", "event.json", "event settings")
	roster := fs.String("roster", "roster.json", "the roster")
	teams := fs.String("teams", "teams.json", "the teams")
	to := fs.String("to", "", "the team id to move them to")
	newTeam := fs.String("new", "", "make a new team with this label and move them there")
	force := fs.Bool("force", false, "allow moving people out of, or into, a closed group")
	// flags may come before or after the ids
	var ids []string
	rest := args
	for {
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if fs.NArg() == 0 {
			break
		}
		ids = append(ids, fs.Arg(0))
		rest = fs.Args()[1:]
	}
	seen := map[string]bool{}
	var uniq []string
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			uniq = append(uniq, id)
		}
	}
	ids = uniq
	if (*to == "") == (*newTeam == "") {
		return fmt.Errorf("give exactly one of --to TEAM or --new LABEL, then the person ids")
	}
	if len(ids) == 0 {
		return fmt.Errorf("name the people to move (ids like p5 p7)")
	}
	ev, people, ts, err := loadAll(*event, *roster, *teams)
	if err != nil {
		return err
	}
	moved, err := engine.Move(ts, ids, *to, *newTeam, *force, ev.Config)
	if err != nil {
		return err
	}
	rep := engine.Check(people, moved, ev.Config)
	if len(rep.Errors) > 0 {
		return fmt.Errorf("that move would leave the plan unusable: %s", strings.Join(rep.Errors, "; "))
	}
	if err := writeJSON(*teams, moved, 0o600); err != nil {
		return err
	}
	fmt.Printf("Moved %d people. %d teams, %d seats free for walk-ins.\n", len(ids), len(moved), rep.OpenSeats)
	for _, w := range rep.Warnings {
		fmt.Println("warning", w)
	}
	return nil
}

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	event := fs.String("event", "event.json", "event settings")
	roster := fs.String("roster", "roster.json", "the roster")
	teams := fs.String("teams", "teams.json", "the teams")
	data := fs.String("data", "data", "where the check-in log is kept (made private)")
	listen := fs.String("listen", "127.0.0.1:8080", "address to listen on; put a TLS proxy in front (see docs/SERVE.md)")
	hosts := fs.String("host", "", "comma-separated host names this site answers to (default: localhost only)")
	passFile := fs.String("passphrase-file", "", "file holding the staff passphrase (or set HACKDESK_STAFF_PASSPHRASE); one is made and shown once if neither is given")
	expire := fs.Duration("expire", 0, "wipe the data this long after the event log began, e.g. 72h (0: never)")
	dev := fs.Bool("dev", false, "local testing over plain http: no Secure cookie")
	noSelf := fs.Bool("no-self", false, "turn off the page where people find their own team (also HACKDESK_SELF=0)")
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
	if rep := engine.Check(people, ts, ev.Config); len(rep.Errors) > 0 {
		return fmt.Errorf("the teams cannot be used: %s", strings.Join(rep.Errors, "; "))
	}
	payload, err := board.Payload(people, ts, ev.Config)
	if err != nil {
		return err
	}
	pass := strings.TrimSpace(os.Getenv("HACKDESK_STAFF_PASSPHRASE"))
	generated := false
	if *passFile != "" {
		b, err := os.ReadFile(*passFile)
		if err != nil {
			return err
		}
		pass = strings.TrimSpace(string(b))
	}
	if pass == "" {
		if pass, err = newPassphrase(); err != nil {
			return err
		}
		generated = true
	} else if len(pass) < 12 {
		return fmt.Errorf("the staff passphrase must be at least 12 characters")
	}
	var pids, tids []string
	for _, p := range people {
		pids = append(pids, p.ID)
	}
	for _, t := range ts {
		tids = append(tids, t.ID)
	}
	st, err := server.Open(*data, pids, tids, *expire)
	if err != nil {
		return err
	}
	defer st.Close()
	var hs []string
	if *hosts == "" {
		*hosts = os.Getenv("HACKDESK_HOSTS") // so a container can be set up by environment alone
	}
	for _, h := range strings.Split(*hosts, ",") {
		if h = strings.TrimSpace(h); h != "" {
			hs = append(hs, h)
		}
	}
	opts := server.Options{Page: board.BuildServer(ev.Config), Payload: payload, Passphrase: pass, Hosts: hs, Dev: *dev}
	self := !*noSelf && os.Getenv("HACKDESK_SELF") != "0"
	if self {
		opts.Directory = server.NewDirectory(people, ts)
		opts.MePage = board.BuildMe(ev.Config)
	}
	srv := server.New(st, opts)
	hsrv := &http.Server{Addr: *listen, Handler: srv.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	fmt.Printf("hackdesk serving %d people, %d teams on %s (hosts: %s).\n", len(people), len(ts), *listen, strings.Join(append([]string{}, orDefault(hs)...), ", "))
	if self {
		fmt.Println("People find their own team at /  (they type their name; it shows only their own team and marks them here). Staff sign in at /staff.")
	} else {
		fmt.Println("Self-service is off. Staff sign in at / (or /staff).")
	}
	if generated {
		fmt.Printf("\nStaff passphrase (shown once; give it to the desks by a different route):\n\n    %s\n\n", pass)
	}
	if !*dev {
		fmt.Println("Cookies are Secure: reach this over https (a TLS proxy such as Caddy), or use --dev for plain http on this machine.")
	}
	if *expire > 0 {
		go func() {
			time.Sleep(time.Until(st.Started().Add(*expire)))
			fmt.Println("Expiry reached: wiping the check-in data and stopping.")
			st.Close()
			_ = server.Wipe(*data, true)
			os.Exit(0)
		}()
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() { <-stop; _ = hsrv.Close() }()
	if err := hsrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func orDefault(hs []string) []string {
	if len(hs) == 0 {
		return []string{"localhost", "127.0.0.1", "[::1]"}
	}
	return hs
}

func cmdWipe(args []string) error {
	fs := flag.NewFlagSet("wipe", flag.ContinueOnError)
	data := fs.String("data", "data", "the check-in data folder")
	force := fs.Bool("force", false, "wipe even if a server seems to be running (after a crash)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := server.Wipe(*data, *force); err != nil {
		return err
	}
	fmt.Println("Deleted the check-in log in", *data, "(roster.json, teams.json and board files are yours to delete).")
	return nil
}

func cmdSigns(args []string) error {
	fs := flag.NewFlagSet("signs", flag.ContinueOnError)
	event := fs.String("event", "event.json", "event settings")
	teams := fs.String("teams", "teams.json", "the teams")
	out := fs.String("out", "signs.html", "where to write the signs")
	spare := fs.Int("spare", 0, "extra numbered sheets after the last team, for tables added on the day")
	twoUp := fs.Bool("two-up", false, "two signs side by side on each landscape page, to cut down the middle")
	noTheme := fs.Bool("no-theme", false, "leave the team's theme off (teams may merge or change topic on the day)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	_ = event
	var ts []model.Team
	if err := readJSON(*teams, &ts); err != nil {
		return err
	}
	if err := writeFile(*out, []byte(board.Signs(ts, board.SignOptions{Spare: *spare, TwoUp: *twoUp, NoTheme: *noTheme})), 0o644); err != nil {
		return err
	}
	n := len(ts) + *spare
	if *twoUp {
		fmt.Printf("Wrote %s: %d signs on %d pages. Print landscape, no margins, at 100%%, then cut down the dashed line. It holds no names.\n", *out, n, (n+1)/2)
	} else {
		fmt.Printf("Wrote %s: %d signs. Open it in a browser and print (landscape, no margins). It holds no names.\n", *out, n)
	}
	return nil
}
