package match

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/biomarkly/biomarkly/internal/know"
)

// Guide returns the guide entry for this result, or nil if the guide has none.
func (o Observation) Guide() *know.Entry {
	if e := know.ByID(o.Code); e != nil {
		return e
	}
	if o.Text != "" {
		return know.LookupWord(o.RawName, o.Panel == "Urine")
	}
	return know.Lookup(o.RawName, o.Panel == "Urine")
}

var (
	spanRe  = regexp.MustCompile(`^\s*[<>≤≥]?\s*(\d+(?:\.\d+)?)\s*(?:-|–|—|to)\s*(\d+(?:\.\d+)?)(?:\D|$)`)
	titreRe = regexp.MustCompile(`(?i)^\s*(<|>|≤|≥|less than|up ?to)?\s*=?\s*1\s*:\s*(\d+)`)
	plusRe  = regexp.MustCompile(`^\s*(\d\s*\++|\++)`)
	negRe   = regexp.MustCompile(`(?i)^\W*(negative|neg|nil|none|absent|not[ -]?(detected|seen|found|present|reactive)|non[ -]?reactive|no\b)`)
	posRe   = regexp.MustCompile(`(?i)^\W*(positive|pos|reactive|present|detected|trace|weak|\+)`)
)

// IsNegative reports whether a word result says that nothing was found.
func IsNegative(text string) bool { return negRe.MatchString(text) }

// IsWord reports whether a result is not one single number: a word ("Negative"),
// a span ("1-2"), a titre ("1:80") or plus signs ("2+").
func IsWord(result string) bool {
	return !ParseResult(result).OK || spanRe.MatchString(result) || titreRe.MatchString(result) || plusRe.MatchString(result)
}

// compareText says how a word result stands against what the lab printed as expected.
func compareText(text, want, sex string) string {
	if strings.TrimSpace(want) == "" {
		return "unknown"
	}
	if t, w := titreRe.FindStringSubmatch(text), titreRe.FindStringSubmatch(want); t != nil && w != nil {
		a, _ := strconv.Atoi(t[2])
		b, _ := strconv.Atoi(w[2])
		strict := w[1] == "<" || strings.EqualFold(w[1], "less than")
		if a < b || a == b && (!strict || t[1] == "<") {
			return "normal"
		}
		return "high"
	}
	band, haveBand := ParseRange(want).Normal(sex)
	neg, wantNeg := negRe.MatchString(text), negRe.MatchString(want)
	if s := spanRe.FindStringSubmatch(text); s != nil {
		if haveBand && !wantNeg {
			hi, _ := strconv.ParseFloat(s[2], 64)
			return band.Position(hi)
		}
		if wantNeg {
			return "differs"
		}
		return "unknown"
	}
	switch {
	case wantNeg && neg:
		return "normal"
	case wantNeg:
		return "differs"
	case neg && haveBand:
		if band.Position(0) == "normal" {
			return "normal"
		}
		return "unknown"
	case haveBand || strings.ContainsAny(want, "0123456789"):
		return "unknown"
	case neg || posRe.MatchString(text) && !posRe.MatchString(want):
		return "differs"
	}
	// plain words, such as a colour: one shared word is enough ("Yellow", "Pale Yellow")
	have := map[string]bool{}
	for _, w := range strings.Fields(textNorm(want)) {
		have[w] = true
	}
	for _, w := range strings.Fields(textNorm(text)) {
		if have[w] {
			return "normal"
		}
	}
	return "differs"
}

func textNorm(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !(r >= 'a' && r <= 'z') }), " ")
}

// BuildText interprets a row whose result is a word, a span or a titre.
func BuildText(row Row, sex string) (Observation, bool) {
	text := strings.Join(strings.Fields(row.Result), " ")
	name := strings.TrimSpace(row.Name)
	if text == "" || name == "" || len(text) > 60 {
		return Observation{}, false
	}
	o := Observation{
		RawName: name, DisplayName: name, Panel: "Other", Text: text, PrintedValue: text, PrintedUnit: strings.TrimSpace(row.Unit),
		RangeRaw: strings.TrimSpace(row.Range), RangeSource: "none", Box: row.Box, Source: row.Source, Confidence: baseConf(row.Source),
	}
	o.Unit = o.PrintedUnit
	if e := know.LookupWord(name, row.Urine); e != nil {
		o.Panel = e.Group
		o.Confidence += 0.1
	} else {
		if row.Urine {
			o.Panel = "Urine"
		}
		o.Notes = append(o.Notes, notKnown)
	}
	o.Flag = compareText(text, o.RangeRaw, sex)
	if o.RangeRaw != "" {
		o.RangeSource, o.RangeText = "lab", o.RangeRaw
		o.Confidence += 0.1
	}
	return o, true
}

const notKnown = "This test name is not in Biomarkly's list, so it is shown but not explained."

// ShownNotes leaves out notes that are no longer true, because the guide has grown
// since the report was read.
func (o Observation) ShownNotes() []string {
	var out []string
	for _, n := range o.Notes {
		if n != notKnown || o.Guide() == nil {
			out = append(out, n)
		}
	}
	return out
}
