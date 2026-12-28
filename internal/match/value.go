package match

import (
	"regexp"
	"strconv"
	"strings"
)

// Result is a parsed "result" cell.
type Result struct {
	Value      float64
	Comparator string // "<", ">", or ""
	LabFlag    string // "H", "L", "C" (critical) or ""
	UnitText   string // anything unit-like found in the cell
	OK         bool
}

var resultRe = regexp.MustCompile(`^\s*([<>]=?|≤|≥)?\s*(\d{1,3}(?:,\d{3})+|\d+)(\.\d+)?\s*(.*)$`)
var flagTokRe = regexp.MustCompile(`(?i)^(h|l|hh|ll|high|low|critical|crit|\*|↑|↓|abnormal|h\*|l\*)$`)

// ParseResult reads cells like "14.2", "14.2 H", "H 14.2", "<0.5", "7,500 /cumm".
func ParseResult(cell string) Result {
	var res Result
	s := strings.TrimSpace(cell)
	// leading flag token
	parts := strings.Fields(s)
	if len(parts) >= 2 && flagTokRe.MatchString(parts[0]) {
		res.LabFlag = normFlag(parts[0])
		s = strings.Join(parts[1:], " ")
	}
	m := resultRe.FindStringSubmatch(s)
	if m == nil {
		return res
	}
	intPart := strings.ReplaceAll(m[2], ",", "")
	v, err := strconv.ParseFloat(intPart+m[3], 64)
	if err != nil {
		return res
	}
	res.Value, res.OK = v, true
	res.Comparator = strings.NewReplacer("≤", "<", "≥", ">", "=", "").Replace(m[1])
	for _, tok := range strings.Fields(m[4]) {
		if flagTokRe.MatchString(tok) {
			if res.LabFlag == "" {
				res.LabFlag = normFlag(tok)
			}
			continue
		}
		if res.UnitText == "" {
			res.UnitText = tok
		} else {
			res.UnitText += " " + tok
		}
	}
	return res
}

func normFlag(t string) string {
	switch strings.ToLower(strings.TrimRight(t, "*")) {
	case "h", "high", "hh", "↑", "abnormal":
		return "H"
	case "l", "low", "ll", "↓":
		return "L"
	case "critical", "crit":
		return "C"
	}
	return "A" // "*" = abnormal, direction unknown
}
