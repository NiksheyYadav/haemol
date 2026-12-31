// Command dump prints what the reader finds in a PDF (developer tool).
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/biomarkly/biomarkly/internal/report"
)

func main() {
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	if len(os.Args) > 2 && os.Args[2] == "-lines" {
		printLines(data)
		return
	}
	rd, err := report.ReadNative(data, "")
	if err != nil {
		panic(err)
	}
	fmt.Println("sex:", rd.Sex, "age:", rd.Age, "pages:", rd.Pages, "scan:", rd.ScanPages)
	for _, o := range rd.Observations {
		b, _ := json.Marshal(map[string]any{"n": o.RawName, "c": o.Code, "v": o.Value, "t": o.Text, "p": o.Panel, "known": o.Guide() != nil, "review": o.NeedsReview(), "u": o.Unit, "rt": o.RangeText, "rraw": o.RangeRaw, "src": o.RangeSource, "f": o.Flag, "lf": o.LabFlag, "conf": o.Confidence, "notes": o.Notes, "chk": o.Checks})
		fmt.Println(string(b))
	}
}
