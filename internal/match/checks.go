package match

import (
	"fmt"
	"math"
)

// ReportChecks runs consistency checks across all values of one report and
// attaches the results to the observations involved. A failed check lowers
// confidence and forces a review on the confirm screen.
func ReportChecks(obs []Observation) {
	by := map[string]int{}
	for i, o := range obs {
		if o.Matched {
			by[o.Code] = i
		}
	}
	get := func(c string) (float64, bool) {
		i, ok := by[c]
		if !ok {
			return 0, false
		}
		return obs[i].Value, true
	}
	attach := func(codes []string, c Check) {
		for _, code := range codes {
			if i, ok := by[code]; ok {
				obs[i].Checks = append(obs[i].Checks, c)
				if !c.OK {
					obs[i].Confidence -= 0.25
					if obs[i].Confidence < 0.05 {
						obs[i].Confidence = 0.05
					}
				}
			}
		}
	}
	close := func(a, b, tol float64) bool { return math.Abs(a-b) <= tol*math.Max(math.Abs(b), 1e-9) }

	if hb, ok1 := get("hgb"); ok1 {
		if rbc, ok2 := get("rbc"); ok2 {
			if mch, ok3 := get("mch"); ok3 {
				calc := hb / rbc * 10
				attach([]string{"hgb", "rbc", "mch"}, Check{Name: "MCH = Hb / RBC x 10", OK: close(mch, calc, 0.08), Detail: fmt.Sprintf("printed %.1f, worked out %.1f", mch, calc)})
			}
		}
		if hct, ok2 := get("hct"); ok2 {
			if mchc, ok3 := get("mchc"); ok3 {
				calc := hb / hct * 100
				attach([]string{"hgb", "hct", "mchc"}, Check{Name: "MCHC = Hb / Hct x 100", OK: close(mchc, calc, 0.08), Detail: fmt.Sprintf("printed %.1f, worked out %.1f", mchc, calc)})
			}
		}
	}
	if rbc, ok1 := get("rbc"); ok1 {
		if mcv, ok2 := get("mcv"); ok2 {
			if hct, ok3 := get("hct"); ok3 {
				calc := rbc * mcv / 10
				attach([]string{"rbc", "mcv", "hct"}, Check{Name: "Hct = RBC x MCV / 10", OK: close(hct, calc, 0.10), Detail: fmt.Sprintf("printed %.1f, worked out %.1f", hct, calc)})
			}
		}
	}
	// white cell differential adds to about 100
	var sum float64
	n := 0
	var codes []string
	for _, c := range []string{"neut", "lymph", "mono", "eos", "baso"} {
		if v, ok := get(c); ok {
			sum += v
			n++
			codes = append(codes, c)
		}
	}
	if n >= 4 {
		attach(codes, Check{Name: "White cell types add to 100%", OK: sum >= 97 && sum <= 103, Detail: fmt.Sprintf("they add to %.1f%%", sum)})
	}
	if chol, ok1 := get("chol"); ok1 {
		hdl, ok2 := get("hdl")
		tg, ok3 := get("tg")
		ldl, ok4 := get("ldl")
		if ok2 && ok3 && ok4 && tg < 400 {
			calc := chol - hdl - tg/5
			attach([]string{"chol", "hdl", "tg", "ldl"}, Check{Name: "LDL = Total - HDL - TG/5 (Friedewald)", OK: math.Abs(ldl-calc) <= 0.12*math.Max(ldl, 20)+5, Detail: fmt.Sprintf("printed %.0f, worked out %.0f", ldl, calc)})
		}
	}
	if bt, ok1 := get("bil_t"); ok1 {
		if bd, ok2 := get("bil_d"); ok2 {
			attach([]string{"bil_t", "bil_d"}, Check{Name: "Direct bilirubin is not more than total", OK: bd <= bt+0.05, Detail: fmt.Sprintf("direct %.2f, total %.2f", bd, bt)})
		}
	}
	if alb, ok1 := get("alb"); ok1 {
		if glob, ok2 := get("glob"); ok2 {
			if ag, ok3 := get("ag"); ok3 && glob > 0 {
				calc := alb / glob
				attach([]string{"alb", "glob", "ag"}, Check{Name: "A/G ratio = Albumin / Globulin", OK: close(ag, calc, 0.10), Detail: fmt.Sprintf("printed %.2f, worked out %.2f", ag, calc)})
			}
		}
		if tp, ok2 := get("tp"); ok2 {
			if glob, ok3 := get("glob"); ok3 {
				attach([]string{"alb", "tp", "glob"}, Check{Name: "Total protein = Albumin + Globulin", OK: math.Abs(tp-(alb+glob)) <= 0.25, Detail: fmt.Sprintf("printed %.1f, worked out %.1f", tp, alb+glob)})
			}
		}
	}
	if u, ok1 := get("urea"); ok1 {
		if b, ok2 := get("bun"); ok2 {
			attach([]string{"urea", "bun"}, Check{Name: "BUN = Urea / 2.14", OK: close(b, u/2.14, 0.15), Detail: fmt.Sprintf("BUN %.1f, urea %.1f", b, u)})
		}
	}
}

// NeedsReview is true when the confirm screen should force a person to look at this value.
func (o Observation) NeedsReview() bool {
	scanned := o.Source == "docintel" || o.Source == "vlm"
	if o.Text != "" {
		return o.Flag != "normal" || scanned || o.Guide() == nil
	}
	if !o.Matched && (scanned || o.Guide() == nil) || o.Confidence < 0.7 {
		return true // tests outside the catalog have no plausibility check, so a misread would pass
	}
	for _, c := range o.Checks {
		if !c.OK {
			return true
		}
	}
	return len(o.Notes) > 0 && o.RangeSource != "lab"
}
