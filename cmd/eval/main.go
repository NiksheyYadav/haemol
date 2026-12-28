// Command eval scores the reader against the public synthetic test set and
// writes a scoreboard (JSON) that the app serves at /accuracy.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/biomarkly/biomarkly/internal/report"
)

type truthValue struct {
	Name      string   `json:"name"`
	Code      string   `json:"code"`
	Value     float64  `json:"value"`
	Unit      string   `json:"unit"`
	RangeLow  *float64 `json:"range_low"`
	RangeHigh *float64 `json:"range_high"`
	Flag      string   `json:"flag"`
	Page      int      `json:"page"`
}
type truth struct {
	ID     string       `json:"id"`
	Sex    string       `json:"sex"`
	Values []truthValue `json:"values"`
}

// Scoreboard is the published result.
type Scoreboard struct {
	Generated string            `json:"generated"`
	Note      string            `json:"note"`
	Reports   []ReportScore     `json:"reports"`
	Total     Score             `json:"total"`
	Baseline  map[string]string `json:"baseline"`
}
type Score struct {
	Expected    int `json:"expected"`
	Found       int `json:"found"`
	NameMatched int `json:"name_matched"`
	ValueExact  int `json:"value_exact"`
	UnitRight   int `json:"unit_right"`
	RangeRight  int `json:"range_right"`
	FlagRight   int `json:"flag_right"`
	AllRight    int `json:"all_right"`
	Extra       int `json:"extra_rows"`
}
type ReportScore struct {
	ID    string   `json:"id"`
	Path  string   `json:"path"`
	Score Score    `json:"score"`
	Miss  []string `json:"misses,omitempty"`
}

func near(a, b float64) bool { return math.Abs(a-b) <= 1e-6+0.002*math.Abs(b) }
func nearp(a *float64, b *float64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return near(*a, *b)
}

func main() {
	dir := flag.String("dir", "testdata/synth", "folder with synthetic reports")
	out := flag.String("out", "internal/web/static/accuracy.json", "scoreboard file")
	flag.Parse()
	files, _ := filepath.Glob(filepath.Join(*dir, "*.json"))
	sort.Strings(files)
	sb := Scoreboard{
		Generated: time.Now().UTC().Format("2006-01-02"),
		Note:      "Synthetic reports written by the Biomarkly authors, in layouts of common labs. Real-world accuracy can be lower. Re-run with: go run ./cmd/eval",
		Baseline:  map[string]string{"old Biomarkly (April 2026)": "got 2 of 14 values right on the owner's own private report. That is a different report from the ones in this table, so the two numbers cannot be compared. The old code is not run on this set."},
	}
	for _, jf := range files {
		var tr truth
		b, err := os.ReadFile(jf)
		if err != nil || json.Unmarshal(b, &tr) != nil {
			fmt.Fprintln(os.Stderr, "bad truth file", jf)
			os.Exit(1)
		}
		pdfPath := strings.TrimSuffix(jf, ".json") + ".pdf"
		data, err := os.ReadFile(pdfPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "missing", pdfPath)
			os.Exit(1)
		}
		rd, err := report.ReadNative(data, tr.Sex)
		if err != nil {
			fmt.Fprintln(os.Stderr, "read error", pdfPath, err)
			os.Exit(1)
		}
		rs := ReportScore{ID: tr.ID, Path: "native text"}
		used := map[int]bool{}
		for _, tv := range tr.Values {
			rs.Score.Expected++
			idx := -1
			for i, o := range rd.Observations {
				if !used[i] && o.Code == tv.Code {
					idx = i
					break
				}
			}
			if idx < 0 {
				rs.Miss = append(rs.Miss, tv.Name+": not found")
				continue
			}
			used[idx] = true
			o := rd.Observations[idx]
			rs.Score.Found++
			rs.Score.NameMatched++
			ok := true
			if near(o.Value, tv.Value) {
				rs.Score.ValueExact++
			} else {
				ok = false
				rs.Miss = append(rs.Miss, fmt.Sprintf("%s: value %g, expected %g", tv.Name, o.Value, tv.Value))
			}
			if o.Unit == tv.Unit {
				rs.Score.UnitRight++
			} else {
				ok = false
				rs.Miss = append(rs.Miss, fmt.Sprintf("%s: unit %q, expected %q", tv.Name, o.Unit, tv.Unit))
			}
			if nearp(o.RangeLow, tv.RangeLow) && nearp(o.RangeHigh, tv.RangeHigh) {
				rs.Score.RangeRight++
			} else {
				ok = false
				rs.Miss = append(rs.Miss, fmt.Sprintf("%s: range differs", tv.Name))
			}
			if o.Flag == tv.Flag {
				rs.Score.FlagRight++
			} else {
				ok = false
				rs.Miss = append(rs.Miss, fmt.Sprintf("%s: flag %s, expected %s", tv.Name, o.Flag, tv.Flag))
			}
			if o.Box.Page == tv.Page && o.Box.X1 > o.Box.X0 {
				// page link present
			} else {
				ok = false
				rs.Miss = append(rs.Miss, tv.Name+": no page box")
			}
			if ok {
				rs.Score.AllRight++
			}
		}
		for i := range rd.Observations {
			if !used[i] {
				rs.Score.Extra++
				rs.Miss = append(rs.Miss, "extra row: "+rd.Observations[i].RawName)
			}
		}
		sb.Reports = append(sb.Reports, rs)
		t := &sb.Total
		t.Expected += rs.Score.Expected
		t.Found += rs.Score.Found
		t.NameMatched += rs.Score.NameMatched
		t.ValueExact += rs.Score.ValueExact
		t.UnitRight += rs.Score.UnitRight
		t.RangeRight += rs.Score.RangeRight
		t.FlagRight += rs.Score.FlagRight
		t.AllRight += rs.Score.AllRight
		t.Extra += rs.Score.Extra
	}
	enc, _ := json.MarshalIndent(sb, "", " ")
	if err := os.WriteFile(*out, enc, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, r := range sb.Reports {
		fmt.Printf("%-28s expected %2d  found %2d  all-right %2d  extra %d\n", r.ID, r.Score.Expected, r.Score.Found, r.Score.AllRight, r.Score.Extra)
		for _, m := range r.Miss {
			fmt.Println("    -", m)
		}
	}
	fmt.Printf("TOTAL: %d of %d values fully right (value, unit, range, flag, page box); %d extra rows\n", sb.Total.AllRight, sb.Total.Expected, sb.Total.Extra)
}
