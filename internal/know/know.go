// Package know is the test guide: what each test is, why it is done, what moves
// it and what a person can do, written for India. It is general information.
// It names common reasons for a value, but never says that a reader has one.
package know

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/biomarkly/biomarkly/internal/catalog"
)

//go:embed guide1.txt
var guide1 string

//go:embed guide2.txt
var guide2 string

// Source is a page that backs an entry.
type Source struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// Entry is the guide text for one test.
type Entry struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Group   string   `json:"group"`
	Aliases []string `json:"aliases,omitempty"`
	What    string   `json:"what"`
	Why     string   `json:"why"`
	High    string   `json:"high"`
	Low     string   `json:"low"`
	DoHigh  string   `json:"do_high"`
	DoLow   string   `json:"do_low"`
	Soon    string   `json:"soon,omitempty"`  // signs that should not wait
	India   string   `json:"india,omitempty"` // good to know in India
	Sources []Source `json:"sources"`
}

// Urine reports whether the entry is a urine test read from a urine sample.
func (e *Entry) Urine() bool { return e.Group == "Urine" }

const medline = "https://medlineplus.gov/"

var named = map[string]Source{
	"nin":       {"ICMR-NIN, Dietary Guidelines for Indians: A Manual (2011)", "https://www.nin.res.in/downloads/DietaryGuidelinesforNINwebsite.pdf"},
	"nin24":     {"ICMR-NIN guidelines 2024, reported by All India Radio News", "https://newsonair.gov.in/icmr-releases-upgraded-dietary-guidelines-for-indians"},
	"unicef":    {"UNICEF India, Everything you need to know about anaemia", "https://www.unicef.org/india/stories/everything-you-need-know-about-anaemia"},
	"rssdi":     {"RSSDI-ESI recommendations for type 2 diabetes in India (2020)", "https://pmc.ncbi.nlm.nih.gov/articles/PMC7328526"},
	"csi":       {"Cardiological Society of India, guidelines for dyslipidemia", "https://pmc.ncbi.nlm.nih.gov/articles/PMC11019331"},
	"vitdindia": {"Vitamin D deficiency in India: an expert group consensus (2025)", "https://pmc.ncbi.nlm.nih.gov/articles/PMC11964374/"},
	"b12india":  {"Vitamin B12 deficiency in northern India (study)", "https://pubmed.ncbi.nlm.nih.gov/36119310/"},
	"hbindia":   {"HbA1c can mislead in India, Lancet analysis reported by Business Today (2026)", "https://www.businesstoday.in/industry/pharma/story/hba1c-only-diagnosis-may-misclassify-diabetes-in-india-lancet-warns-515174-2026-02-09"},
	"nafld":     {"Health Ministry of India on fatty liver (Press Information Bureau)", "https://pib.gov.in/PressReleasePage.aspx?PRID=1699904"},
}

var (
	all   []*Entry
	byID  = map[string]*Entry{}
	blood = map[string]*Entry{}
	urine = map[string]*Entry{}
)

// All returns every entry in guide order.
func All() []*Entry { return all }

// ByID finds an entry by its id. Catalog codes are ids too.
func ByID(id string) *Entry { return byID[id] }

var qualifiers = []string{" serum", " plasma", " blood", " whole blood", " calculated", " quantitative", " qualitative", " by elisa", " clia", " level", " test"}

func find(m map[string]*Entry, raw string) *Entry {
	try := func(n string) *Entry {
		if e := m[n]; e != nil {
			return e
		}
		for _, p := range []string{"serum ", "s ", "plasma ", "blood ", "urine ", "urinary "} {
			if e := m[strings.TrimPrefix(n, p)]; e != nil {
				return e
			}
		}
		for _, q := range qualifiers {
			if e := m[strings.TrimSuffix(n, q)]; e != nil {
				return e
			}
		}
		return nil
	}
	if e := try(catalog.Norm(raw)); e != nil {
		return e
	}
	// "Long name (SHORT)": try each part
	if i := strings.Index(raw, "("); i > 0 {
		if e := try(catalog.Norm(raw[:i])); e != nil {
			return e
		}
		if j := strings.Index(raw, ")"); j > i {
			return try(catalog.Norm(raw[i+1 : j]))
		}
	}
	return nil
}

