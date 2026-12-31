package words

import (
	"fmt"
	"strings"
)

// Lines shows how the words were grouped into lines and cells (developer tool).
func Lines(ws []Word) []string {
	var out []string
	for _, l := range groupLines(ws) {
		var p []string
		for _, c := range l.cells {
			p = append(p, fmt.Sprintf("[%.3f-%.3f %q]", c.x0, c.x1, c.text))
		}
		_, h := detectHeader(l)
		out = append(out, fmt.Sprintf("p%d y%.3f h=%v %s", l.page, l.yc, h, strings.Join(p, " ")))
	}
	return out
}
