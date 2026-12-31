package report

import (
	"bytes"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/biomarkly/biomarkly/internal/pdftext"
)

// A made-up report with its text inside nested form blocks (see tools/gen_forms.py).
func TestReportInsideForms(t *testing.T) {
	data, err := os.ReadFile("../../testdata/forms/forms-4-pages.pdf")
	if err != nil {
		t.Fatal(err)
	}
	rd, err := ReadNative(data, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(rd.ScanPages) != 0 || rd.Sex != "male" || rd.Age != 34 {
		t.Errorf("scan pages %v, sex %q, age %d", rd.ScanPages, rd.Sex, rd.Age)
	}
	var got, words []string
	for _, o := range rd.Observations {
		if o.Text != "" {
			words = append(words, fmt.Sprintf("p%d [%s] %s=%s %s", o.Box.Page, o.Panel, o.RawName, o.Text, o.Flag))
			continue
		}
		code := o.Code
		if code == "" {
			code = "[" + o.Panel + "] " + o.RawName
		}
		got = append(got, fmt.Sprintf("p%d %s %s%g %s", o.Box.Page, code, o.Comparator, o.Value, o.Flag))
	}
	want := []string{
		"p1 glu_f 91.5 normal", "p1 b12 205 low",
		"p2 crp 2.75 high", "p2 k 4.4 normal", "p2 rf <10 normal",
		"p3 chol 221 high", "p3 hdl 51.3 normal",
		"p4 [Urine] Creatinine 88 normal", "p4 [Urine] pH 6.5 normal",
	}
	sort.Strings(got)
	sort.Strings(want)
	if g, w := strings.Join(got, "\n"), strings.Join(want, "\n"); g != w {
		t.Errorf("got:\n%s\nwant:\n%s", g, w)
	}
	if n := strings.Join(words, "; "); n != "p4 [Urine] Colour=Pale Yellow normal; p4 [Urine] Glucose=Negative normal; p4 [Urine] Pus Cells=1-2 normal" {
		t.Errorf("word results = %q", n)
	}
	for _, o := range rd.Observations {
		if o.Code == "chol" && o.BandLabel != "Borderline" {
			t.Errorf("cholesterol band = %q, bands %v", o.BandLabel, o.Bands)
		}
	}
}

// pdfWith builds a one-page PDF whose page and form run the given commands.
func pdfWith(page, form string) []byte {
	var b bytes.Buffer
	var at []int
	b.WriteString("%PDF-1.4\n")
	for i, o := range []string{
		"<</Type/Catalog/Pages 2 0 R>>",
		"<</Type/Pages/Kids[3 0 R]/Count 1/MediaBox[0 0 595 842]>>",
		"<</Type/Page/Parent 2 0 R/Resources<</XObject<</A 5 0 R>>>>/Contents 4 0 R>>",
		fmt.Sprintf("<</Length %d>>stream\n%s\nendstream", len(page), page),
		fmt.Sprintf("<</Type/XObject/Subtype/Form/BBox[0 0 595 842]/Resources<</XObject<</A 5 0 R>>>>/Length %d>>stream\n%s\nendstream", len(form), form),
	} {
		at = append(at, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(at)+1)
	for _, a := range at {
		fmt.Fprintf(&b, "%010d 00000 n \n", a)
	}
	fmt.Fprintf(&b, "trailer<</Size %d/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF", len(at)+1, x)
	return b.Bytes()
}

// A block that draws itself must not hang the server.
func TestFormThatDrawsItself(t *testing.T) {
	if r, err := pdftext.Read(pdfWith("/A Do", "/A Do")); err != nil || len(r.Pages) != 1 {
		t.Errorf("one self-call: %v, %d pages", err, len(r.Pages))
	}
	if _, err := pdftext.Read(pdfWith("/A Do", "/A Do /A Do /A Do")); err == nil {
		t.Error("a block that opens itself three times should be refused")
	}
}
