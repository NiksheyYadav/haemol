// Package words turns positioned words (from a PDF's own text, or from OCR)
// into table rows. It is pure code and works the same for every source.
package words

import (
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/biomarkly/biomarkly/internal/catalog"
	"github.com/biomarkly/biomarkly/internal/match"
)

// Word is one printed word with its place on the page (fractions 0..1, y grows downward).
type Word struct {
	Page           int
	X0, Y0, X1, Y1 float64
	Text           string
}

type cell struct {
	text           string
	x0, x1, y0, y1 float64
}

type line struct {
	page  int
	yc    float64
	cells []cell
}

func (l line) text() string {
	var p []string
	for _, c := range l.cells {
		p = append(p, c.text)
	}
	return strings.Join(p, " ")
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	return s[len(s)/2]
}

// groupLines clusters words into lines and splits each line into cells at wide gaps.
func groupLines(ws []Word) []line {
	byPage := map[int][]Word{}
	var pages []int
	for _, w := range ws {
		if strings.TrimSpace(w.Text) == "" {
			continue
		}
		if _, ok := byPage[w.Page]; !ok {
			pages = append(pages, w.Page)
		}
		byPage[w.Page] = append(byPage[w.Page], w)
	}
	sort.Ints(pages)
	var out []line
	for _, p := range pages {
		pw := byPage[p]
		var hs, cws []float64
		for _, w := range pw {
			hs = append(hs, w.Y1-w.Y0)
			if n := len([]rune(w.Text)); n > 0 {
				cws = append(cws, (w.X1-w.X0)/float64(n))
			}
		}
		mh, mcw := median(hs), median(cws)
		if mh <= 0 {
			mh = 0.01
		}
		if mcw <= 0 {
			mcw = 0.006
		}
		sort.Slice(pw, func(i, j int) bool { return (pw[i].Y0+pw[i].Y1)/2 < (pw[j].Y0+pw[j].Y1)/2 })
		var cur []Word
		var curY float64
		flush := func() {
			if len(cur) == 0 {
				return
			}
			sort.Slice(cur, func(i, j int) bool { return cur[i].X0 < cur[j].X0 })
			l := line{page: p, yc: curY}
			var c *cell
			for _, w := range cur {
				if c != nil && w.X0-c.x1 <= 2.2*mcw {
					c.text += " " + w.Text
					if w.X1 > c.x1 {
						c.x1 = w.X1
					}
					if w.Y0 < c.y0 {
						c.y0 = w.Y0
					}
					if w.Y1 > c.y1 {
						c.y1 = w.Y1
					}
					continue
				}
				if c != nil {
					l.cells = append(l.cells, *c)
				}
				c = &cell{text: w.Text, x0: w.X0, x1: w.X1, y0: w.Y0, y1: w.Y1}
			}
			if c != nil {
				l.cells = append(l.cells, *c)
			}
			out = append(out, l)
			cur = nil
		}
		for _, w := range pw {
			yc := (w.Y0 + w.Y1) / 2
			if len(cur) > 0 && abs(yc-curY) > 0.55*mh {
				flush()
			}
			if len(cur) == 0 {
				curY = yc
			} else {
				curY = (curY*float64(len(cur)) + yc) / float64(len(cur)+1)
			}
			cur = append(cur, w)
		}
		flush()
	}
	return out
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

type role int

const (
	roleOther role = iota
	roleName
	roleResult
	roleUnit
	roleRange
	roleFlag
)

var roleWords = []struct {
	r  role
	re *regexp.Regexp
}{
	{roleRange, regexp.MustCompile(`(?i)reference|ref\.?\s*range|ref\.?\s*interval|normal\s*(range|value)|biological|expected|bio\.?\s*ref`)},
	{roleResult, regexp.MustCompile(`(?i)^(result|results|value|observed|observed\s*value|your\s*value|result\s*value|reading|test\s*result)\b`)},
	{roleUnit, regexp.MustCompile(`(?i)^(unit|units|uom)\b`)},
	{roleFlag, regexp.MustCompile(`(?i)^(flag|flags|status|remark|remarks|indicator|h/l)\b`)},
	{roleName, regexp.MustCompile(`(?i)^(test|tests|test\s*name|investigation|investigations|parameter|parameters|analyte|test\s*description|description|particulars|name\s*of\s*test)\b`)},
}

func roleOf(text string) role {
	for _, rw := range roleWords {
		if rw.re.MatchString(strings.TrimSpace(text)) {
			return rw.r
		}
	}
	return roleOther
}

type header struct {
	cols []struct {
		r  role
		x0 float64
	}
}

func detectHeader(l line) (header, bool) {
	var h header
	have := map[role]bool{}
	for _, c := range l.cells {
		r := roleOf(c.text)
		h.cols = append(h.cols, struct {
			r  role
			x0 float64
		}{r, c.x0})
		if r != roleOther {
			have[r] = true
		}
	}
	// A header needs a result column and at least one of range or unit, and a name column.
	if have[roleResult] && (have[roleRange] || have[roleUnit]) && have[roleName] {
		return h, true
	}
	return h, false
}

const colTol = 0.018

func (h header) zoneOf(c cell) role {
	cx := (c.x0 + c.x1) / 2
	best := roleOther
	for i, col := range h.cols {
		lo := col.x0 - colTol
		hi := 2.0
		if i+1 < len(h.cols) {
			hi = h.cols[i+1].x0 - colTol
		}
		if i == 0 {
			lo = -1
		}
		// left-aligned data starts in its zone; use left edge first, centre as tie-break
		if c.x0 >= lo && c.x0 < hi {
			return col.r
		}
		if cx >= lo && cx < hi {
			best = col.r
		}
	}
	return best
}

var upperRe = regexp.MustCompile(`^[^a-z]*$`)

func hasLetters(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

func unionBox(page int, cs []cell) match.Box {
	b := match.Box{Page: page, X0: 2, Y0: 2}
	for _, c := range cs {
		if c.x0 < b.X0 {
			b.X0 = c.x0
		}
		if c.y0 < b.Y0 {
			b.Y0 = c.y0
		}
		if c.x1 > b.X1 {
			b.X1 = c.x1
		}
		if c.y1 > b.Y1 {
			b.Y1 = c.y1
		}
	}
	return b
}

// Lines that describe how a test was done. They are never part of a test's name.
var methodRe = regexp.MustCompile(`(?i)^\s*(method|methodology|machine|instrument|analy[sz]er|equipment|technology|technique|principle|specimen|sample\s*type|kit)\s*(name|used)?\s*[:\-]`)

// Row titles used in advice tables ("Deficiency <20", "First trimester 0.1 - 2.5"), not tests.
var adviceRe = regexp.MustCompile(`(?i)^\W*(very |extreme|moderate|low|high|normal|borderline|desirable|optimal|near|deficien|insufficien|sufficien|toxic|(pre)?-?diabet|impaired|(first|second|third|1st|2nd|3rd) trimester|pregnan|adults?\b|child|infant|newborn|(fe)?males?\b|(wo)?men\b|age\b|risk|category|stage|grade|(non-?)?smoker)`)

// Titles over the columns of an advice table ("Adult", "Male"), not results.
var groupRe = regexp.MustCompile(`(?i)^\W*(adults?|child(ren)?|p(a)?ediatric|(fe)?males?|(wo)?men)\b`)

var titreRe = regexp.MustCompile(`^\s*[<>≤≥]?\s*1\s*:\s*\d+`)
var limitRe = regexp.MustCompile(`^\s*(?:[<>≤≥]=?\s*\d|\d+(?:\.\d+)?\s*(?:-|–|—)\s*\d)`)
var urineRe = regexp.MustCompile(`(?i)(?:sample|specimen)\s*(?:type)?\s*:?\s*:?\s*(urine)?\b`)

// nearest puts every cell in the column whose title starts closest to it. Some
// pages are printed a little smaller than their titles, so values drift left.
func (h header) nearest(cs []cell) map[role][]string {
	out := map[role][]string{}
	for i, c := range cs {
		best, d := roleOther, 0.085
		for _, col := range h.cols {
			if g := abs(c.x0 - col.x0); g < d {
				best, d = col.r, g
			}
		}
		if i == 0 && best == roleOther {
			best = roleName
		}
		if best == roleOther {
			return nil
		}
		out[best] = append(out[best], c.text)
	}
	return out
}

// heading is a line with only text in the name column: a section title or half a name.
type heading struct {
	text   string
	x0, yc float64
	page   int
}

// joins reports whether the heading is the first half of the name printed under it.
func (p heading) joins(name string, l line) bool {
	if p.text == "" || p.page != l.page || upperRe.MatchString(p.text) && !upperRe.MatchString(name) {
		return false
	}
	both, alone := catalog.Lookup(p.text+" "+name), catalog.Lookup(name)
	if both != nil && both != alone {
		return true
	}
	if alone != nil {
		return false
	}
	first := l.cells[0]
	return abs(first.x0-p.x0) < 0.004 && l.yc-p.yc < 1.75*(first.y1-first.y0)
}

// wordFits keeps sentences out: a word result is short, except in a blood smear.
func wordFits(name, result string, urine bool) bool {
	if len(result) <= 22 {
		return true
	}
	e := match.WordGuide(name, result, urine)
	return len(result) <= 60 && e != nil && e.ID == "smear"
}

// Extract reads rows from positioned words.
func Extract(ws []Word, source string) []match.Row {
	rows, _ := ExtractAll(ws, source)
	return rows
}

// ExtractAll also returns the rows whose result is not a single number, such as
// "Negative" or "1-2".
func ExtractAll(ws []Word, source string) ([]match.Row, []match.Row) {
	lines := groupLines(ws)
	var rows []match.Row
	var wordRows []match.Row
	seen := map[string]bool{}
	titles := map[int]float64{} // where the column titles are on each page
	for _, l := range lines {
		if _, ok := detectHeader(l); ok {
			if _, had := titles[l.page]; !had {
				titles[l.page] = l.yc
			}
		}
	}
	urine := false
	var hdr header
	haveHdr := false
	var pending heading
	var last *match.Row
	for _, l := range lines {
		if m := urineRe.FindStringSubmatch(l.text()); m != nil && strings.Contains(l.text(), ":") {
			urine = m[1] != ""
		}
		if h, ok := detectHeader(l); ok {
			hdr, haveHdr = h, true
			pending, last = heading{}, nil
			continue
		}
		if !haveHdr {
			if r, ok := inlineRow(l, source); ok {
				r.Urine = urine
				rows = append(rows, r)
			}
			continue
		}
		// skip lines with a cell that spans several columns (paragraphs, notes)
		spans := false
		for _, c := range l.cells {
			n := 0
			for i, col := range hdr.cols {
				hi := 2.0
				if i+1 < len(hdr.cols) {
					hi = hdr.cols[i+1].x0
				}
				if c.x0 < col.x0 && c.x1 > hi {
					n++
				}
			}
			if len(hdr.cols) >= 3 && c.x1-c.x0 > 0.55 {
				n = 2
			}
			if n >= 1 && len(l.cells) == 1 && c.x1-c.x0 > 0.45 {
				spans = true
			}
		}
		texts := map[role][]string{}
		var used []cell
		advice := false // a limit printed in the name column: a row of an advice table
		for _, c := range l.cells {
			r := hdr.zoneOf(c)
			if r == roleName && len(texts[r]) > 0 && limitRe.MatchString(c.text) {
				advice = true
			}
			texts[r] = append(texts[r], c.text)
			used = append(used, c)
		}
		if len(texts[roleName]) > 1 && !match.ParseResult(strings.Join(texts[roleResult], " ")).OK {
			if n := hdr.nearest(l.cells); n != nil && len(n[roleName]) == 1 && len(n[roleResult]) == 1 {
				texts, advice = n, false
			}
		}
		name := strings.Join(texts[roleName], " ")
		result := strings.Join(texts[roleResult], " ")
		rangeT := strings.Join(texts[roleRange], " ")
		unit := strings.Join(texts[roleUnit], " ")
		flag := strings.Join(texts[roleFlag], " ")
		if spans {
			pending = heading{}
			continue
		}
		if methodRe.MatchString(name) && result == "" {
			name = "" // the line may still hold the next part of a range
			if rangeT == "" {
				continue
			}
		}
		res := match.ParseResult(result)
		known := name != "" && catalog.Lookup(name) != nil
		if advice || name != "" && !hasLetters(name) || !known && adviceRe.MatchString(name) && result != "" {
			pending, last = heading{}, nil
			continue
		}
		if name != "" && result != "" && match.IsWord(result) && wordFits(name, result, urine) {
			// The patient's details stand above the column titles. They are not tests.
			below := l.yc > titles[l.page] && !strings.Contains(name, ":") && (!strings.Contains(result, ":") || titreRe.MatchString(result))
			e := match.WordGuide(name, result, urine)
			key := name // "RBC" can stand in the smear and again in the urine test
			if e != nil {
				key += "/" + e.ID
			}
			if below && (rangeT != "" || unit != "" || e != nil) && !groupRe.MatchString(result) && !seen[key] {
				seen[key] = true
				wordRows = append(wordRows, match.Row{Name: name, Result: result, Unit: unit, Range: rangeT, Box: unionBox(l.page, used), Source: source, Urine: urine})
			}
			pending, last = heading{}, nil
			continue
		}
		switch {
		case !match.IsWord(result) && (name != "" || pending.text != ""):
			if name == "" {
				name = pending.text
			} else if pending.joins(name, l) {
				name = pending.text + " " + name
			}
			r := match.Row{Name: name, Result: result, Unit: unit, Range: rangeT, Flag: flag, Box: unionBox(l.page, used), Source: source, Urine: urine}
			rows = append(rows, r)
			last = &rows[len(rows)-1]
			pending = heading{}
		case !res.OK && name == "" && rangeT != "" && last != nil && l.page == last.Box.Page:
			// continuation line of a banded range, e.g. "Borderline 200 - 239"
			last.Range += " | " + rangeT
			last.Box = unionBoxWith(last.Box, unionBox(l.page, used))
		case !res.OK && name != "" && result == "" && hasLetters(name):
			if last != nil && l.page == last.Box.Page && len(name) < 40 && strings.Count(last.Name, "(") > strings.Count(last.Name, ")") && strings.Contains(name, ")") {
				last.Name += " " + name // "HS-CRP (HIGH SENSITIVITY C-REACTIVE" + "PROTEIN)"
				last.Box = unionBoxWith(last.Box, unionBox(l.page, used))
				continue
			}
			if upperRe.MatchString(name) || strings.HasSuffix(name, ":") {
				pending = heading{} // section title, e.g. "LIPID PROFILE"
			} else {
				pending = heading{name, l.cells[0].x0, l.yc, l.page} // possibly the first half of a wrapped name
			}
			last = nil
		default:
			// notes, comments, footers: ignore
		}
	}
	return rows, wordRows
}

func unionBoxWith(a, b match.Box) match.Box {
	if b.X0 < a.X0 {
		a.X0 = b.X0
	}
	if b.Y0 < a.Y0 {
		a.Y0 = b.Y0
	}
	if b.X1 > a.X1 {
		a.X1 = b.X1
	}
	if b.Y1 > a.Y1 {
		a.Y1 = b.Y1
	}
	return a
}

var inlineRe = regexp.MustCompile(`^\s*([A-Za-z][A-Za-z0-9 ()/%.,&+-]{1,60}?)\s*[:=]\s*([<>]?\s*\d[\d,]*(?:\.\d+)?)\s*([A-Za-z%µμ/^0-9.*]{0,16})?\s*(?:\(?\s*(?:ref(?:erence)?\.?|normal)?\s*:?\s*([<>]?=?\s*\d[\d.]*\s*(?:-|–|to)\s*\d[\d.]*|[<>]=?\s*\d[\d.]*)\s*\)?)?`)

// inlineRow handles reports without a table header, like "Hemoglobin: 14.2 g/dL (13.0 - 17.0)".
// To avoid picking up decoys (age, ids), only names that are in the catalog are accepted.
func inlineRow(l line, source string) (match.Row, bool) {
	t := l.text()
	m := inlineRe.FindStringSubmatch(t)
	if m == nil {
		// cell form: name | value | unit | range with no header
		if len(l.cells) >= 2 && catalog.Lookup(l.cells[0].text) != nil && match.ParseResult(l.cells[1].text).OK {
			r := match.Row{Name: l.cells[0].text, Result: l.cells[1].text, Box: unionBox(l.page, l.cells), Source: source}
			if len(l.cells) >= 3 && match.LooksLikeUnit(l.cells[2].text) {
				r.Unit = l.cells[2].text
				if len(l.cells) >= 4 {
					r.Range = l.cells[3].text
				}
			} else if len(l.cells) >= 3 {
				r.Range = l.cells[2].text
			}
			return r, true
		}
		return match.Row{}, false
	}
	if catalog.Lookup(m[1]) == nil {
		return match.Row{}, false
	}
	return match.Row{Name: strings.TrimSpace(m[1]), Result: m[2], Unit: m[3], Range: m[4], Box: unionBox(l.page, l.cells), Source: source}, true
}
