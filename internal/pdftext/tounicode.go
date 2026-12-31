package pdftext

import (
	"encoding/hex"
	"io"
	"regexp"
	"strings"
	"unicode/utf16"

	"github.com/ledongthuc/pdf"
)

// codeTable maps character codes to text, from a font's ToUnicode table. The
// library's own parser gives up on some valid tables and returns raw codes.
type codeTable map[string]string

var (
	bfSection = regexp.MustCompile(`(?s)beginbf(char|range)(.*?)endbf`)
	bfToken   = regexp.MustCompile(`<([0-9A-Fa-f\s]*)>|\[|\]`)
)

const maxTable = 4 << 20

func readCodeTable(v pdf.Value) codeTable {
	if v.Kind() != pdf.Stream {
		return nil
	}
	rd := v.Reader()
	defer rd.Close()
	raw, err := io.ReadAll(io.LimitReader(rd, maxTable))
	if err != nil {
		return nil
	}
	t := codeTable{}
	for _, s := range bfSection.FindAllSubmatch(raw, -1) {
		var tok []string // decoded bytes; "[" and "]" are kept with a marker
		for _, m := range bfToken.FindAllSubmatch(s[2], -1) {
			if m[0][0] != '<' {
				tok = append(tok, "\xff["+string(m[0]))
				continue
			}
			h := strings.Join(strings.Fields(string(m[1])), "")
			if len(h)%2 == 1 {
				h += "0"
			}
			b, _ := hex.DecodeString(h)
			tok = append(tok, string(b))
		}
		if string(s[1]) == "char" {
			for i := 0; i+1 < len(tok); i += 2 {
				t[tok[i]] = fromUTF16(tok[i+1])
			}
			continue
		}
		for i := 0; i+2 < len(tok); {
			lo, hi, to := tok[i], tok[i+1], tok[i+2]
			i += 3
			if len(lo) != len(hi) || lo == "" {
				continue
			}
			if to == "\xff[[" { // one text for each code
				for c := lo; i < len(tok) && tok[i] != "\xff[]"; i++ {
					t[c] = fromUTF16(tok[i])
					c = next(c)
				}
				i++
				continue
			}
			for c, n := lo, 0; n < 1<<16; n++ {
				t[c] = fromUTF16(to)
				if c == hi {
					break
				}
				c, to = next(c), next(to)
			}
		}
	}
	if len(t) == 0 {
		return nil
	}
	return t
}

// next adds one to a big-endian number held in a string.
func next(s string) string {
	b := []byte(s)
	for i := len(b) - 1; i >= 0; i-- {
		b[i]++
		if b[i] != 0 {
			break
		}
	}
	return string(b)
}

func fromUTF16(s string) string {
	if len(s) == 1 {
		return string(rune(s[0]))
	}
	var u []uint16
	for i := 0; i+1 < len(s); i += 2 {
		u = append(u, uint16(s[i])<<8|uint16(s[i+1]))
	}
	return string(utf16.Decode(u))
}
