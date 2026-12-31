package pdftext

import (
	"errors"
	"math"
	"strings"

	"github.com/ledongthuc/pdf"
)

// Many lab systems put a page's text inside form blocks ("Form XObjects"), often
// several levels deep, and cut one long page into printed pages with clip windows.
// The library's own Content() does not open those blocks, so we walk them here.

// Limits that stop a hostile file from using the server up.
const (
	maxFormDepth = 12
	maxForms     = 3000    // blocks opened for one page
	maxGlyphs    = 200_000 // characters on one page
	maxOps       = 2_000_000
)

var errTooMuch = errors.New("a page in this pdf holds too much text")

type mat [6]float64 // a b c d e f, as in a PDF "cm"

var identity = mat{1, 0, 0, 1, 0, 0}

func (m mat) mul(n mat) mat {
	return mat{
		m[0]*n[0] + m[1]*n[2], m[0]*n[1] + m[1]*n[3],
		m[2]*n[0] + m[3]*n[2], m[2]*n[1] + m[3]*n[3],
		m[4]*n[0] + m[5]*n[2] + n[4], m[4]*n[1] + m[5]*n[3] + n[5],
	}
}

func (m mat) at(x, y float64) (float64, float64) {
	return x*m[0] + y*m[2] + m[4], x*m[1] + y*m[3] + m[5]
}

type window struct{ x0, y0, x1, y1 float64 }

var everything = window{math.Inf(-1), math.Inf(-1), math.Inf(1), math.Inf(1)}

func (w window) and(o window) window {
	return window{math.Max(w.x0, o.x0), math.Max(w.y0, o.y0), math.Min(w.x1, o.x1), math.Min(w.y1, o.y1)}
}

func (w window) has(x, y float64) bool { return x >= w.x0 && x <= w.x1 && y >= w.y0 && y <= w.y1 }

