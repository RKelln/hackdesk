// Package model holds the plain data shapes hackdesk reads and writes (JSON).
package model

// Person is one registrant. Keep it to what team building needs: no email, no dietary or
// accessibility needs. The importer drops those by default.
type Person struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Brief string   `json:"brief,omitempty"` // the theme or brief they chose (a Brief.ID), "" if none
	Role  string   `json:"role,omitempty"`  // optional; roles are suggestions
	With  []string `json:"with,omitempty"`  // ids of people they asked to be with
	// Closed: they, with their With people, want to stay exactly as they are. A closed group is
	// never mixed with others and is never split or merged away; others may be sent to it.
	Closed bool `json:"closed,omitempty"`
}

// Brief is a theme or problem brief people can choose.
type Brief struct {
	ID    string   `json:"id"`
	Label string   `json:"label"`
	Near  []string `json:"near,omitempty"` // other brief ids, closest first: where a thin brief folds
}

// Config is one event's settings.
type Config struct {
	Title      string  `json:"title"`
	TeamMin    int     `json:"teamMin"`
	TeamTarget int     `json:"teamTarget"`
	TeamMax    int     `json:"teamMax"`
	MergeTime  string  `json:"mergeTime,omitempty"`
	Briefs     []Brief `json:"briefs"`
}

// Team is a planned team.
type Team struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Brief    string   `json:"brief,omitempty"`    // labels of the briefs it covers
	Members  []string `json:"members"`            // person ids
	Expected int      `json:"expected,omitempty"` // named by the team but not registered
	Together bool     `json:"together,omitempty"` // a closed group: any size is fine
	Merge    []string `json:"merge,omitempty"`    // team ids, best neighbour first
	// Existing is a team formed outside hackdesk (for example by the venue). It has a headcount
	// instead of named members and can take people in.
	Existing  bool `json:"existing,omitempty"`
	Headcount int  `json:"headcount,omitempty"`
}
