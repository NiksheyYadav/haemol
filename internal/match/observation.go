package match

import (
	"fmt"
	"strings"

	"github.com/biomarkly/biomarkly/internal/catalog"
	"github.com/biomarkly/biomarkly/internal/know"
)

// Box is a place on a page. Coordinates are fractions of page width and height (0..1).
type Box struct {
	Page int     `json:"page"`
	X0   float64 `json:"x0"`
	Y0   float64 `json:"y0"`
	X1   float64 `json:"x1"`
	Y1   float64 `json:"y1"`
}

// Row is the raw text of one table row, before any interpretation.
type Row struct {
	Name, Result, Unit, Range, Flag string
	Box                             Box
	Source                          string // native | docintel | vlm
	Urine                           bool   // the sample was urine, so blood test names do not apply
}

// Check is the result of one self-consistency test.
type Check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// Observation is one value read from the report, with where it came from.
type Observation struct {
	RawName      string   `json:"raw_name"`
	Code         string   `json:"code"` // empty if the test is not in the catalog
	DisplayName  string   `json:"display_name"`
	Panel        string   `json:"panel"`
	LOINC        string   `json:"loinc,omitempty"`
	PrintedValue string   `json:"printed_value"`
	PrintedUnit  string   `json:"printed_unit"`
	Value        float64  `json:"value"`          // in canonical unit when conversion is known
	Text         string   `json:"text,omitempty"` // set when the result is a word, a span or a titre; Value is then unused
	Unit         string   `json:"unit"`
	Comparator   string   `json:"comparator,omitempty"`
	RangeRaw     string   `json:"range_raw"`
	RangeSource  string   `json:"range_source"` // lab | fallback | none
	RangeText    string   `json:"range_text"`   // human text of the range used, in canonical unit
	RangeLow     *float64 `json:"range_low,omitempty"`
	RangeHigh    *float64 `json:"range_high,omitempty"`
	Bands        []Band   `json:"bands,omitempty"`
	BandLabel    string   `json:"band_label,omitempty"`
	LabFlag      string   `json:"lab_flag,omitempty"`
	Flag         string   `json:"flag"` // low | high | normal | differs | unknown
	Urgent       bool     `json:"urgent,omitempty"`
	Box          Box      `json:"box"`
	Source       string   `json:"source"`
	Confidence   float64  `json:"confidence"`
	Notes        []string `json:"notes,omitempty"`
	Checks       []Check  `json:"checks,omitempty"`
	Matched      bool     `json:"matched"`
}

// trailingUnit splits "13.0 - 17.0 g/dL" into ("13.0 - 17.0", "g/dL").
func trailingUnit(rng string) (string, string) {
	fields := strings.Fields(rng)
	for n := 3; n >= 1; n-- {
		if len(fields) > n {
			cand := strings.Join(fields[len(fields)-n:], " ")
			if LooksLikeUnit(cand) && !strings.ContainsAny(cand, "0123456789") || strings.HasPrefix(strings.ToLower(cand), "10") && LooksLikeUnit(cand) {
				return strings.Join(fields[:len(fields)-n], " "), cand
			}
		}
	}
	return rng, ""
}

func scale(b Band, k float64) Band {
	out := b
	if b.Low != nil {
		v := *b.Low * k
		out.Low = &v
	}
	if b.High != nil {
		v := *b.High * k
		out.High = &v
	}
	return out
}