// Lookup finds the entry for a printed test name. fromUrine means the sample was
// urine, where names such as "Glucose" or "RBC" are different tests.
func Lookup(name string, fromUrine bool) *Entry {
	n := catalog.Norm(name)
	if n == "" {
		return nil
	}
	if fromUrine || strings.HasPrefix(n, "urine ") || strings.HasSuffix(n, " urine") {
		if e := find(urine, name); e != nil {
			return e
		}
		for _, id := range []string{"acr", "umalb", "upcr"} {
			if e := find(blood, name); e != nil && e.ID == id {
				return e
			}
		}
		return nil // a blood entry would explain the wrong test
	}
	if t := catalog.Lookup(name); t != nil {
		return byID[t.Code]
	}
	if e := find(blood, name); e != nil {
		return e
	}
	return find(urine, name)
}

// LookupWord is Lookup for a result printed as a word or a span. "Glucose: Nil"
// and "RBC: 1-2" can only come from a urine test.
func LookupWord(name string, fromUrine bool) *Entry {
	if e := find(urine, name); e != nil {
		return e
	}
	return Lookup(name, fromUrine)
}

func source(ref string) (Source, bool) {
	if s, ok := strings.CutPrefix(ref, "ml:"); ok {
		return Source{"MedlinePlus, US National Library of Medicine", medline + "lab-tests/" + s + "/"}, true
	}
	if s, ok := strings.CutPrefix(ref, "mltop:"); ok {
		return Source{"MedlinePlus, US National Library of Medicine", medline + s}, true
	}
	s, ok := named[ref]
	return s, ok
}

func parse(text string) error {
	tips := map[string]string{}
	var e *Entry
	expand := func(s string) (string, error) {
		words := strings.Fields(s)
		for i, w := range words {
			if strings.HasPrefix(w, "@") {
				t, ok := tips[w[1:]]
				if !ok {
					return "", fmt.Errorf("unknown shared advice %q", w)
				}
				words[i] = t
			}
		}
		return strings.Join(words, " "), nil
	}
	for n, line := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		bad := func(msg string) error { return fmt.Errorf("guide line %d: %s: %.60s", n+1, msg, line) }
		switch {
		case line == "" || line[0] == '#':
		case line[0] == '@':
			k, v, ok := strings.Cut(line[1:], ": ")
			if !ok {
				return bad("bad shared advice")
			}
			tips[k] = v
		case strings.HasPrefix(line, "= "):
			f := strings.Split(line[2:], "|")
			if len(f) != 4 {
				return bad("a title needs 4 parts")
			}
			e = &Entry{ID: strings.TrimSpace(f[0]), Name: strings.TrimSpace(f[1]), Group: strings.TrimSpace(f[2])}
			if byID[e.ID] != nil {
				return bad("id used twice")
			}
			byID[e.ID] = e
			all = append(all, e)
			m := blood
			if e.Urine() {
				m = urine
			}
			names := []string{}
			for _, a := range strings.Split(f[3], ";") {
				if a = strings.TrimSpace(a); a != "" {
					names = append(names, a)
				}
			}
			e.Aliases = names
			for _, a := range append(names, e.Name) {
				k := catalog.Norm(a)
				if o := m[k]; o != nil && o != e {
					return bad("name " + a + " already belongs to " + o.ID)
				}
				m[k] = e
			}
		default:
			k, v, ok := strings.Cut(line, ": ")
			if !ok || e == nil {
				return bad("unknown line")
			}
			v, err := expand(v)
			if err != nil {
				return bad(err.Error())
			}
			switch k {
			case "w":
				e.What = v
			case "y":
				e.Why = v
			case "h":
				e.High = v
			case "l":
				e.Low = v
			case "H":
				e.DoHigh = v
			case "L":
				e.DoLow = v
			case "d":
				e.Soon = v
			case "i":
				e.India = v
			case "s":
				for _, ref := range strings.Fields(v) {
					s, ok := source(ref)
					if !ok {
						return bad("unknown source " + ref)
					}
					e.Sources = append(e.Sources, s)
				}
			default:
				return bad("unknown field")
			}
		}
	}
	return nil
}

func init() {
	if err := parse(guide1 + "\n" + guide2); err != nil {
		panic(err)
	}
	for _, t := range catalog.All() { // so that a search for "TLC" or "SGPT" finds its test
		if e := byID[t.Code]; e != nil {
			e.Aliases = append(append([]string{}, t.Aliases...), e.Aliases...)
		}
	}
}
