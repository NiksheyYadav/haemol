// Package pdftext reads the words and their positions from a PDF that has its own text.
package pdftext

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/biomarkly/biomarkly/internal/words"
	"github.com/ledongthuc/pdf"
)

// Page holds the words of one page.
type Page struct {
	Number int
	Words  []words.Word
}

// Result is what we got from a PDF's own text.
type Result struct {
	Pages []Page
	// ScanPages lists pages with almost no text (these need OCR).
	ScanPages []int
}

const minWordsPerTextPage = 15

// Read extracts words with positions. It never panics on a broken file.
func Read(data []byte) (res Result, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("pdf could not be read: %v", r)
		}
	}()
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return res, err
	}
	n := r.NumPage()
	if n == 0 {
		return res, errors.New("pdf has no pages")
	}
	for i := 1; i <= n; i++ {
		p := r.Page(i)
		if p.V.IsNull() {
			res.ScanPages = append(res.ScanPages, i)
			res.Pages = append(res.Pages, Page{Number: i})
			continue
		}
		w, h := pageSize(p)
		texts := p.Content().Text
		ws := toWords(i, texts, w, h)
		res.Pages = append(res.Pages, Page{Number: i, Words: ws})
		if len(ws) < minWordsPerTextPage {
			res.ScanPages = append(res.ScanPages, i)
		}
	}
	return res, nil
}

func pageSize(p pdf.Page) (float64, float64) {
	mb := p.V.Key("MediaBox")
	if mb.Kind() == pdf.Array && mb.Len() == 4 {
		x0, y0, x1, y1 := mb.Index(0).Float64(), mb.Index(1).Float64(), mb.Index(2).Float64(), mb.Index(3).Float64()
		if x1-x0 > 0 && y1-y0 > 0 {
			return x1 - x0, y1 - y0
		}
	}
	return 595, 842
}

// toWords joins text runs (which can be single characters) into words.
func toWords(page int, ts []pdf.Text, w, h float64) []words.Word {
	type run struct {
		x, y, fs, width float64
		s               string
	}
	var runs []run
	for _, t := range ts {
		if strings.TrimSpace(t.S) == "" && t.S == "" {
			continue
		}
		runs = append(runs, run{t.X, t.Y, t.FontSize, t.W, t.S})
	}
	sort.SliceStable(runs, func(i, j int) bool {
		if abs(runs[i].y-runs[j].y) > 0.3*maxf(runs[i].fs, 1) {
			return runs[i].y > runs[j].y
		}
		return runs[i].x < runs[j].x
	})
	var out []words.Word
	var cur *words.Word
	var curFs, curY, lastEnd float64
	flush := func() {
		if cur != nil && strings.TrimSpace(cur.Text) != "" {
			cur.Text = strings.TrimSpace(cur.Text)
			out = append(out, *cur)
		}
		cur = nil
	}
	for _, r := range runs {
		fs := r.fs
		if fs <= 0 {
			fs = 9
		}
		width := r.width
		if width <= 0 {
			width = fs * 0.5 * float64(len([]rune(r.s)))
		}
		// split a run on spaces so cells and words stay separate
		parts := strings.Split(r.s, " ")
		x := r.x
		per := width / float64(maxi(len([]rune(r.s)), 1))
		for pi, part := range parts {
			plen := float64(len([]rune(part)))
			if part != "" {
				newWord := cur == nil || abs(r.y-curY) > 0.3*fs || x-lastEnd > 0.18*fs || pi > 0 && cur != nil && true
				if cur != nil && pi == 0 && abs(r.y-curY) <= 0.3*fs && x-lastEnd <= 0.18*fs && x-lastEnd >= -0.5*fs {
					newWord = false
				}
				if newWord {
					flush()
					cur = &words.Word{Page: page, Text: part,
						X0: x / w, X1: (x + per*plen) / w,
						Y0: 1 - (r.y+0.85*fs)/h, Y1: 1 - (r.y-0.2*fs)/h}
					curFs, curY = fs, r.y
				} else {
					cur.Text += part
					cur.X1 = (x + per*plen) / w
				}
				lastEnd = x + per*plen
			} else if cur != nil {
				// a space inside the run ends the word
				flush()
			}
			x += per * (plen + 1)
		}
		_ = curFs
	}
	flush()
	return out
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}
func maxf(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
func maxi(a, b int) int {
	if a > b {
		return a
	}
	return b
}
