package match

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Band is one labelled part of a printed range, such as "Borderline 200 - 239".
type Band struct {
	Label    string   `json:"label,omitempty"`
	Low      *float64 `json:"low,omitempty"`
	High     *float64 `json:"high,omitempty"`
	LowExcl  bool     `json:"low_excl,omitempty"`
	HighExcl bool     `json:"high_excl,omitempty"`
}

// Range is the parsed form of the range text printed next to a value.
type Range struct {
	Raw   string `json:"raw"`
	Bands []Band `json:"bands,omitempty"`
}

var (
	num      = `(\d+(?:\.\d+)?)`
	betweenR = regexp.MustCompile(`(?i)` + num + `\s*(?:-|–|—|to)\s*` + num)
	lessR    = regexp.MustCompile(`(?i)(<=?|≤|less\s+than|up\s*to|upto|below|upper\s+limit|not\s+more\s+than|max(?:imum)?)\s*` + num)
	greaterR = regexp.MustCompile(`(?i)(>=?|≥|greater\s+than|above|more\s+than|over|at\s+least|min(?:imum)?)\s*` + num)
	labelR   = regexp.MustCompile(`^\s*([A-Za-z][A-Za-z ./]*?)\s*[:\-=]?\s*(?:[<>≤≥]|\d|up\s*to|upto|less|greater|above|below)`)
)

func f(s string) *float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil
	}
	return &v
}

// ParseRange reads printed range text. Several parts may be joined with " | ".
func ParseRange(raw string) Range {
	r := Range{Raw: strings.TrimSpace(raw)}
	text := strings.NewReplacer("\n", "|", ";", "|", "\u00a0", " ", "\u2212", "-", "\u2010", "-", "\u2011", "-").Replace(raw)
	for _, seg := range strings.Split(text, "|") {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			continue
		}
		b := Band{}
		body := seg
		if m := labelR.FindStringSubmatch(seg); m != nil {
			lab := strings.TrimSpace(m[1])
			l := strings.ToLower(lab)
			if !keywordLabelR.MatchString(l) {
				b.Label = lab
				idx := strings.Index(seg, lab)
				body = strings.TrimLeft(seg[idx+len(lab):], " :-=")
			}
		}
		matched := false
		if m := betweenR.FindStringSubmatch(body); m != nil {
			b.Low, b.High = f(m[1]), f(m[2])
			matched = true
		} else if m := lessR.FindStringSubmatch(body); m != nil {
			b.High = f(m[2])
			b.HighExcl = m[1] == "<" || strings.HasPrefix(strings.ToLower(m[1]), "less") || strings.HasPrefix(strings.ToLower(m[1]), "below")
			matched = true
		} else if m := greaterR.FindStringSubmatch(body); m != nil {
			b.Low = f(m[2])
			b.LowExcl = m[1] == ">" || strings.HasPrefix(strings.ToLower(m[1]), "greater") || strings.HasPrefix(strings.ToLower(m[1]), "above") || strings.HasPrefix(strings.ToLower(m[1]), "more")
			matched = true
		}
		if matched {
			r.Bands = append(r.Bands, b)
		}
	}
	return r
}

var keywordLabelR = regexp.MustCompile(`^(up\s*to|upto|up|less( than)?|greater( than)?|above|below|more than|over|not more than|at least|max(imum)?|min(imum)?|upper limit|to)$`)
var normalLabelR = regexp.MustCompile(`(?i)\b(?:normal|desirable|optimal|non.?diabetic|low risk|healthy|adequate|sufficient|negative|no risk|acceptable|reference)`)
var maleR = regexp.MustCompile(`(?i)^(m|male|men|man)\b`)
var femaleR = regexp.MustCompile(`(?i)^(f|female|women|woman)\b`)

// Normal picks the band that means "in range", using sex when the range is sex-specific.
// ok=false means we cannot decide (we then show the range but set no flag).
func (r Range) Normal(sex string) (Band, bool) {
	if len(r.Bands) == 0 {
		return Band{}, false
	}
	// sex-specific
	var male, female *Band
	for i := range r.Bands {
		l := strings.TrimSpace(r.Bands[i].Label)
		if maleR.MatchString(l) {
			male = &r.Bands[i]
		}
		if femaleR.MatchString(l) {
			female = &r.Bands[i]
		}
	}
	if male != nil || female != nil {
		switch strings.ToLower(sex) {
		case "male", "m":
			if male != nil {
				return *male, true
			}
		case "female", "f":
			if female != nil {
				return *female, true
			}
		}
		return Band{}, false
	}
	if len(r.Bands) == 1 {
		return r.Bands[0], true
	}
	for _, b := range r.Bands {
		if normalLabelR.MatchString(b.Label) {
			return b, true
		}
	}
	// several unlabelled bands: take the first only if none has a label
	unl := true
	for _, b := range r.Bands {
		if b.Label != "" {
			unl = false
		}
	}
	if unl {
		return r.Bands[0], true
	}
	return Band{}, false
}

// Contains reports "low", "high" or "normal" for v against one band.
func (b Band) Position(v float64) string {
	if b.Low != nil {
		if v < *b.Low || (b.LowExcl && v <= *b.Low) {
			return "low"
		}
	}
	if b.High != nil {
		if v > *b.High || (b.HighExcl && v >= *b.High) {
			return "high"
		}
	}
	return "normal"
}

// Describe prints a band the way a person reads it.
func (b Band) Describe(unit string) string {
	round := func(p *float64) *float64 { v := math.Round(*p*1e4) / 1e4; return &v }
	if b.Low != nil {
		b.Low = round(b.Low)
	}
	if b.High != nil {
		b.High = round(b.High)
	}
	fmtv := func(p *float64) string { return strconv.FormatFloat(*p, 'f', -1, 64) }
	var s string
	switch {
	case b.Low != nil && b.High != nil:
		s = fmtv(b.Low) + " to " + fmtv(b.High)
	case b.High != nil && b.HighExcl:
		s = "below " + fmtv(b.High)
	case b.High != nil:
		s = "up to " + fmtv(b.High)
	case b.Low != nil && b.LowExcl:
		s = "above " + fmtv(b.Low)
	case b.Low != nil:
		s = "at least " + fmtv(b.Low)
	}
	if unit != "" && s != "" {
		s += " " + unit
	}
	return s
}
