package match

import "testing"

func TestCompareText(t *testing.T) {
	for _, c := range []struct{ text, want, flag string }{
		{"Negative", "Negative", "normal"}, {"Nil", "Absent", "normal"}, {"Non Reactive", "Non-Reactive", "normal"}, {"Not Detected", "Not Detected", "normal"},
		{"Detected", "Not Detected", "differs"}, {"Reactive", "Non Reactive", "differs"}, {"Trace", "Negative", "differs"}, {"2+", "Negative", "differs"},
		{"Positive", "Negative", "differs"}, {"1-2", "0-5", "normal"}, {"1-2", "0 - 5", "normal"}, {"8-10", "0-5", "high"}, {"1-2", "Nil", "differs"},
		{"Nil", "0-5", "normal"}, {"Pale Yellow", "Pale Yellow", "normal"}, {"Yellow", "Pale Yellow", "normal"}, {"Slightly Hazy", "Clear", "unknown"},
		{"Normal", "Normal", "normal"}, {"1:40", "<1:80", "normal"}, {"1:160", "<1:80", "high"}, {"1:80", "<1:80", "high"}, {"1:80", "upto 1:80", "normal"},
		{"Pending", "Non Reactive", "unknown"}, {"Awaited", "Negative", "unknown"}, {"Not done", "Non Reactive", "unknown"}, {"Sample not received", "Negative", "unknown"},
		{"Non - Reactive", "Non Reactive", "normal"}, {"Non–Reactive", "Non Reactive", "normal"}, {"NON REACTIVE", "Non - Reactive", "normal"}, {"Nonreactive", "Non-Reactive", "normal"},
		{"Strongly Reactive", "Non - Reactive", "differs"}, {"Weakly Positive", "Negative", "differs"}, {"Present (++)", "Absent", "differs"}, {"Many", "Nil", "differs"},
		{"Reddish Yellow", "Pale Yellow", "unknown"}, {"Not clear", "Clear", "unknown"}, {"Red", "Pale Yellow", "unknown"}, {"Straw", "Pale Yellow", "normal"},
		{"Positive", "Non Reactive", "differs"}, {"Not Detected", "Negative", "normal"}, {"Negative", "Positive", "unknown"}, {"No growth", "Negative", "normal"},
		{"B Positive", "", "unknown"}, {"Negative", "< 1.0", "normal"}, {"Positive", "< 1.0", "unknown"},
	} {
		if got := compareText(c.text, c.want, ""); got != c.flag {
			t.Errorf("compareText(%q, %q) = %s, want %s", c.text, c.want, got, c.flag)
		}
	}
}

func TestIsWord(t *testing.T) {
	for _, s := range []string{"Negative", "1-2", "1:80", "2+", "+++", "B Positive"} {
		if !IsWord(s) {
			t.Errorf("%q is not a single number", s)
		}
	}
	for _, s := range []string{"14.2", "<0.5", "7,500 /cumm", "14.2 H"} {
		if IsWord(s) {
			t.Errorf("%q is a number", s)
		}
	}
}

func TestWordRowsGoToTheRightTest(t *testing.T) {
	for _, c := range []struct {
		name, result string
		urine        bool
		want         string
	}{
		{"RBC", "Normocytic Normochromic", false, "smear"}, {"WBC", "Within normal limits", false, "smear"}, {"Platelets", "Adequate on smear", false, "smear"},
		{"Peripheral Smear", "Normal", false, "smear"},
		{"RBC", "1-2", false, "u_rbc"}, {"Glucose", "Nil", false, "u_glu"}, {"Blood", "Trace", false, "u_blood"}, {"Protein", "2+", false, "u_prot"},
		{"RBC", "Occasional", true, "u_rbc"}, {"HBsAg", "Non Reactive", false, "hbsag"},
	} {
		o, ok := BuildText(Row{Name: c.name, Result: c.result, Urine: c.urine, Source: "native"}, "")
		if !ok {
			t.Errorf("%s=%s was not read", c.name, c.result)
			continue
		}
		got := ""
		if e := o.Guide(); e != nil {
			got = e.ID
		}
		if got != c.want || (o.Panel == "Urine") != (got != "" && got[:2] == "u_") {
			t.Errorf("%s=%s: guide %q in panel %q, want %q", c.name, c.result, got, o.Panel, c.want)
		}
	}
}

func TestWordAndScanRowsAreReviewed(t *testing.T) {
	word := func(result, source string) bool {
		o, _ := BuildText(Row{Name: "Nitrite", Result: result, Range: "Negative", Urine: true, Source: source}, "")
		return o.NeedsReview()
	}
	if word("Negative", "native") {
		t.Error("an expected word from the PDF's own text needs no forced check")
	}
	if !word("Positive", "native") || !word("Pending", "native") || !word("Negative", "docintel") {
		t.Error("an unexpected or scanned word result must be checked by a person")
	}
	o, _ := Build(Row{Name: "CA 19-9", Result: "12", Unit: "U/mL", Range: "< 37", Source: "docintel"}, "")
	if !o.NeedsReview() {
		t.Error("a scanned test without a plausibility check must be checked by a person")
	}
	o, _ = Build(Row{Name: "CA 19-9", Result: "12", Unit: "U/mL", Range: "< 37", Source: "native"}, "")
	if o.NeedsReview() || o.Flag != "normal" {
		t.Errorf("review=%v flag=%s", o.NeedsReview(), o.Flag)
	}
}
