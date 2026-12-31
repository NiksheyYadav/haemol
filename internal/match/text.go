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
		return WordGuide(o.RawName, o.Text, o.Panel == "Urine")
	}
	return know.Lookup(o.RawName, o.Panel == "Urine")
}

// smearNames are cells that a lab also describes in words, after looking at a
// blood smear: "RBC: Normocytic". That is neither a count nor a urine test.
var smearNames = map[string]bool{"rbc": true, "wbc": true, "plt": true, "u_rbc": true, "u_wbc": true, "u_le": true}

// WordGuide finds the guide entry for a result printed as a word, a span or a titre.
func WordGuide(name, result string, urine bool) *know.Entry {
	if urine {
		return know.Lookup(name, true)
	}
	n := wordNorm(result)
	if negRe.MatchString(n) || posRe.MatchString(n) || plusRe.MatchString(result) || spanRe.MatchString(result) {
		// "Glucose: Nil" and "RBC: 1-2" can only come from a urine test
		if e := know.Lookup(name, true); e != nil {
			return e
		}
		return know.Lookup(name, false)
	}
	e := know.Lookup(name, false)
	if e != nil && smearNames[e.ID] {
		return know.ByID("smear")
	}
	return e
}

var (
	spanRe  = regexp.MustCompile(`^\s*[<>≤≥]?\s*(\d+(?:\.\d+)?)\s*(?:-|–|—|to)\s*(\d+(?:\.\d+)?)(?:\D|$)`)
	titreRe = regexp.MustCompile(`(?i)^\s*(<|>|≤|≥|less than|up ?to)?\s*=?\s*1\s*:\s*(\d+)`)
	plusRe  = regexp.MustCompile(`^\s*(\d\s*\++|\++)`)
	// These three read text that went through wordNorm.
	negRe     = regexp.MustCompile(`^(negative|neg|nil|none|absent|non reactive|not (reactive|detected|seen|found|present)|no (growth|\w+ (seen|found|detected)|\w+ \w+ (seen|found|detected)))\b`)
	posRe     = regexp.MustCompile(`^((strongly|strong|weakly|weak|faintly|faint) )?(positive|pos|reactive|present|detected|seen|found|traces?|few|many|plenty|numerous|moderate|occasional)\b`)
	pendingRe = regexp.MustCompile(`^(pending|awaited|await|to follow|under process|in process|not (done|received|performed|tested|applicable|available)|sample|insufficient|na$)`)
)

// Colours of healthy urine. One of them in place of another is no finding.
var paleUrine = map[string]bool{"straw": true, "pale straw": true, "straw yellow": true, "pale yellow": true, "light yellow": true, "yellow": true}

func wordNorm(s string) string {
	s = strings.NewReplacer("-", " ", "–", " ", "—", " ", "_", " ").Replace(strings.ToLower(s))
	s = strings.Join(strings.Fields(strings.Trim(s, " .:*")), " ")
	return strings.Replace(s, "nonreactive", "non reactive", 1)
}

// IsNegative reports whether a word result says that nothing was found.
func IsNegative(text string) bool { return negRe.MatchString(wordNorm(text)) }

// IsPending reports whether the lab has not given a result yet.
func IsPending(text string) bool { return pendingRe.MatchString(wordNorm(text)) }

// IsWord reports whether a result is not one single number: a word ("Negative"),
// a span ("1-2"), a titre ("1:80") or plus signs ("2+").
func IsWord(result string) bool {
	return !ParseResult(result).OK || spanRe.MatchString(result) || titreRe.MatchString(result) || plusRe.MatchString(result)
}

// compareText says how a word result stands against what the lab printed as
// expected. It answers only when both sides are clear. A word it does not know,
// such as "Pending", is "unknown", never a finding.
func compareText(text, want, sex string) string {
	t, w := wordNorm(text), wordNorm(want)
	if w == "" {
		return "unknown"
	}
	if t == w {
		return "normal"
	}
	if a, b := titreRe.FindStringSubmatch(text), titreRe.FindStringSubmatch(want); a != nil && b != nil {
		got, _ := strconv.Atoi(a[2])
		limit, _ := strconv.Atoi(b[2])
		strict := b[1] == "<" || strings.EqualFold(b[1], "less than")
		if got < limit || got == limit && (!strict || a[1] == "<") {
			return "normal"
		}
		return "high"
	}
	band, haveBand := ParseRange(want).Normal(sex)
	neg, wantNeg := negRe.MatchString(t), negRe.MatchString(w)
	if s := spanRe.FindStringSubmatch(text); s != nil {
		switch {
		case wantNeg:
			return "differs"
		case haveBand:
			hi, _ := strconv.ParseFloat(s[2], 64)
			return band.Position(hi)
		}
		return "unknown"
	}
	switch {
	case wantNeg && neg, paleUrine[t] && paleUrine[w]:
		return "normal"
	case wantNeg && (posRe.MatchString(t) || plusRe.MatchString(text)):
		return "differs"
	case neg && !wantNeg && haveBand && band.Position(0) == "normal":
		return "normal"
	}
	return "unknown"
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
	if e := WordGuide(name, text, row.Urine); e != nil {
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
