package web

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"

	"github.com/biomarkly/biomarkly/internal/store"
)

var testDBURL string

func TestMain(m *testing.M) {
	if u := os.Getenv("TEST_DATABASE_URL"); u != "" {
		testDBURL = u
		os.Exit(m.Run())
	}
	dir, _ := os.MkdirTemp("", "bmpg")
	pg := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().
		Port(54329).DataPath(filepath.Join(dir, "data")).RuntimePath(filepath.Join(dir, "run")).BinariesPath(filepath.Join(os.TempDir(), "bm-pg-bin")).
		Username("bm").Password("bm").Database("bm").StartTimeout(90 * time.Second))
	if err := pg.Start(); err != nil {
		fmt.Println("cannot start test postgres:", err)
		os.Exit(1)
	}
	testDBURL = "postgres://bm:bm@localhost:54329/bm?sslmode=disable"
	code := m.Run()
	pg.Stop()
	os.RemoveAll(dir)
	os.Exit(code)
}

type env struct {
	t   *testing.T
	srv *httptest.Server
	s   *Server
	st  *store.Store
}

func newEnv(t *testing.T, tweak func(*Config)) *env {
	t.Helper()
	ctx := context.Background()
	st, err := store.New(ctx, testDBURL)
	if err != nil {
		t.Fatal(err)
	}
	cfg := LoadConfig()
	cfg.DatabaseURL = testDBURL
	cfg.SignupsPerIPHour = 1000
	cfg.MaxUploadsPerDay = 50
	cfg.GlobalUploadsDay = 1000
	cfg.GlobalSignupsDay = 100000
	if tweak != nil {
		tweak(&cfg)
	}
	s := New(ctx, cfg, st, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(func() { ts.Close(); st.Close() })
	return &env{t, ts_(ts), s, st}
}

func ts_(s *httptest.Server) *httptest.Server { return s }

type client struct {
	e  *env
	c  *http.Client
	em string
}

var counter int

func (e *env) newUser() *client {
	e.t.Helper()
	counter++
	jar, _ := cookiejar.New(nil)
	c := &client{e: e, c: &http.Client{Jar: jar}, em: fmt.Sprintf("user%d_%d@example.com", counter, time.Now().UnixNano())}
	code, body := c.do("POST", "/api/signup", map[string]any{"email": c.em, "password": "correct horse battery", "agree": true}, nil)
	if code != 201 {
		e.t.Fatalf("signup %d %s", code, body)
	}
	return c
}

func (c *client) do(method, path string, body any, form *multipartBody) (int, []byte) {
	var rd io.Reader
	var ct string
	if form != nil {
		rd, ct = bytes.NewReader(form.data), form.ct
	} else if body != nil {
		b, _ := json.Marshal(body)
		rd, ct = bytes.NewReader(b), "application/json"
	}
	req, _ := http.NewRequest(method, c.e.srv.URL+path, rd)
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	req.Header.Set("X-Biomarkly", "1")
	resp, err := c.c.Do(req)
	if err != nil {
		c.e.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}

type multipartBody struct {
	data []byte
	ct   string
}

func fileForm(name string, data []byte) *multipartBody {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, _ := w.CreateFormFile("file", name)
	fw.Write(data)
	w.Close()
	return &multipartBody{buf.Bytes(), w.FormDataContentType()}
}

func synth(t *testing.T, rel string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", rel))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (c *client) uploadPDF(rel string) string {
	c.e.t.Helper()
	code, body := c.do("POST", "/api/reports", nil, fileForm("report.pdf", synth(c.e.t, rel)))
	if code != 202 {
		c.e.t.Fatalf("upload %d %s", code, body)
	}
	var r struct{ ID string }
	json.Unmarshal(body, &r)
	return r.ID
}

type reportResp struct {
	Report struct {
		Status string `json:"status"`
	} `json:"report"`
	Observations []struct {
		ID          string `json:"id"`
		NeedsReview bool   `json:"needs_review"`
		Obs         struct {
			Code string  `json:"code"`
			Val  float64 `json:"value"`
		} `json:"obs"`
	} `json:"observations"`
}

func (c *client) waitReview(id string) reportResp {
	c.e.t.Helper()
	for i := 0; i < 100; i++ {
		code, body := c.do("GET", "/api/reports/"+id, nil, nil)
		if code != 200 {
			c.e.t.Fatalf("get report %d %s", code, body)
		}
		var r reportResp
		json.Unmarshal(body, &r)
		if r.Report.Status != "reading" {
			return r
		}
		time.Sleep(100 * time.Millisecond)
	}
	c.e.t.Fatal("report never finished reading")
	return reportResp{}
}

// ---------------------------------------------------------------------------

func TestEveryAuthedRouteRejectsAnonymous(t *testing.T) {
	e := newEnv(t, nil)
	anon := &http.Client{}
	checked := 0
	for _, r := range e.s.Routes {
		if r.Public {
			continue
		}
		parts := strings.SplitN(r.Pattern, " ", 2)
		path := strings.NewReplacer("{id}", store.NewID(), "{oid}", store.NewID()).Replace(parts[1])
		req, _ := http.NewRequest(parts[0], e.srv.URL+path, nil)
		req.Header.Set("X-Biomarkly", "1")
		resp, err := anon.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 401 {
			t.Errorf("%s answered %d to an anonymous caller, want 401", r.Pattern, resp.StatusCode)
		}
		checked++
	}
	if checked < 15 {
		t.Errorf("only %d authed routes were checked; the list looks too short", checked)
	}
}

func TestCrossAccountIsolation(t *testing.T) {
	e := newEnv(t, nil)
	a, b := e.newUser(), e.newUser()
	id := a.uploadPDF("synth/synth-A-cbc-lipid-lft.pdf")
	rv := a.waitReview(id)
	if len(rv.Observations) == 0 {
		t.Fatal("no values read")
	}
	oid := rv.Observations[0].ID
	if code, _ := a.do("POST", "/api/reports/"+id+"/confirm", map[string]any{"reviewed": []string{}}, nil); code != 200 {
		t.Fatalf("confirm failed %d", code)
	}

	// B tries every route that takes an id, with A's ids. Each must look exactly like "not found".
	for _, r := range e.s.Routes {
		if r.Public || !strings.Contains(r.Pattern, "{id}") {
			continue
		}
		parts := strings.SplitN(r.Pattern, " ", 2)
		path := strings.NewReplacer("{id}", id, "{oid}", oid).Replace(parts[1])
		var body any
		if parts[0] != "GET" && parts[0] != "DELETE" {
			body = map[string]any{"name": "x", "value": "1", "keep": true, "reviewed": []string{oid}}
		}
		code, resp := b.do(parts[0], path, body, nil)
		if code != 404 {
			t.Errorf("B got %d from %s on A's report, want 404 (%s)", code, r.Pattern, resp)
		}
	}
	// B's own list shows nothing of A's
	_, lb := b.do("GET", "/api/reports", nil, nil)
	if strings.Contains(string(lb), id) {
		t.Error("B can see A's report in the list")
	}
	// A's data is untouched after B's attempts (including DELETE)
	code, _ := a.do("GET", "/api/reports/"+id+"/results", nil, nil)
	if code != 200 {
		t.Errorf("A lost access to their own report after B's attempts: %d", code)
	}
}

func TestConfirmGateAndExplanationGate(t *testing.T) {
	e := newEnv(t, nil)
	u := e.newUser()
	id := u.uploadPDF("synth-review/synth-G-needs-review.pdf")
	rv := u.waitReview(id)
	need := []string{}
	for _, o := range rv.Observations {
		if o.NeedsReview {
			need = append(need, o.ID)
		}
	}
	if len(need) < 2 {
		t.Fatalf("expected the misread and the unknown test to need review, got %d", len(need))
	}
	// no explanation before confirm
	if code, _ := u.do("GET", "/api/reports/"+id+"/results", nil, nil); code != 409 {
		t.Errorf("results before confirm = %d, want 409", code)
	}
	// confirm without looking at the flagged values is refused
	if code, _ := u.do("POST", "/api/reports/"+id+"/confirm", map[string]any{"reviewed": []string{}}, nil); code != 409 {
		t.Errorf("confirm without review = %d, want 409", code)
	}
	// after reviewing them it works
	if code, b := u.do("POST", "/api/reports/"+id+"/confirm", map[string]any{"reviewed": need}, nil); code != 200 {
		t.Fatalf("confirm = %d %s", code, b)
	}
	code, body := u.do("GET", "/api/reports/"+id+"/results", nil, nil)
	if code != 200 {
		t.Fatalf("results %d", code)
	}
	// The guide names common reasons in general. It never tells the reader that they have one.
	low := strings.ToLower(string(body))
	for _, d := range []string{"anaemia", "anemia", "diabetes", "cancer", "an infection", "thalassaemia", "hepatitis"} {
		for _, p := range []string{"you have ", "you may have ", "you probably have ", "this means "} {
			if strings.Contains(strings.ReplaceAll(low, "if you have ", ""), p+d) {
				t.Errorf("explanation says %q", p+d)
			}
		}
	}
	// an edit after confirming reopens the report and withdraws the explanation
	oid := rv.Observations[0].ID
	if code, b := u.do("PATCH", "/api/reports/"+id+"/observations/"+oid, map[string]any{"value": "14.0"}, nil); code != 200 {
		t.Fatalf("edit %d %s", code, b)
	}
	if code, _ := u.do("GET", "/api/reports/"+id+"/results", nil, nil); code != 409 {
		t.Errorf("results after edit = %d, want 409", code)
	}
}

func TestDeleteReportAndAccount(t *testing.T) {
	e := newEnv(t, nil)
	u := e.newUser()
	id := u.uploadPDF("synth/synth-D-fourteen.pdf")
	u.waitReview(id)
	if code, _ := u.do("DELETE", "/api/reports/"+id, nil, nil); code != 200 {
		t.Fatalf("delete %d", code)
	}
	if code, _ := u.do("GET", "/api/reports/"+id, nil, nil); code != 404 {
		t.Errorf("deleted report still found: %d", code)
	}
	if code, _ := u.do("GET", "/api/reports/"+id+"/file", nil, nil); code != 404 {
		t.Errorf("deleted file still served: %d", code)
	}
	id2 := u.uploadPDF("synth/synth-D-fourteen.pdf")
	u.waitReview(id2)
	if code, _ := u.do("DELETE", "/api/me", nil, nil); code != 200 {
		t.Fatal("delete account failed")
	}
	if code, _ := u.do("GET", "/api/reports", nil, nil); code != 401 {
		t.Errorf("session still works after account deletion: %d", code)
	}
	var n int
	// nothing of that account may remain
	pool := e.st
	_ = pool
	n, _ = countRows(t, id2)
	if n != 0 {
		t.Errorf("%d rows remain after account deletion", n)
	}
}

func countRows(t *testing.T, reportID string) (int, error) {
	st, err := store.New(context.Background(), testDBURL)
	if err != nil {
		return -1, err
	}
	defer st.Close()
	return st.CountByReport(context.Background(), reportID)
}

func TestCapsAndKillSwitches(t *testing.T) {
	t.Run("uploads per day", func(t *testing.T) {
		e := newEnv(t, func(c *Config) { c.MaxUploadsPerDay = 2 })
		u := e.newUser()
		u.uploadPDF("synth/synth-D-fourteen.pdf")
		u.uploadPDF("synth/synth-D-fourteen.pdf")
		code, _ := u.do("POST", "/api/reports", nil, fileForm("r.pdf", synth(t, "synth/synth-D-fourteen.pdf")))
		if code != 429 {
			t.Errorf("third upload = %d, want 429", code)
		}
		// another account is not affected by this account's limit
		v := e.newUser()
		v.uploadPDF("synth/synth-D-fourteen.pdf")
	})
	t.Run("global uploads per day", func(t *testing.T) {
		e := newEnv(t, func(c *Config) { c.GlobalUploadsDay = 0 })
		u := e.newUser()
		code, _ := u.do("POST", "/api/reports", nil, fileForm("r.pdf", synth(t, "synth/synth-D-fourteen.pdf")))
		if code != 503 {
			t.Errorf("global cap = %d, want 503", code)
		}
	})
	t.Run("signup kill switch", func(t *testing.T) {
		e := newEnv(t, func(c *Config) { c.SignupsDisabled = true })
		jar, _ := cookiejar.New(nil)
		c := &client{e: e, c: &http.Client{Jar: jar}}
		code, _ := c.do("POST", "/api/signup", map[string]any{"email": "x@example.com", "password": "correct horse battery", "agree": true}, nil)
		if code != 503 {
			t.Errorf("signup while disabled = %d, want 503", code)
		}
	})
	t.Run("read only switch", func(t *testing.T) {
		e := newEnv(t, func(c *Config) { c.ReadOnly = true })
		u := e.newUser()
		code, _ := u.do("POST", "/api/reports", nil, fileForm("r.pdf", synth(t, "synth/synth-D-fourteen.pdf")))
		if code != 503 {
			t.Errorf("upload while read-only = %d, want 503", code)
		}
	})
	t.Run("signups per ip", func(t *testing.T) {
		e := newEnv(t, func(c *Config) { c.SignupsPerIPHour = 2 })
		e.newUser()
		e.newUser()
		jar, _ := cookiejar.New(nil)
		c := &client{e: e, c: &http.Client{Jar: jar}}
		code, _ := c.do("POST", "/api/signup", map[string]any{"email": "third@example.com", "password": "correct horse battery", "agree": true}, nil)
		if code != 429 {
			t.Errorf("third signup from one address = %d, want 429", code)
		}
	})
	t.Run("global signups per day", func(t *testing.T) {
		e := newEnv(t, func(c *Config) { c.GlobalSignupsDay = 0 })
		jar, _ := cookiejar.New(nil)
		c := &client{e: e, c: &http.Client{Jar: jar}}
		code, _ := c.do("POST", "/api/signup", map[string]any{"email": "late@example.com", "password": "correct horse battery", "agree": true}, nil)
		if code != 503 {
			t.Errorf("signup over the daily cap = %d, want 503", code)
		}
	})
}

func TestUploadRejects(t *testing.T) {
	e := newEnv(t, func(c *Config) { c.MaxFileMB = 1; c.MaxPagesPerReport = 12 })
	u := e.newUser()
	if code, _ := u.do("POST", "/api/reports", nil, fileForm("a.txt", []byte("hello, not a report"))); code != 415 {
		t.Errorf("text file = %d, want 415", code)
	}
	big := append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("a"), 2<<20)...)
	if code, _ := u.do("POST", "/api/reports", nil, fileForm("b.pdf", big)); code != 413 {
		t.Errorf("big file = %d, want 413", code)
	}
	if code, _ := u.do("POST", "/api/reports", nil, fileForm("c.pdf", []byte("%PDF-1.4\nnot really a pdf"))); code != 422 {
		t.Errorf("broken pdf = %d, want 422", code)
	}
	// the stored name never contains a path
	id := u.uploadPDF("synth/synth-D-fourteen.pdf")
	_ = id
	code, _ := u.do("POST", "/api/reports", nil, fileForm("../../etc/passwd.pdf", synth(t, "synth/synth-D-fourteen.pdf")))
	if code != 202 {
		t.Fatalf("upload with odd name = %d", code)
	}
	_, lst := u.do("GET", "/api/reports", nil, nil)
	if strings.Contains(string(lst), "..") || strings.Contains(string(lst), "/etc") {
		t.Errorf("file name kept path parts: %s", lst)
	}
}

