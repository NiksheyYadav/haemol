// Command smoke runs the safety checks against a RUNNING Biomarkly (local or live):
//
//	go run ./cmd/smoke https://<address> testdata/synth [-caps]
//
// It signs up two throwaway accounts, uploads an invented (synthetic) report, and checks that
// one account cannot see another's data, that explanation waits for confirmation, that delete
// works, and (with -caps) that the per-account upload limit works. It deletes what it made.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var failures int

func check(name string, ok bool, detail string) {
	if ok {
		fmt.Printf("PASS  %s\n", name)
	} else {
		failures++
		fmt.Printf("FAIL  %s  %s\n", name, detail)
	}
}

type cl struct {
	base string
	c    *http.Client
}

func newCl(base string) *cl {
	j, _ := cookiejar.New(nil)
	return &cl{strings.TrimRight(base, "/"), &http.Client{Jar: j, Timeout: 60 * time.Second}}
}

func (c *cl) do(method, path string, body any, form []byte, ct string) (int, []byte) {
	var rd io.Reader
	if form != nil {
		rd = bytes.NewReader(form)
	} else if body != nil {
		b, _ := json.Marshal(body)
		rd, ct = bytes.NewReader(b), "application/json"
	}
	req, _ := http.NewRequest(method, c.base+path, rd)
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	req.Header.Set("X-Biomarkly", "1")
	resp, err := c.c.Do(req)
	if err != nil {
		return 0, []byte(err.Error())
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}

func upload(c *cl, data []byte) (int, string) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, _ := w.CreateFormFile("file", "smoke.pdf")
	fw.Write(data)
	w.Close()
	code, body := c.do("POST", "/api/reports", nil, buf.Bytes(), w.FormDataContentType())
	var r struct{ ID string }
	json.Unmarshal(body, &r)
	return code, r.ID
}

func main() {
	caps := flag.Bool("caps", false, "also test the per-account upload limit (uses upload quota)")
	flag.Parse()
	if flag.NArg() < 2 {
		fmt.Println("usage: smoke <base url> <testdata/synth dir> [-caps]")
		os.Exit(2)
	}
	base, dir := flag.Arg(0), flag.Arg(1)
	pdf, err := os.ReadFile(filepath.Join(dir, "synth-D-fourteen.pdf"))
	if err != nil {
		fmt.Println(err)
		os.Exit(2)
	}
	anon := newCl(base)
	code, _ := anon.do("GET", "/healthz", nil, nil, "")
	check("health endpoint", code == 200, fmt.Sprint(code))
	code, _ = anon.do("GET", "/readyz", nil, nil, "")
	check("ready endpoint (database reachable)", code == 200, fmt.Sprint(code))
	code, _ = anon.do("GET", "/api/reports", nil, nil, "")
	check("anonymous caller is refused", code == 401, fmt.Sprint(code))

	stamp := time.Now().UnixNano()
	mk := func(tag string) *cl {
		c := newCl(base)
		code, body := c.do("POST", "/api/signup", map[string]any{"email": fmt.Sprintf("smoke-%s-%d@example.invalid", tag, stamp), "password": "smoke test password 123", "agree": true}, nil, "")
		check("sign up "+tag, code == 201, fmt.Sprint(code, string(body)))
		return c
	}
	a, b := mk("a"), mk("b")
	code, id := upload(a, pdf)
	check("A uploads a synthetic report", code == 202 && id != "", fmt.Sprint(code))
	var rv struct {
		Report       struct{ Status string }
		Observations []struct {
			ID  string
			Obs struct{ Code string }
		}
	}
	for i := 0; i < 90; i++ {
		_, body := a.do("GET", "/api/reports/"+id, nil, nil, "")
		json.Unmarshal(body, &rv)
		if rv.Report.Status != "reading" {
			break
		}
		time.Sleep(time.Second)
	}
	check("report is read (status review)", rv.Report.Status == "review", rv.Report.Status)
	check("14 values were read", len(rv.Observations) == 14, fmt.Sprint(len(rv.Observations)))
	oid := ""
	if len(rv.Observations) > 0 {
		oid = rv.Observations[0].ID
	}
	code, _ = a.do("GET", "/api/reports/"+id+"/results", nil, nil, "")
	check("no explanation before confirming", code == 409, fmt.Sprint(code))

	// B tries A's ids on every route
	type try struct{ m, p string }
	for _, t := range []try{{"GET", ""}, {"GET", "/file"}, {"GET", "/results"}, {"GET", "/export.csv"}, {"GET", "/export.fhir.json"}, {"POST", "/confirm"}, {"POST", "/keep"}, {"POST", "/retry"}, {"POST", "/observations"}, {"PATCH", "/observations/" + oid}, {"DELETE", "/observations/" + oid}, {"DELETE", ""}} {
		code, _ := b.do(t.m, "/api/reports/"+id+t.p, map[string]any{"name": "x", "value": "1", "keep": true}, nil, "")
		check("B gets 404 for "+t.m+" report"+t.p, code == 404, fmt.Sprint(code))
	}
	_, lst := b.do("GET", "/api/reports", nil, nil, "")
	check("B's list does not show A's report", !strings.Contains(string(lst), id), "")

	code, _ = a.do("POST", "/api/reports/"+id+"/confirm", map[string]any{"reviewed": []string{}}, nil, "")
	check("A confirms the values", code == 200, fmt.Sprint(code))
	code, body := a.do("GET", "/api/reports/"+id+"/results", nil, nil, "")
	check("A gets both views after confirming", code == 200 && strings.Contains(string(body), "patient") && strings.Contains(string(body), "medical"), fmt.Sprint(code))
	code, _ = a.do("GET", "/api/reports/"+id+"/export.fhir.json", nil, nil, "")
	check("A can export FHIR", code == 200, fmt.Sprint(code))

	code, _ = a.do("DELETE", "/api/reports/"+id, nil, nil, "")
	check("A deletes the report", code == 200, fmt.Sprint(code))
	code, _ = a.do("GET", "/api/reports/"+id, nil, nil, "")
	check("deleted report is gone", code == 404, fmt.Sprint(code))
	code, _ = a.do("GET", "/api/reports/"+id+"/file", nil, nil, "")
	check("deleted file is gone", code == 404, fmt.Sprint(code))

	if *caps {
		n := 0
		var last int
		for i := 0; i < 12; i++ {
			last, _ = upload(a, pdf)
			if last != 202 {
				break
			}
			n++
		}
		check(fmt.Sprintf("per-account daily upload limit stops uploads (after %d)", n), last == 429, fmt.Sprint(last))
	}
	for _, c := range []*cl{a, b} {
		code, _ = c.do("DELETE", "/api/me", nil, nil, "")
		check("throwaway account deleted", code == 200, fmt.Sprint(code))
	}
	code, _ = a.do("GET", "/api/reports", nil, nil, "")
	check("deleted account cannot sign in again with its session", code == 401, fmt.Sprint(code))
	if failures > 0 {
		fmt.Printf("\n%d CHECK(S) FAILED\n", failures)
		os.Exit(1)
	}
	fmt.Println("\nALL CHECKS PASSED")
}
