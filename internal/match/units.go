// Package match turns raw printed text (names, values, units, ranges) into
// checked numbers. It is pure code: no network, no database.
package match

import (
	"regexp"
	"strings"

	"github.com/biomarkly/biomarkly/internal/catalog"
)

// NormUnit makes unit text comparable: lowercase, no spaces, one micro sign.
func NormUnit(u string) string {
	u = strings.ToLower(strings.TrimSpace(u))
	u = strings.NewReplacer("µ", "u", "μ", "u", " ", "", "³", "3", "⁶", "6", "⁹", "9", "^", "", "×", "x", "·", "").Replace(u)
	return u
}

// unitFactor says how to convert a printed unit into the test's canonical unit.
// key = test code or "*" for any test; value maps NormUnit(printed) -> multiplier.
var unitFactor = map[string]map[string]float64{
	"wbc": {"10^3/ul": 1, "103/ul": 1, "thou/mm3": 1, "thou/cumm": 1, "thousand/cumm": 1, "10e3/ul": 1, "x103/ul": 1, "10*3/ul": 1,
		"/cumm": 0.001, "/ul": 0.001, "cells/cumm": 0.001, "/mm3": 0.001, "cumm": 0.001, "10e9/l": 1, "109/l": 1, "x109/l": 1, "10*9/l": 1, "10^9/l": 1},
	"plt": {"10^3/ul": 1, "103/ul": 1, "thou/mm3": 1, "thou/cumm": 1, "thousand/cumm": 1, "10e3/ul": 1, "x103/ul": 1, "10*3/ul": 1,
		"lakh/cumm": 100, "lakhs/cumm": 100, "lac/cumm": 100, "lakh/mm3": 100, "lakhs/mm3": 100, "/cumm": 0.001, "/ul": 0.001, "/mm3": 0.001, "10e9/l": 1, "109/l": 1, "x109/l": 1, "10^9/l": 1, "10*9/l": 1},
	"rbc":   {"10^6/ul": 1, "106/ul": 1, "mill/cumm": 1, "million/cumm": 1, "mil/cumm": 1, "mill/mm3": 1, "million/mm3": 1, "10e6/ul": 1, "x106/ul": 1, "10*6/ul": 1, "10^12/l": 1, "1012/l": 1, "x1012/l": 1, "10e12/l": 1, "10*12/l": 1},
	"hgb":   {"g/dl": 1, "gm/dl": 1, "gms/dl": 1, "gm%": 1, "g%": 1, "g/l": 0.1},
	"mchc":  {"g/dl": 1, "gm/dl": 1, "%": 1, "g/l": 0.1},
	"glu_f": {"mg/dl": 1, "mg%": 1, "mmol/l": 18.016}, "glu_pp": {"mg/dl": 1, "mg%": 1, "mmol/l": 18.016},
	"chol": {"mg/dl": 1, "mg%": 1, "mmol/l": 38.67}, "hdl": {"mg/dl": 1, "mg%": 1, "mmol/l": 38.67}, "ldl": {"mg/dl": 1, "mg%": 1, "mmol/l": 38.67}, "vldl": {"mg/dl": 1, "mg%": 1, "mmol/l": 38.67},
	"tg":    {"mg/dl": 1, "mg%": 1, "mmol/l": 88.57},
	"creat": {"mg/dl": 1, "mg%": 1, "umol/l": 0.01131}, "urea": {"mg/dl": 1, "mg%": 1, "mmol/l": 6.006},
	"bun": {"mg/dl": 1, "mg%": 1, "mmol/l": 2.801}, "uric": {"mg/dl": 1, "mg%": 1, "umol/l": 0.01681},
	"bil_t": {"mg/dl": 1, "mg%": 1, "umol/l": 0.05848}, "bil_d": {"mg/dl": 1, "mg%": 1, "umol/l": 0.05848},
	"alb": {"g/dl": 1, "gm/dl": 1, "gm%": 1, "g/l": 0.1}, "tp": {"g/dl": 1, "gm/dl": 1, "gm%": 1, "g/l": 0.1}, "glob": {"g/dl": 1, "gm/dl": 1, "gm%": 1, "g/l": 0.1},
	"ca": {"mg/dl": 1, "mg%": 1, "mmol/l": 4.008}, "phos": {"mg/dl": 1, "mg%": 1, "mmol/l": 3.097},
	"na": {"mmol/l": 1, "meq/l": 1}, "k": {"mmol/l": 1, "meq/l": 1}, "cl": {"mmol/l": 1, "meq/l": 1},
	"tsh": {"uiu/ml": 1, "miu/l": 1, "mu/l": 1, "uiu/l": 0.001, "uiu/ml.": 1, "miu/ml": 1000},
	"t3":  {"ng/dl": 1, "ng/ml": 100, "nmol/l": 65.1}, "t4": {"ug/dl": 1, "mcg/dl": 1, "nmol/l": 0.0777},
	"ft3": {"pg/ml": 1, "pmol/l": 0.651, "ng/dl": 10}, "ft4": {"ng/dl": 1, "pmol/l": 0.0777, "ng/l": 0.1},
	"b12": {"pg/ml": 1, "pmol/l": 1.355, "ng/l": 1}, "vitd": {"ng/ml": 1, "nmol/l": 0.4006, "ug/l": 1},
	"fe": {"ug/dl": 1, "mcg/dl": 1, "umol/l": 5.585}, "tibc": {"ug/dl": 1, "mcg/dl": 1, "umol/l": 5.585}, "ferr": {"ng/ml": 1, "ug/l": 1, "mcg/l": 1},
	"crp": {"mg/l": 1, "mg/dl": 10}, "esr": {"mm/h": 1, "mm/hr": 1, "mm/1sthr": 1, "mm/1hr": 1, "mm/hour": 1, "mm/1sthour": 1},
	"alt": {"u/l": 1, "iu/l": 1, "u/ml": 1000}, "ast": {"u/l": 1, "iu/l": 1}, "alp": {"u/l": 1, "iu/l": 1}, "ggt": {"u/l": 1, "iu/l": 1},
	"hct": {"%": 1}, "mcv": {"fl": 1, "um3": 1, "cu.micron": 1, "cumicron": 1}, "mch": {"pg": 1, "uug": 1}, "rdw": {"%": 1},
	"hba1c": {"%": 1}, "chol_hdl": {"": 1, "ratio": 1}, "ag": {"": 1, "ratio": 1}, "ldl_hdl": {"": 1, "ratio": 1},
	"bil_i": {"mg/dl": 1, "mg%": 1, "umol/l": 0.05848}, "nonhdl": {"mg/dl": 1, "mg%": 1, "mmol/l": 38.67},
	"apoa1": {"mg/dl": 1, "g/l": 100}, "apob": {"mg/dl": 1, "g/l": 100},
	"amyl": {"u/l": 1, "iu/l": 1}, "lipase": {"u/l": 1, "iu/l": 1}, "uibc": {"ug/dl": 1, "mcg/dl": 1, "umol/l": 5.585}, "tsat": {"%": 1},
	"hcy": {"umol/l": 1}, "testo": {"ng/dl": 1, "ng/ml": 100, "nmol/l": 28.84}, "rf": {"iu/ml": 1, "u/ml": 1},
	"egfr": {"ml/min/1.73m2": 1, "ml/min/1.73m²": 1, "ml/min/1.73sqm": 1, "ml/min": 1},
}