// box is where a rectangle lands on the page (its outer bounds if it is turned).
func (m mat) box(x0, y0, x1, y1 float64) window {
	w := window{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	for _, p := range [4][2]float64{{x0, y0}, {x1, y0}, {x0, y1}, {x1, y1}} {
		x, y := m.at(p[0], p[1])
		w = window{math.Min(w.x0, x), math.Min(w.y0, y), math.Max(w.x1, x), math.Max(w.y1, y)}
	}
	return w
}

// face is a font with its widths and its code-to-text table.
type face struct {
	enc     pdf.TextEncoding
	table   codeTable // used first when the font needs one
	twoByte bool
	font    pdf.Font
	wide    map[int]float64 // two-byte fonts: width by code
	dw      float64
}

func newFace(v pdf.Value) *face {
	f := &face{font: pdf.Font{V: v}, dw: 1000}
	f.enc = f.font.Encoder()
	if v.Key("Subtype").Name() == "Type0" || v.Key("Encoding").Kind() == pdf.Null {
		f.table = readCodeTable(v.Key("ToUnicode"))
	}
	if v.Key("Subtype").Name() != "Type0" {
		return f
	}
	f.twoByte = true
	d := v.Key("DescendantFonts").Index(0)
	if d.Key("DW").Kind() != pdf.Null {
		f.dw = d.Key("DW").Float64()
	}
	f.wide = map[int]float64{}
	ws := d.Key("W") // "first [w w w]" or "first last w"
	for i := 0; i+1 < ws.Len(); {
		first := int(ws.Index(i).Int64())
		if list := ws.Index(i + 1); list.Kind() == pdf.Array {
			for k := 0; k < list.Len(); k++ {
				f.wide[first+k] = list.Index(k).Float64()
			}
			i += 2
			continue
		}
		last, w := int(ws.Index(i+1).Int64()), ws.Index(i+2).Float64()
		for c := first; c <= last && c-first < 1<<16; c++ {
			f.wide[c] = w
		}
		i += 3
	}
	return f
}

// each calls do for every character code in a shown string.
func (f *face) each(raw string, do func(text string, width float64, space bool)) {
	if f == nil {
		return
	}
	step := 1
	if f.twoByte {
		step = 2
	}
	for i := 0; i+step <= len(raw); i += step {
		code := raw[i : i+step]
		text, ok := f.table[code]
		if !ok && f.table != nil && f.twoByte {
			text = "\ufffd" // not in the table: say so, never guess
		} else if !ok && f.enc != nil {
			text = f.enc.Decode(code)
		}
		if f.twoByte {
			c := int(code[0])<<8 | int(code[1])
			w, ok := f.wide[c]
			if !ok {
				w = f.dw
			}
			do(text, w, false)
			continue
		}
		do(text, f.font.Width(int(code[0])), code[0] == ' ')
	}
}

type state struct {
	ctm, tm, tlm            mat
	tc, tw, th, tl, tfs, ts float64
	face                    *face
	clip                    window
}

type walker struct {
	out   []pdf.Text
	forms int
	ops   int
}

// pageTexts returns every visible character on a page, in page coordinates.
func pageTexts(p pdf.Page) []pdf.Text {
	c := p.V.Key("Contents")
	if c.Kind() == pdf.Null {
		return nil
	}
	w := &walker{}
	w.run(c, p.Resources(), state{ctm: identity, tm: identity, tlm: identity, th: 1, clip: everything}, 0)
	return w.out
}

func (w *walker) show(g *state, raw string) {
	g.face.each(raw, func(text string, width float64, space bool) {
		m := mat{g.tfs * g.th, 0, 0, g.tfs, 0, g.ts}.mul(g.tm).mul(g.ctm)
		adv := width / 1000
		if g.clip.has(m.at(adv/2, 0.25)) { // the middle of the character
			if len(w.out) >= maxGlyphs {
				panic(errTooMuch)
			}
			w.out = append(w.out, pdf.Text{FontSize: math.Hypot(m[2], m[3]), X: m[4], Y: m[5], W: adv * m[0], S: strings.TrimRight(text, "\x00")})
		}
		tx := adv*g.tfs + g.tc
		if space {
			tx += g.tw
		}
		g.tm = mat{1, 0, 0, 1, tx * g.th, 0}.mul(g.tm)
	})
}

func (w *walker) run(stream, res pdf.Value, g state, depth int) {
	fonts := map[string]*face{}
	var saved []state
	var path *window // the one rectangle drawn since the last paint
	shapes, clipNext := 0, false
	newline := func(tx, ty float64) {
		g.tlm = mat{1, 0, 0, 1, tx, ty}.mul(g.tlm)
		g.tm = g.tlm
	}
	pdf.Interpret(stream, func(stk *pdf.Stack, op string) {
		if w.ops++; w.ops > maxOps {
			panic(errTooMuch)
		}
		args := make([]pdf.Value, stk.Len())
		for i := len(args) - 1; i >= 0; i-- {
			args[i] = stk.Pop()
		}
		num := func(i int) float64 {
			if i < len(args) {
				return args[i].Float64()
			}
			return 0
		}
		six := func() mat { return mat{num(0), num(1), num(2), num(3), num(4), num(5)} }
		switch op {
		case "q":
			if len(saved) < 1000 {
				saved = append(saved, g)
			}
		case "Q":
			if n := len(saved) - 1; n >= 0 {
				g, saved = saved[n], saved[:n]
			}
		case "cm":
			if len(args) == 6 {
				g.ctm = six().mul(g.ctm)
			}

		// Clip windows. Only a plain rectangle is used; any other shape is ignored,
		// so text is never lost because of a shape we do not understand.
		case "re":
			b := g.ctm.box(num(0), num(1), num(0)+num(2), num(1)+num(3))
			path = &b
			shapes++
		case "m":
			shapes++
		case "l", "c", "v", "y":
			shapes += 2
		case "W", "W*":
			clipNext = true
		case "n", "f", "F", "f*", "S", "s", "B", "B*", "b", "b*":
			if clipNext && shapes == 1 && path != nil {
				g.clip = g.clip.and(*path)
			}
			path, shapes, clipNext = nil, 0, false

		case "Do":
			if len(args) != 1 || depth >= maxFormDepth {
				return
			}
			x := res.Key("XObject").Key(args[0].Name())
			if x.Kind() != pdf.Stream || x.Key("Subtype").Name() != "Form" {
				return
			}
			if w.forms++; w.forms > maxForms {
				panic(errTooMuch)
			}
			in := g
			if m := x.Key("Matrix"); m.Len() == 6 {
				var f mat
				for i := range f {
					f[i] = m.Index(i).Float64()
				}
				in.ctm = f.mul(g.ctm)
			}
			if b := x.Key("BBox"); b.Len() == 4 {
				in.clip = in.clip.and(in.ctm.box(b.Index(0).Float64(), b.Index(1).Float64(), b.Index(2).Float64(), b.Index(3).Float64()))
			}
			r := x.Key("Resources")
			if r.Kind() == pdf.Null {
				r = res
			}
			w.run(x, r, in, depth+1)

		case "BT":
			g.tm, g.tlm = identity, identity
		case "Tf":
			if len(args) == 2 {
				name := args[0].Name()
				f, ok := fonts[name]
				if !ok {
					f = newFace(res.Key("Font").Key(name))
					fonts[name] = f
				}
				g.face, g.tfs = f, num(1)
			}
		case "Tc":
			g.tc = num(0)
		case "Tw":
			g.tw = num(0)
		case "Tz":
			g.th = num(0) / 100
		case "TL":
			g.tl = num(0)
		case "Ts":
			g.ts = num(0)
		case "Tm":
			if len(args) == 6 {
				g.tm = six()
				g.tlm = g.tm
			}
		case "TD":
			g.tl = -num(1)
			newline(num(0), num(1))
		case "Td":
			newline(num(0), num(1))
		case "T*":
			newline(0, -g.tl)
		case "\"":
			if len(args) == 3 {
				g.tw, g.tc = num(0), num(1)
				newline(0, -g.tl)
				w.show(&g, args[2].RawString())
			}
		case "'":
			if len(args) == 1 {
				newline(0, -g.tl)
				w.show(&g, args[0].RawString())
			}
		case "Tj":
			if len(args) == 1 {
				w.show(&g, args[0].RawString())
			}
		case "TJ":
			if len(args) != 1 {
				return
			}
			for i := 0; i < args[0].Len(); i++ {
				if v := args[0].Index(i); v.Kind() == pdf.String {
					w.show(&g, v.RawString())
				} else {
					g.tm = mat{1, 0, 0, 1, -v.Float64() / 1000 * g.tfs * g.th, 0}.mul(g.tm)
				}
			}
		}
	})
}
