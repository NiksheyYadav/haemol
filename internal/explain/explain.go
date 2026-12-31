// Package explain builds the two views from CONFIRMED values only.
// All text comes from the test guide (package know). There is no model here and no
// prediction. The guide names common reasons for a value in general; nothing here says
// that the reader has one of them.
package explain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/biomarkly/biomarkly/internal/know"
	"github.com/biomarkly/biomarkly/internal/match"
)

const Disclaimer = "Biomarkly is not a medical device and does not diagnose. It reads the numbers on your report and explains them in general terms. Please talk to your doctor about your results."

var panelOrder = []string{"Blood count", "White cell types", "Clotting", "Blood sugar", "Cholesterol and fats", "Heart and muscle", "Liver", "Pancreas enzymes", "Kidney", "Salts and minerals", "Thyroid", "Vitamins and iron", "Hormones", "Inflammation", "Infections", "Tumour markers", "Blood group and inherited", "Metals", "Urine", "Other"}

// SetHash fingerprints the confirmed values, so an explanation can be tied to exactly what was confirmed.
func SetHash(obs []match.Observation) string {
	type k struct {
		C, N string
		V    float64
		U    string
		T    string `json:",omitempty"` // omitted for numbers, so older fingerprints stay the same
	}
	var ks []k
	for _, o := range obs {
		ks = append(ks, k{o.Code, o.RawName, o.Value, o.Unit, o.Text})
	}
	sort.Slice(ks, func(i, j int) bool { return ks[i].C+ks[i].N < ks[j].C+ks[j].N })
	b, _ := json.Marshal(ks)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:8])
}

