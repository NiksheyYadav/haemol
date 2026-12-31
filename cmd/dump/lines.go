package main

import (
	"fmt"
	"os"

	"github.com/biomarkly/biomarkly/internal/pdftext"
	"github.com/biomarkly/biomarkly/internal/words"
)

// printLines shows the grouped lines of a PDF, for finding why a row was missed.
func printLines(data []byte) {
	pr, err := pdftext.Read(data)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var all []words.Word
	for _, p := range pr.Pages {
		all = append(all, p.Words...)
	}
	for _, l := range words.Lines(all) {
		fmt.Println(l)
	}
}