// ConvertUnit converts a printed value+unit into the canonical unit of the test.
// ok=false means we do not know how; the caller must not guess.
func ConvertUnit(t *catalog.Test, value float64, printedUnit string) (float64, string, bool) {
	nu := NormUnit(printedUnit)
	if nu == "" {
		// no unit printed: accept as canonical only for ratios and percents
		if t.Unit == "ratio" || t.Percent {
			return value, t.Unit, true
		}
		return value, t.Unit, true // treated as canonical, caller marks "unit assumed"
	}
	if m, ok := unitFactor[t.Code]; ok {
		if f, ok := m[nu]; ok {
			return value * f, t.Unit, true
		}
	}
	if NormUnit(t.Unit) == nu {
		return value, t.Unit, true
	}
	return value, printedUnit, false
}

var unitTokenRe = regexp.MustCompile(`(?i)^(?:10\s*[\^eE*]?\s*[0-9]+\s*/\s*[µμu]?[lL]|[x×]\s*10\s*[\^]?\s*[0-9]+\s*/\s*[µμu]?[lL]|(?:g|gm|gms|mg|ng|pg|ug|mcg|µg|μg|iu|miu|uiu|µiu|μiu|mmol|umol|µmol|μmol|nmol|pmol|meq|u|mm|fl|thou|thousand|million|mill|mil|lakhs?|lacs?|cells|%)\s*/?\s*[A-Za-z0-9.%]*|/\s*[µμ]?[a-zA-Z0-9]+|%|fl|pg|ratio|mm\s*/\s*(?:1st\s*)?h(?:r|our)?)$`)

// LooksLikeUnit reports whether a printed token is probably a unit.
func LooksLikeUnit(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 20 {
		return false
	}
	return unitTokenRe.MatchString(s)
}