func TestSessionsAndCSRF(t *testing.T) {
	e := newEnv(t, nil)
	u := e.newUser()
	// a write without the custom header is refused even with a valid cookie
	req, _ := http.NewRequest("POST", e.srv.URL+"/api/logout", nil)
	resp, _ := u.c.Do(req)
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Errorf("write without header = %d, want 403", resp.StatusCode)
	}
	// wrong password is refused; weak password is refused at sign-up
	jar, _ := cookiejar.New(nil)
	c := &client{e: e, c: &http.Client{Jar: jar}}
	if code, _ := c.do("POST", "/api/login", map[string]any{"email": u.em, "password": "wrong password!!"}, nil); code != 401 {
		t.Errorf("bad login = %d", code)
	}
	if code, _ := c.do("POST", "/api/signup", map[string]any{"email": "weak@example.com", "password": "short", "agree": true}, nil); code != 400 {
		t.Errorf("weak password = %d", code)
	}
	if code, _ := c.do("POST", "/api/signup", map[string]any{"email": "noagree@example.com", "password": "correct horse battery"}, nil); code != 400 {
		t.Errorf("no consent = %d", code)
	}
	if code, _ := u.do("POST", "/api/logout", nil, nil); code != 200 {
		t.Error("logout failed")
	}
	if code, _ := u.do("GET", "/api/me", nil, nil); code != 401 {
		t.Error("session survived logout")
	}
}

