package words

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	sexRe = regexp.MustCompile(`(?i)\b(?:sex|gender)\s*[:/\-]?\s*(male|female|m|f)\b|\bage\s*/\s*sex\s*[:\-]?\s*\d+\s*(?:y|yrs?|years?)?\s*/\s*(male|female|m|f)\b|\b\d+\s*(?:y|yrs?|years?)\s*(?:\d+\s*(?:m|mos?|months?)\s*)?(?:\d+\s*(?:d|days?)\s*)?/\s*(male|female|m|f)\b|\((m|f)\)`)
	ageRe = regexp.MustCompile(`(?i)\bage\s*[:/\-]?\s*(\d{1,3})\b|\b(\d{1,3})\s*(?:y|yrs?|years?)\s*(?:\d+\s*(?:m|mos?|months?)\s*)?(?:\d+\s*(?:d|days?)\s*)?/`)
)

// HeaderFacts looks at the first lines of the first page for sex and age.
// They are used only to pick a sex-specific range, never stored as identity.
func HeaderFacts(ws []Word) (string, int) {
	var head []string
	lines := groupLines(ws)
	for i, l := range lines {
		if l.page != 1 && i > 0 && l.page != lines[0].page {
			break
		}
		if i > 14 {
			break
		}
		head = append(head, l.text())
	}
	text := strings.Join(head, "\n")
	sex := ""
	if m := sexRe.FindStringSubmatch(text); m != nil {
		for _, g := range m[1:] {
			if g != "" {
				switch strings.ToLower(g)[0] {
				case 'm':
					sex = "male"
				case 'f':
					sex = "female"
				}
				break
			}
		}
	}
	age := 0
	if m := ageRe.FindStringSubmatch(text); m != nil {
		for _, g := range m[1:] {
			if g != "" {
				age, _ = strconv.Atoi(g)
				break
			}
		}
	}
	return sex, age
}