// Build interprets one row. ok=false means the row has no numeric result (not a test row).
func Build(row Row, sex string) (Observation, bool) {
	res := ParseResult(row.Result)
	if !res.OK {
		return Observation{}, false
	}
	o := Observation{
		RawName: strings.TrimSpace(row.Name), PrintedValue: strings.TrimSpace(row.Result), RangeRaw: strings.TrimSpace(row.Range),
		Box: row.Box, Source: row.Source, Comparator: res.Comparator, LabFlag: res.LabFlag, Flag: "unknown", RangeSource: "none",
	}
	if row.Flag != "" {
		if fl := ParseResult("0 " + row.Flag); fl.LabFlag != "" {
			o.LabFlag = fl.LabFlag
		}
	}
	unitText := strings.TrimSpace(row.Unit)
	if unitText == "" {
		unitText = res.UnitText
	}
	rangeText := o.RangeRaw
	if unitText == "" {
		var u string
		rangeText, u = trailingUnit(o.RangeRaw)
		unitText = u
	}
	o.PrintedUnit = unitText

	t := catalog.Lookup(o.RawName)
	if row.Urine {
		t = nil // "Creatinine" in urine is not the blood test
	}
	if t == nil {
		o.Value, o.Unit = res.Value, unitText
		o.DisplayName = o.RawName
		o.Panel = "Other"
		if row.Urine {
			o.Panel = "Urine"
		}
		o.Confidence = baseConf(row.Source) - 0.2
		if e := know.Lookup(o.RawName, row.Urine); e != nil {
			o.Panel = e.Group // explained, but its unit is not converted or checked
			o.Confidence = baseConf(row.Source) + 0.05
		} else {
			o.Notes = append(o.Notes, notKnown)
		}
		if o.RangeRaw != "" {
			rg := ParseRange(rangeText)
			if nb, ok := rg.Normal(sex); ok {
				o.RangeSource, o.RangeLow, o.RangeHigh, o.RangeText = "lab", nb.Low, nb.High, nb.Describe(unitText)
				o.Flag = nb.Position(res.Value)
				o.Confidence += 0.1
			}
			o.Bands = rg.Bands
		}
		return o, true
	}
	o.Matched = true
	o.Code, o.DisplayName, o.Panel, o.LOINC = t.Code, t.Name, t.Panel, t.LOINC

	v, unit, ok := ConvertUnit(t, res.Value, unitText)
	factor := 1.0
	if ok && res.Value != 0 {
		factor = v / res.Value
	}
	o.Value, o.Unit = v, unit
	if !ok {
		o.Notes = append(o.Notes, fmt.Sprintf("Unit %q is not one Biomarkly knows for this test, so no range check was done.", unitText))
		o.Flag = "unknown"
		o.Confidence = baseConf(row.Source) - 0.2
		o.Unit = unitText
		return o, true
	}
	if unitText == "" {
		o.Notes = append(o.Notes, "No unit was printed next to this value. Biomarkly assumed "+t.Unit+".")
	}

	// range: the lab's own first
	var normal Band
	haveNormal := false
	if rangeText != "" {
		rg := ParseRange(rangeText)
		for i := range rg.Bands {
			rg.Bands[i] = scale(rg.Bands[i], factor)
		}
		o.Bands = rg.Bands
		if nb, okb := rg.Normal(sex); okb {
			normal, haveNormal = nb, true
			o.RangeSource = "lab"
		} else if len(rg.Bands) > 0 {
			o.Notes = append(o.Notes, "The printed range depends on sex or has several parts, and Biomarkly could not tell which one applies. Please check it on the page.")
		}
	}
	if !haveNormal && t.HasFb && o.RangeSource == "none" {
		lo, hi := t.FbLow, t.FbHigh
		if t.FbFemale != nil && strings.EqualFold(sex, "female") {
			lo, hi = t.FbFemale[0], t.FbFemale[1]
		}
		normal = Band{Low: &lo, High: &hi}
		if t.Code == "chol" || t.Code == "ldl" || t.Code == "tg" {
			normal.Low = nil
		}
		haveNormal = true
		o.RangeSource = "fallback"
		o.Notes = append(o.Notes, "Your report did not print a range for this test. The range shown is a general adult range from Biomarkly, not from your lab.")
	}
	if haveNormal {
		o.RangeLow, o.RangeHigh = normal.Low, normal.High
		o.RangeText = normal.Describe(t.Unit)
		o.Flag = normal.Position(o.Value)
		for _, b := range o.Bands {
			if b.Label != "" && b.Position(o.Value) == "normal" {
				o.BandLabel = b.Label
			}
		}
	}
	// lab flag vs ours
	if o.LabFlag == "H" && o.Flag == "normal" || o.LabFlag == "L" && o.Flag == "normal" {
		o.Notes = append(o.Notes, "The lab marked this value as out of range, but it is inside the range read from the page. Please check both on the page.")
	}
	if (o.LabFlag == "H" && o.Flag == "low") || (o.LabFlag == "L" && o.Flag == "high") {
		o.Notes = append(o.Notes, "The lab flag and the range disagree. Please check the page.")
	}
	// urgent
	if o.LabFlag == "C" {
		o.Urgent = true
	}
	if t.Urgent != nil && (o.Value < t.Urgent[0] || o.Value > t.Urgent[1]) {
		o.Urgent = true
	}
	// plausibility
	conf := baseConf(row.Source) + 0.15
	if o.RangeSource == "lab" {
		conf += 0.1
	}
	if unitText != "" {
		conf += 0.05
	}
	if o.Value < t.PlausLow || o.Value > t.PlausHi {
		o.Checks = append(o.Checks, Check{Name: "plausible", OK: false, Detail: fmt.Sprintf("%g %s is outside the range a person can normally have (%g to %g). This may be a misread.", o.Value, t.Unit, t.PlausLow, t.PlausHi)})
		conf -= 0.35
	}
	if conf > 0.98 {
		conf = 0.98
	}
	o.Confidence = conf
	return o, true
}

func baseConf(source string) float64 {
	switch source {
	case "native":
		return 0.7
	case "docintel":
		return 0.6
	case "vlm":
		return 0.45
	}
	return 0.5
}
