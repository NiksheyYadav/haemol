package match

import (
	"testing"

	"github.com/biomarkly/biomarkly/internal/catalog"
)

func p(v float64) *float64 { return &v }

func TestParseRange(t *testing.T) {
	cases := []struct {
		raw        string
		sex        string
		lo, hi     *float64
		loEx, hiEx bool
		ok         bool
	}{
		{"13.0 - 17.0", "", p(13), p(17), false, false, true},
		{"13.0-17.0", "", p(13), p(17), false, false, true},
		{"13 – 17", "", p(13), p(17), false, false, true},
		{"13 to 17", "", p(13), p(17), false, false, true},
		{"< 200", "", nil, p(200), false, true, true},
		{"<=5.6", "", nil, p(5.6), false, false, true},
		{"Up to 5.6", "", nil, p(5.6), false, false, true},
		{"> 40", "", p(40), nil, true, false, true},
		{">= 40", "", p(40), nil, false, false, true},
		{"Desirable: < 200 | Borderline: 200 - 239 | High: >= 240", "", nil, p(200), false, true, true},
		{"Normal: < 5.7 | Prediabetes: 5.7 - 6.4 | Diabetes: >= 6.5", "", nil, p(5.7), false, true, true},
		{"Deficient: < 20 | Insufficient: 20 - 29 | Sufficient: 30 - 100", "", p(30), p(100), false, false, true},
		{"Male: 13 - 17 | Female: 12 - 15", "female", p(12), p(15), false, false, true},
		{"Male: 13 - 17 | Female: 12 - 15", "male", p(13), p(17), false, false, true},
		{"Male: 13 - 17 | Female: 12 - 15", "", nil, nil, false, false, false}, // unknown sex: do not guess
		{"see note", "", nil, nil, false, false, false},
	}
	for _, c := range cases {
		b, ok := ParseRange(c.raw).Normal(c.sex)
		if ok != c.ok {
			t.Errorf("%q sex=%q: ok=%v want %v", c.raw, c.sex, ok, c.ok)
			continue
		}
		if !ok {
			continue
		}
		eq := func(a, b *float64) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }
		if !eq(b.Low, c.lo) || !eq(b.High, c.hi) || b.LowExcl != c.loEx || b.HighExcl != c.hiEx {
			t.Errorf("%q sex=%q: got %+v", c.raw, c.sex, b)
		}
	}
}

func TestParseResult(t *testing.T) {
	cases := []struct {
		in   string
		v    float64
		cmp  string
		flag string
		unit string
		ok   bool
	}{
		{"14.2", 14.2, "", "", "", true},
		{"14.2 H", 14.2, "", "H", "", true},
		{"H 14.2", 14.2, "", "H", "", true},
		{"<0.5", 0.5, "<", "", "", true},
		{"7,500 /cumm", 7500, "", "", "/cumm", true},
		{"11800", 11800, "", "", "", true},
		{"Negative", 0, "", "", "", false},
		{"", 0, "", "", "", false},
	}
	for _, c := range cases {
		r := ParseResult(c.in)
		if r.OK != c.ok {
			t.Errorf("%q ok=%v", c.in, r.OK)
			continue
		}
		if r.OK && (r.Value != c.v || r.Comparator != c.cmp || r.LabFlag != c.flag || r.UnitText != c.unit) {
			t.Errorf("%q got %+v", c.in, r)
		}
	}
}

func TestUnits(t *testing.T) {
	cases := []struct {
		code string
		v    float64
		u    string
		want float64
		ok   bool
	}{
		{"wbc", 7500, "/cumm", 7.5, true},
		{"wbc", 7.5, "10^3/uL", 7.5, true},
		{"plt", 2.5, "lakhs/cumm", 250, true},
		{"plt", 250000, "/cumm", 250, true},
		{"rbc", 4.8, "mill/cumm", 4.8, true},
		{"glu_f", 5.5, "mmol/L", 99.088, true},
		{"chol", 5.2, "mmol/L", 201.084, true},
		{"hgb", 135, "g/L", 13.5, true},
		{"creat", 88.4, "umol/L", 0.9998, true},
		{"hgb", 13.5, "furlongs", 13.5, false},
	}
	for _, c := range cases {
		tt := catalog.ByCode(c.code)
		got, _, ok := ConvertUnit(tt, c.v, c.u)
		if ok != c.ok {
			t.Errorf("%s %s ok=%v", c.code, c.u, ok)
			continue
		}
		if ok && (got < c.want*0.999 || got > c.want*1.001) {
			t.Errorf("%s %v %s = %v want %v", c.code, c.v, c.u, got, c.want)
		}
	}
}