func fmtv(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func valueText(o match.Observation) string {
	if o.Text != "" {
		return strings.TrimSpace(o.Text + " " + o.Unit)
	}
	s := o.Comparator + fmtv(roundN(o.Value, 4))
	if o.Unit != "" {
		s += " " + o.Unit
	}
	return s
}

// nameOf is the name to show away from the page. "Glucose" alone would read as blood sugar.
func nameOf(o match.Observation) string {
	if o.Panel == "Urine" && !strings.Contains(strings.ToLower(o.DisplayName), "urine") {
		return o.DisplayName + " (urine)"
	}
	return o.DisplayName
}

func roundN(v float64, n int) float64 {
	p := 1.0
	for i := 0; i < n; i++ {
		p *= 10
	}
	return float64(int64(v*p+copySign(0.5, v))) / p
}
func copySign(a, b float64) float64 {
	if b < 0 {
		return -a
	}
	return a
}

func group(obs []match.Observation) (map[string][]match.Observation, []string) {
	g := map[string][]match.Observation{}
	for _, o := range obs {
		p := o.Panel
		if p == "" {
			p = "Other"
		}
		g[p] = append(g[p], o)
	}
	var order []string
	seen := map[string]bool{}
	for _, p := range panelOrder {
		if _, ok := g[p]; ok {
			order = append(order, p)
			seen[p] = true
		}
	}
	var rest []string
	for p := range g {
		if !seen[p] {
			rest = append(rest, p)
		}
	}
	sort.Strings(rest)
	return g, append(order, rest...)
}

// ---------- medical view

type MedRow struct {
	Name        string        `json:"name"`
	RawName     string        `json:"raw_name"`
	LOINC       string        `json:"loinc,omitempty"`
	Value       string        `json:"value"`
	LabRange    string        `json:"lab_range_printed"`
	RangeUsed   string        `json:"range_used"`
	RangeSource string        `json:"range_source"`
	Flag        string        `json:"flag"`
	LabFlag     string        `json:"lab_flag,omitempty"`
	Distance    string        `json:"distance,omitempty"`
	Page        int           `json:"page"`
	Box         match.Box     `json:"box"`
	Source      string        `json:"source"`
	Confidence  float64       `json:"confidence"`
	Edited      bool          `json:"edited_by_user"`
	Checks      []match.Check `json:"checks,omitempty"`
	Notes       []string      `json:"notes,omitempty"`
}
type MedPanel struct {
	Title string   `json:"title"`
	Rows  []MedRow `json:"rows"`
}
type Medical struct {
	Panels     []MedPanel `json:"panels"`
	Counts     Counts     `json:"counts"`
	SetHash    string     `json:"confirmed_set"`
	Disclaimer string     `json:"disclaimer"`
}
type Counts struct {
	Total, Normal, High, Low, Differs, Unchecked int
}

func distance(o match.Observation) string {
	if o.Text != "" {
		return ""
	}
	if o.Flag == "high" && o.RangeHigh != nil {
		return "+" + fmtv(roundN(o.Value-*o.RangeHigh, 3)) + " above upper limit"
	}
	if o.Flag == "low" && o.RangeLow != nil {
		return fmtv(roundN(o.Value-*o.RangeLow, 3)) + " below lower limit"
	}
	return ""
}

func count(obs []match.Observation) Counts {
	var c Counts
	for _, o := range obs {
		c.Total++
		switch o.Flag {
		case "normal":
			c.Normal++
		case "high":
			c.High++
		case "low":
			c.Low++
		case "differs":
			c.Differs++
		default:
			c.Unchecked++
		}
	}
	return c
}

// BuildMedical makes the table for doctors.
func BuildMedical(obs []match.Observation, edited map[int]bool) Medical {
	g, order := group(obs)
	idx := map[string]int{}
	_ = idx
	m := Medical{Counts: count(obs), SetHash: SetHash(obs), Disclaimer: Disclaimer}
	for _, p := range order {
		mp := MedPanel{Title: p}
		for _, o := range g[p] {
			mp.Rows = append(mp.Rows, MedRow{
				Name: nameOf(o), RawName: o.RawName, LOINC: o.LOINC, Value: valueText(o), LabRange: o.RangeRaw, RangeUsed: o.RangeText,
				RangeSource: o.RangeSource, Flag: o.Flag, LabFlag: o.LabFlag, Distance: distance(o), Page: o.Box.Page, Box: o.Box,
				Source: o.Source, Confidence: o.Confidence, Edited: o.Source == "user", Checks: o.Checks, Notes: o.ShownNotes(),
			})
		}
		m.Panels = append(m.Panels, mp)
	}
	return m
}

// ---------- patient view

type PatItem struct {
	Name        string      `json:"name"`
	Value       string      `json:"value"`
	Status      string      `json:"status"`
	StatusLabel string      `json:"status_label"`
	Range       string      `json:"range"`
	Num         *float64    `json:"num,omitempty"` // missing when the result is a word
	Low         *float64    `json:"low,omitempty"`
	High        *float64    `json:"high,omitempty"`
	RangeNote   string      `json:"range_note,omitempty"`
	What        string      `json:"what"`
	Reasons     string      `json:"reasons,omitempty"` // common reasons for a value on this side
	Do          string      `json:"do,omitempty"`
	Soon        string      `json:"soon,omitempty"` // signs that should not wait
	Urgent      bool        `json:"urgent,omitempty"`
	Box         match.Box   `json:"box"`
	About       *know.Entry `json:"about,omitempty"`
}
type PatPanel struct {
	Title string    `json:"title"`
	Items []PatItem `json:"items"`
}
type Patient struct {
	Summary    string     `json:"summary"`
	Urgent     []string   `json:"urgent,omitempty"`
	Panels     []PatPanel `json:"panels"`
	Questions  []string   `json:"questions"`
	Disclaimer string     `json:"disclaimer"`
}

func statusLabel(o match.Observation) string {
	switch o.Flag {
	case "differs":
		return "Different from your lab's expected result"
	case "normal":
		if o.Text != "" {
			return "As your lab expects"
		}
		if o.RangeSource == "fallback" {
			return "Inside a general range (your report printed none)"
		}
		return "Inside your lab's range"
	case "high":
		if o.RangeSource == "fallback" {
			return "Above a general range (your report printed none)"
		}
		return "Above your lab's range"
	case "low":
		if o.RangeSource == "fallback" {
			return "Below a general range (your report printed none)"
		}
		return "Below your lab's range"
	}
	if match.IsPending(o.Text) {
		return "No result yet"
	}
	if o.Text != "" && o.RangeRaw != "" {
		return "Compare with your lab's expected result"
	}
	return "Not checked (no usable range)"
}

// BuildPatient makes the plain-words view.
func BuildPatient(obs []match.Observation) Patient {
	c := count(obs)
	p := Patient{Disclaimer: Disclaimer}
	p.Summary = fmt.Sprintf("Biomarkly read %d values from your report. %d are inside the range, %d are above it, %d are below it", c.Total, c.Normal, c.High, c.Low)
	if c.Differs > 0 {
		p.Summary += fmt.Sprintf(", %d are different from the result your lab expects", c.Differs)
	}
	if c.Unchecked > 0 {
		p.Summary += fmt.Sprintf(", and %d could not be checked against a range", c.Unchecked)
	}
	p.Summary += ". A value outside the range is not a diagnosis. The reasons and tips below are general information, and your doctor looks at the whole picture."
	g, order := group(obs)
	var flagged []string
	for _, title := range order {
		pp := PatPanel{Title: title}
		for _, o := range g[title] {
			it := PatItem{Name: nameOf(o), Value: valueText(o), Status: o.Flag, StatusLabel: statusLabel(o), Range: o.RangeText, Low: o.RangeLow, High: o.RangeHigh, Box: o.Box, Urgent: o.Urgent}
			if o.Text == "" {
				v := o.Value
				it.Num = &v
			}
			if o.RangeSource == "fallback" {
				it.RangeNote = "General adult range from Biomarkly, not from your lab."
			} else if o.RangeSource == "lab" {
				it.RangeNote = "Range printed on your report."
			}
			if e := o.Guide(); e != nil {
				it.About, it.What = e, e.What
				side := o.Flag
				if side == "differs" {
					side = "high" // the guide writes "found" results on the high side
					if match.IsNegative(o.Text) {
						side = "low"
					}
				}
				switch side {
				case "high":
					it.Reasons, it.Do, it.Soon = e.High, e.DoHigh, e.Soon
				case "low":
					it.Reasons, it.Do, it.Soon = e.Low, e.DoLow, e.Soon
				}
				if o.Urgent {
					it.Do = "This value is far from the usual range. Contact a doctor or your lab first, before you try anything at home."
				}
			} else {
				it.What = "This test is not in Biomarkly's guide yet, so it is shown but not explained."
			}
			if o.Flag == "high" || o.Flag == "low" || o.Flag == "differs" {
				flagged = append(flagged, nameOf(o))
			}
			if o.Urgent {
				p.Urgent = append(p.Urgent, o.DisplayName+" is far from the usual range (or marked critical by the lab). Please contact a doctor or your lab soon and do not wait for a routine visit.")
			}
			pp.Items = append(pp.Items, it)
		}
		p.Panels = append(p.Panels, pp)
	}
	p.Questions = []string{"What do these results mean for me, given my age, health and medicines?", "Do any of these results need to be repeated or followed up?"}
	if len(flagged) > 0 {
		list := strings.Join(flagged, ", ")
		if len(list) > 160 {
			list = list[:160] + "..."
		}
		p.Questions = append(p.Questions, "These were outside the range: "+list+". Which of them matter most for me?")
	}
	return p
}
