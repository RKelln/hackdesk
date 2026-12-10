package board

import (
	"fmt"
	"html"
	"strings"

	"github.com/RKelln/hackdesk/internal/model"
)

// Signs returns a printable page: one sheet per team with its number in very large type and its theme
// under it, to stand on the table. It holds no names. spare adds that many numbered sheets after the
// last team, for tables put out on the day.
func Signs(teams []model.Team, spare int) string {
	var sb strings.Builder
	sb.WriteString(`<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><title>Table signs</title><style>
@page { size: landscape; margin: 0; }
* { box-sizing: border-box; }
body { margin: 0; font-family: system-ui, sans-serif; color: #111; }
.sign { height: 100vh; width: 100vw; page-break-after: always; break-after: page; display: flex; flex-direction: column; align-items: center; justify-content: center; text-align: center; padding: 4vh 6vw; }
.word { font-size: 9vw; letter-spacing: .15em; text-transform: uppercase; }
.num { font-size: 52vh; line-height: 1; font-weight: 800; }
.theme { font-size: 5vw; max-width: 90vw; }
.note { font-size: 2.4vw; color: #555; margin-top: 3vh; }
@media screen { .sign { border-bottom: 4px dashed #999; } }
</style></head><body>
`)
	one := func(n int, theme string, note string) {
		fmt.Fprintf(&sb, `<section class="sign"><div class="word">Team</div><div class="num">%d</div>`, n)
		if theme != "" {
			fmt.Fprintf(&sb, `<div class="theme">%s</div>`, html.EscapeString(theme))
		}
		if note != "" {
			fmt.Fprintf(&sb, `<div class="note">%s</div>`, html.EscapeString(note))
		}
		sb.WriteString("</section>\n")
	}
	max := 0
	for i, t := range teams {
		n := i + 1
		fmt.Sscanf(t.ID, "t%d", &n)
		if n > max {
			max = n
		}
		one(n, t.Brief, "")
	}
	for i := 1; i <= spare; i++ {
		one(max+i, "", "")
	}
	sb.WriteString("</body></html>\n")
	return sb.String()
}