func TestBuildUsesLabRangeNotFallback(t *testing.T) {
	// Fixed fallback says 13-17 for a man; this lab prints 12-15.5 for a woman. The lab wins.
	o, ok := Build(Row{Name: "Hemoglobin", Result: "12.5", Unit: "g/dL", Range: "12.0 - 15.5", Source: "native"}, "")
	if !ok || o.RangeSource != "lab" || o.Flag != "normal" {
		t.Fatalf("got %+v", o)
	}
	// No printed range: fallback is used and labelled.
	o, _ = Build(Row{Name: "Hemoglobin", Result: "12.5", Unit: "g/dL", Source: "native"}, "male")
	if o.RangeSource != "fallback" || o.Flag != "low" {
		t.Fatalf("fallback got %+v", o)
	}
	found := false
	for _, n := range o.Notes {
		if len(n) > 0 {
			found = true
		}
	}
	if !found {
		t.Error("fallback range must carry a note saying it is not from the lab")
	}
}

func TestBuildNoGuessOnUnknownUnit(t *testing.T) {
	o, _ := Build(Row{Name: "Hemoglobin", Result: "12.5", Unit: "furlongs", Range: "12 - 15", Source: "native"}, "")
	if o.Flag != "unknown" {
		t.Errorf("unknown unit must not produce a flag, got %q", o.Flag)
	}
}

func TestLabFlagDisagreementIsShown(t *testing.T) {
	o, _ := Build(Row{Name: "Hemoglobin", Result: "14.0 H", Unit: "g/dL", Range: "13 - 17", Source: "native"}, "")
	if o.Flag != "normal" || o.LabFlag != "H" || len(o.Notes) == 0 {
		t.Errorf("expected a visible disagreement, got %+v", o)
	}
}

func TestAliasesAreUnique(t *testing.T) {
	seen := map[string]string{}
	for _, tt := range catalog.All() {
		names := append([]string{tt.Name}, tt.Aliases...)
		for _, n := range names {
			k := catalog.Norm(n)
			if prev, ok := seen[k]; ok && prev != tt.Code {
				t.Errorf("alias %q claimed by both %s and %s", n, prev, tt.Code)
			}
			seen[k] = tt.Code
		}
		if tt.Unit == "" || tt.What == "" {
			t.Errorf("%s is missing unit or text", tt.Code)
		}
	}
}

func TestLookup(t *testing.T) {
	for in, want := range map[string]string{"SGPT (ALT)": "alt", "S. Creatinine": "creat", "Serum Creatinine": "creat", "Haemoglobin": "hgb", "HbA1c": "hba1c", "Platelets": "plt"} {
		if got := catalog.Lookup(in); got == nil || got.Code != want {
			t.Errorf("%q -> %v want %s", in, got, want)
		}
	}
	for _, in := range []string{"Patient Age", "Zonulin", "Hb Something Else", "last", "fast"} {
		if got := catalog.Lookup(in); got != nil {
			t.Errorf("%q must not match, got %s", in, got.Code)
		}
	}
}

func TestChecksCatchMisread(t *testing.T) {
	mk := func(name, val, unit string) Observation {
		o, _ := Build(Row{Name: name, Result: val, Unit: unit, Range: "1 - 999", Source: "native"}, "")
		return o
	}
	// MCH should be 14.0/4.8*10 = 29.2; a printed 59 is a misread
	obs := []Observation{mk("Hemoglobin", "14.0", "g/dL"), mk("RBC", "4.8", "10^6/uL"), mk("MCH", "59", "pg")}
	ReportChecks(obs)
	failed := 0
	for _, o := range obs {
		for _, c := range o.Checks {
			if !c.OK {
				failed++
			}
		}
	}
	if failed == 0 {
		t.Error("expected the MCH check to fail")
	}
	good := []Observation{mk("Hemoglobin", "14.0", "g/dL"), mk("RBC", "4.8", "10^6/uL"), mk("MCH", "29.2", "pg")}
	ReportChecks(good)
	for _, o := range good {
		for _, c := range o.Checks {
			if !c.OK {
				t.Errorf("good data failed check %s", c.Name)
			}
		}
	}
}
