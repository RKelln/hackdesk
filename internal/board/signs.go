package board

import (
	"fmt"
	"html"
	"strings"

	"github.com/RKelln/hackdesk/internal/model"
)

// SignOptions shapes the printed signs.
type SignOptions struct {
	// Spare adds that many numbered sheets after the last team, for tables put out on the day.
	Spare int
	// TwoUp puts two signs side by side on each landscape page, to cut down the middle: half the
	// paper, and the number is nearly as tall because a sign is taller than it is wide.
	TwoUp bool
	// NoTheme leaves the team's theme off, for days when teams merge or change topic.
	NoTheme bool
}

// Signs returns a printable page: one sign per team with its number in very large type and its theme
// under it, to stand on the table. It holds no names.
func Signs(teams []model.Team, o SignOptions) string {
	var sb strings.Builder
	sb.WriteString(`<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><title>Table signs</title><style>
@page { size: landscape; margin: 0; }
* { box-sizing: border-box; }
body { margin: 0; font-family: system-ui, sans-serif; color: #111; }
.page, .sign { page-break-after: always; break-after: page; }
.page { height: 100vh; width: 100vw; display: flex; }
.sign { height: 100vh; width: 100vw; display: flex; flex-direction: column; align-items: center; justify-content: center; text-align: center; padding: 4vh 6vw; }
.page .sign { width: 50vw; padding: 4vh 2vw; page-break-after: auto; break-after: auto; }
.page .sign + .sign { border-left: 1px dashed #aaa; }
.word { font-size: 9vw; letter-spacing: .15em; text-transform: uppercase; }
.num { font-size: 52vh; line-height: 1; font-weight: 800; }
.theme { font-size: 5vw; max-width: 90vw; }
.page .word { font-size: 8vw; margin-bottom: 2vh; }
.page .num { font-size: 33vw; }
.page .theme { font-size: 2.8vw; max-width: 44vw; margin-top: 2vh; }
@media screen { .sign, .page { border-bottom: 4px dashed #999; } .page .sign { border-bottom: 0; } }
</style></head><body>
`)
	type sign struct {
		n     int
		theme string
	}
	var all []sign
	max := 0
	for i, t := range teams {
		n := i + 1
		fmt.Sscanf(t.ID, "t%d", &n)
		if n > max {
			max = n
		}
		theme := t.Brief
		if o.NoTheme {
			theme = ""
		}
		all = append(all, sign{n, theme})
	}
	for i := 1; i <= o.Spare; i++ {
		all = append(all, sign{max + i, ""})
	}
	one := func(s sign) {
		fmt.Fprintf(&sb, `<section class="sign"><div class="word">Team</div><div class="num">%d</div>`, s.n)
		if s.theme != "" {
			fmt.Fprintf(&sb, `<div class="theme">%s</div>`, html.EscapeString(s.theme))
		}
		sb.WriteString("</section>")
	}
	if o.TwoUp {
		for i := 0; i < len(all); i += 2 {
			sb.WriteString(`<div class="page">`)
			one(all[i])
			if i+1 < len(all) {
				one(all[i+1])
			}
			sb.WriteString("</div>\n")
		}
	} else {
		for _, s := range all {
			one(s)
			sb.WriteString("\n")
		}
	}
	sb.WriteString("</body></html>\n")
	return sb.String()
}
