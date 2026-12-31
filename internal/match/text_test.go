package match

import "testing"

func TestCompareText(t *testing.T) {
	for _, c := range []struct{ text, want, flag string }{
		{"Negative", "Negative", "normal"}, {"Nil", "Absent", "normal"}, {"Non Reactive", "Non-Reactive", "normal"}, {"Not Detected", "Not Detected", "normal"},
		{"Detected", "Not Detected", "differs"}, {"Reactive", "Non Reactive", "differs"}, {"Trace", "Negative", "differs"}, {"2+", "Negative", "differs"},
		{"Positive", "Negative", "differs"}, {"1-2", "0-5", "normal"}, {"1-2", "0 - 5", "normal"}, {"8-10", "0-5", "high"}, {"1-2", "Nil", "differs"},
		{"Nil", "0-5", "normal"}, {"Pale Yellow", "Pale Yellow", "normal"}, {"Yellow", "Pale Yellow", "normal"}, {"Slightly Hazy", "Clear", "differs"},
		{"Normal", "Normal", "normal"}, {"1:40", "<1:80", "normal"}, {"1:160", "<1:80", "high"}, {"1:80", "<1:80", "high"}, {"1:80", "upto 1:80", "normal"},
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
