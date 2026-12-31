// Package report ties the readers and the matcher together.
package report

import (
	"github.com/biomarkly/biomarkly/internal/match"
	"github.com/biomarkly/biomarkly/internal/pdftext"
	"github.com/biomarkly/biomarkly/internal/words"
)

// Read is the outcome of reading one file.
type Read struct {
	Observations []match.Observation
	Pages        int
	ScanPages    []int  // pages with no usable text, which need OCR
	Sex          string // read from the report header, "" if not found
	Age          int
}

// ReadNative reads a PDF using only its own text.
func ReadNative(data []byte, sexHint string) (Read, error) {
	pr, err := pdftext.Read(data)
	if err != nil {
		return Read{}, err
	}
	var all []words.Word
	for _, p := range pr.Pages {
		all = append(all, p.Words...)
	}
	rd := Build(all, "native", len(pr.Pages), pr.ScanPages, sexHint)
	match.ReportChecks(rd.Observations)
	return rd, nil
}

// Build turns words from any source into checked observations.
func Build(ws []words.Word, source string, pages int, scan []int, sexHint string) Read {
	rd := Read{Pages: pages, ScanPages: scan}
	rd.Sex, rd.Age = words.HeaderFacts(ws)
	sex := rd.Sex
	if sex == "" {
		sex = sexHint
	}
	rows, wordRows := words.ExtractAll(ws, source)
	for _, row := range rows {
		if o, ok := match.Build(row, sex); ok {
			rd.Observations = append(rd.Observations, o)
		}
	}
	for _, row := range wordRows {
		if o, ok := match.BuildText(row, sex); ok {
			rd.Observations = append(rd.Observations, o)
		}
	}
	return rd
}
