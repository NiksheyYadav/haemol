package know

import (
	"regexp"
	"strings"
	"testing"

	"github.com/biomarkly/biomarkly/internal/catalog"
)

func TestEveryCatalogTestIsExplained(t *testing.T) {
	for _, c := range catalog.All() {
		e := ByID(c.Code)
		if e == nil {
			t.Errorf("no guide entry for %s", c.Code)
			continue
		}
		if e.Name != c.Name || e.Group != c.Panel {
			t.Errorf("%s: guide says %q in %q, catalog says %q in %q", c.Code, e.Name, e.Group, c.Name, c.Panel)
		}
		for _, a := range append(c.Aliases, c.Name) {
			if got := Lookup(a, false); got != e {
				t.Errorf("Lookup(%q) = %v, want %s", a, got, c.Code)
			}
		}
	}
}

// A guide name that the catalog reads as another test would show the wrong text.
func TestNamesDoNotCollideWithCatalog(t *testing.T) {
	for _, e := range All() {
		if e.Urine() {
			continue
		}
		for _, a := range append(e.Aliases, e.Name) {
			if c := catalog.Lookup(a); c != nil && c.Code != e.ID {
				t.Errorf("%q belongs to guide entry %s but the catalog reads it as %s", a, e.ID, c.Code)
			}
		}
	}
}

var banned = regexp.MustCompile(`(?i)\byou have (diabetes|cancer|anaemia|anemia|an infection)\b[^,]*\.|medical.grade|\d ?(mg|mcg|µg|iu)\b(?:/dL)?|\bwe diagnose`)

func TestEntriesAreCompleteAndCareful(t *testing.T) {
	if len(All()) < 160 {
		t.Errorf("only %d entries", len(All()))
	}
	for _, e := range All() {
		for k, v := range map[string]string{"what": e.What, "why": e.Why, "high": e.High, "low": e.Low, "do high": e.DoHigh, "do low": e.DoLow} {
			if len(v) < 5 || !strings.HasSuffix(v, ".") {
				t.Errorf("%s: %s is missing or unfinished: %q", e.ID, k, v)
			}
		}
		if len(e.Sources) == 0 {
			t.Errorf("%s has no source", e.ID)
		}
		for _, v := range []string{e.What, e.Why, e.High, e.Low, e.DoHigh, e.DoLow, e.Soon, e.India} {
			for _, m := range banned.FindAllString(v, -1) {
				if !strings.HasSuffix(m, "mg/dL") { // cut-offs are fine, doses are not
					t.Errorf("%s: do not write %q", e.ID, m)
				}
			}
		}
	}
}

func TestSearchKnowsShortNames(t *testing.T) {
	for id, want := range map[string]string{"wbc": "tlc", "alt": "sgpt", "hct": "pcv", "glu_f": "fbs"} {
		if !strings.Contains(" "+strings.Join(ByID(id).Aliases, " | ")+" ", " "+want+" ") {
			t.Errorf("%s cannot be found by %q", id, want)
		}
	}
}

func TestSampleDecidesTheTest(t *testing.T) {
	for _, c := range []struct {
		name  string
		urine bool
		want  string
	}{
		{"Glucose", false, "glu_r"}, {"Glucose", true, "u_glu"}, {"Bilirubin", true, "u_bil"}, {"RBCs", true, "u_rbc"}, {"Urine Protein", false, "u_prot"},
		{"Apo B /Apo A-1 Ratio", false, "apo_ratio"}, {"SGOT/SGPT Ratio", false, "ast_alt"}, {"HDL / LDL Cholesterol Ratio", false, "hdl_ldl"},
		{"Bun/Creatinine Ratio", false, "bun_creat"}, {"Urea/Creatinine Ratio", false, "urea_creat"}, {"CA-19.9", false, "ca199"},
		{"CARCINO EMBRYONIC ANTIGEN (CEA)", false, "cea"}, {"Volume", true, "u_vol"}, {"Specific Gravity", true, "u_sg"}, {"pH", true, "u_ph"},
		{"Absolute Neutrophil Count", false, "anc"}, {"RDW-SD", false, "rdwsd"}, {"Widal S. Typhi O", false, ""}, {"S. Typhi O", false, "widal"},
	} {
		got := ""
		if e := Lookup(c.name, c.urine); e != nil {
			got = e.ID
		}
		if got != c.want {
			t.Errorf("Lookup(%q, urine=%v) = %q, want %q", c.name, c.urine, got, c.want)
		}
	}
	if e := Lookup("Creatinine", true); e == nil || e.ID != "u_creat" {
		t.Error("urine creatinine must not get the blood text")
	}
	if e := Lookup("Calcium", true); e != nil {
		t.Errorf("urine calcium must not get the blood text, got %s", e.ID)
	}
	if e := LookupWord("Glucose", false); e == nil || e.ID != "u_glu" {
		t.Error("a word result for glucose is a urine test")
	}
	if e := LookupWord("HBsAg", false); e == nil || e.ID != "hbsag" {
		t.Error("HBsAg not found")
	}
}