// A full check-up report is often 20 to 40 pages, so the default limits must take one.
// Word results are read, compared, explained and exported like numbers.
func TestWordResultsAndGuide(t *testing.T) {
	e := newEnv(t, nil)
	u := e.newUser()
	id := u.uploadPDF("forms/forms-4-pages.pdf")
	u.waitReview(id)
	type obs struct {
		ID    string `json:"id"`
		Known bool   `json:"known"`
		Obs   struct {
			Name  string `json:"raw_name"`
			Panel string `json:"panel"`
			Text  string `json:"text"`
			Flag  string `json:"flag"`
		} `json:"obs"`
	}
	read := func() (map[string]obs, []string) {
		var r struct{ Observations []obs }
		_, b := u.do("GET", "/api/reports/"+id, nil, nil)
		if err := json.Unmarshal(b, &r); err != nil {
			t.Fatal(err)
		}
		m, ids := map[string]obs{}, []string{}
		for _, o := range r.Observations {
			if !o.Known {
				t.Errorf("%s has no guide entry", o.Obs.Name)
			}
			m[o.Obs.Panel+"/"+o.Obs.Name] = o
			ids = append(ids, o.ID)
		}
		return m, ids
	}
	m, _ := read()
	g := m["Urine/Glucose"]
	if g.Obs.Text != "Negative" || g.Obs.Flag != "normal" {
		t.Fatalf("urine glucose = %+v", g)
	}
	edit := func(oid, v string) (int, obs) {
		var o obs
		code, b := u.do("PATCH", "/api/reports/"+id+"/observations/"+oid, map[string]any{"value": v}, nil)
		json.Unmarshal(b, &o)
		return code, o
	}
	if code, o := edit(g.ID, "Trace"); code != 200 || o.Obs.Flag != "differs" || o.Obs.Panel != "Urine" || !o.Known {
		t.Errorf("edit to Trace = %d %+v", code, o)
	}
	if code, o := edit(m["Urine/Creatinine"].ID, "90"); code != 200 || o.Obs.Panel != "Urine" {
		t.Errorf("an edited urine row became a blood test: %d %+v", code, o)
	}
	if code, _ := edit(m["Vitamins and iron/VITAMIN B12"].ID, "low"); code != 422 {
		t.Errorf("a word for a test with a number = %d, want 422", code)
	}
	_, ids := read()
	if code, b := u.do("POST", "/api/reports/"+id+"/confirm", map[string]any{"reviewed": ids}, nil); code != 200 {
		t.Fatalf("confirm %d %s", code, b)
	}
	var res struct {
		Medical struct{ Counts struct{ Differs int } }
		Patient struct {
			Panels []struct {
				Items []struct {
					Name, Value, Status, Reasons, Do string
					Num                              *float64
					About                            *struct{ ID, India string }
				}
			}
		}
	}
	_, b := u.do("GET", "/api/reports/"+id+"/results", nil, nil)
	if err := json.Unmarshal(b, &res); err != nil {
		t.Fatal(err)
	}
	if res.Medical.Counts.Differs != 1 {
		t.Errorf("differs = %d, want 1", res.Medical.Counts.Differs)
	}
	for _, p := range res.Patient.Panels {
		for _, it := range p.Items {
			if it.About == nil {
				t.Errorf("%s has no About text", it.Name)
				continue
			}
			if out := it.Status == "low" || it.Status == "high" || it.Status == "differs"; out != (it.Reasons != "") || out != (it.Do != "") {
				t.Errorf("%s is %s but reasons=%q do=%q", it.Name, it.Status, it.Reasons, it.Do)
			}
			if it.About.ID == "u_glu" && (it.Value != "Trace" || it.Num != nil) {
				t.Errorf("urine glucose shown as %q num %v", it.Value, it.Num)
			}
		}
	}
	if _, b := u.do("GET", "/api/reports/"+id+"/export.csv", nil, nil); !strings.Contains(string(b), ",Trace,") {
		t.Error("the word result is missing from the CSV")
	}
	if _, b := u.do("GET", "/api/reports/"+id+"/export.fhir.json", nil, nil); !strings.Contains(string(b), `"valueString": "Trace"`) {
		t.Error("the word result is missing from the FHIR file")
	}
	// the guide itself is public and holds no user data
	jar, _ := cookiejar.New(nil)
	code, b := (&client{e: e, c: &http.Client{Jar: jar}}).do("GET", "/api/tests", nil, nil)
	if code != 200 || !strings.Contains(string(b), `"id":"hgb"`) {
		t.Errorf("guide = %d", code)
	}
}

