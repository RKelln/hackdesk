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
	// Aliases are other spellings of the label that appear in the form export.
	Aliases []string `json:"aliases,omitempty"`
}

// Default team sizes, used when event.json leaves them out.
const (
	DefaultTeamMin   = 3
	DefaultTeamIdeal = 5
	DefaultTeamMax   = 6
)

// Config is one event's settings. Leave a size out (or 0) to get the default.
type Config struct {
	Title     string `json:"title"`
	TeamMin   int    `json:"teamMin,omitempty"`   // fewer than this here at the merge time: the team is short (default 3)
	TeamIdeal int    `json:"teamIdeal,omitempty"` // the size to aim for (default 5)
	TeamMax   int    `json:"teamMax,omitempty"`   // the largest planned team (default 6)
	// WalkInReserve is how many seats to leave open in each team when there is a choice, so
	// people who turn up without registering have somewhere to go. A team at the maximum cannot take
	// a walk-in. Leave it out for the default of 1; set 0 to fill teams to the maximum.
	WalkInReserve *int   `json:"walkInReserve,omitempty"`
	MergeTime     string `json:"mergeTime,omitempty"`
	// WalkinsToTogether says whether a walk-in may be suggested for a team that came together once it
	// has teamMin here. Leave it out for true: staff are told to ask the team first. A team that came
	// together and is short is always topped up.
	WalkinsToTogether *bool   `json:"walkinsToTogether,omitempty"`
	Briefs            []Brief `json:"briefs"`
}

// TogetherTakesWalkins reports WalkinsToTogether, true when left out.
func (c Config) TogetherTakesWalkins() bool {
	return c.WalkinsToTogether == nil || *c.WalkinsToTogether
}

// WithDefaults fills in sizes left out.
func (c Config) WithDefaults() Config {
	if c.TeamMin == 0 {
		c.TeamMin = DefaultTeamMin
	}
	if c.TeamIdeal == 0 {
		c.TeamIdeal = DefaultTeamIdeal
	}
	if c.TeamMax == 0 {
		c.TeamMax = DefaultTeamMax
	}
	return c
}

// Reserve is the walk-in reserve, never more than leaves room for a minimum-size team.
func (c Config) Reserve() int {
	r := 1
	if c.WalkInReserve != nil {
		r = *c.WalkInReserve
	}
	if r < 0 {
		r = 0
	}
	if c.TeamMax-r < c.TeamMin {
		r = c.TeamMax - c.TeamMin
	}
	return r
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