func TestLongReport(t *testing.T) {
	def := LoadConfig()
	if def.MaxPagesPerReport < 40 || def.GlobalOCRPagesDay < def.MaxPagesPerReport {
		t.Fatalf("limits: %d pages a report, %d scanned pages a day", def.MaxPagesPerReport, def.GlobalOCRPagesDay)
	}
	e := newEnv(t, func(c *Config) { c.MaxFileMB = def.MaxFileMB; c.MaxPagesPerReport = def.MaxPagesPerReport })
	u := e.newUser()
	id := u.uploadPDF("long/long-40-text.pdf")
	u.waitReview(id)
	_, body := u.do("GET", "/api/reports/"+id, nil, nil)
	var got struct {
		Report       struct{ Pages int }
		Observations []struct {
			Obs struct {
				Box *struct{ Page int }
			}
		}
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	byPage := map[int]int{}
	for _, o := range got.Observations {
		if o.Obs.Box != nil {
			byPage[o.Obs.Box.Page]++
		}
	}
	if got.Report.Pages != 40 || byPage[38] != 14 || byPage[3] == 0 || len(byPage) != 2 {
		t.Errorf("pages = %d, values by page = %v; want 40 pages, 14 values on page 38, some on page 3, none elsewhere", got.Report.Pages, byPage)
	}
	small := newEnv(t, func(c *Config) { c.MaxPagesPerReport = 39 })
	if code, _ := small.newUser().do("POST", "/api/reports", nil, fileForm("l.pdf", synth(t, "long/long-40-text.pdf"))); code != 422 {
		t.Errorf("one page over the limit = %d, want 422", code)
	}
}
