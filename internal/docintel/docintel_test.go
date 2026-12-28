package docintel

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/biomarkly/biomarkly/internal/report"
)

type fw struct {
	text string
	x, y float64 // inches on an 8.5 x 11 page, top-left
}

// fakeService answers like Document Intelligence: 202 + Operation-Location, then "running", then "succeeded".
func fakeService(t *testing.T, words []fw, wantPages string) (*httptest.Server, *int) {
	polls := 0
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("POST /documentintelligence/documentModels/prebuilt-read:analyze", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Ocp-Apim-Subscription-Key") != "k" {
			w.WriteHeader(401)
			return
		}
		if got := r.URL.Query().Get("pages"); got != wantPages {
			t.Errorf("pages param = %q, want %q", got, wantPages)
		}
		w.Header().Set("Operation-Location", srv.URL+"/op/1")
		w.WriteHeader(202)
	})
	mux.HandleFunc("GET /op/1", func(w http.ResponseWriter, r *http.Request) {
		polls++
		if polls == 1 {
			json.NewEncoder(w).Encode(map[string]any{"status": "running"})
			return
		}
		var ws []map[string]any
		for _, x := range words {
			wd := 0.09 * float64(len(x.text))
			ws = append(ws, map[string]any{"content": x.text, "confidence": 0.99,
				"polygon": []float64{x.x, x.y, x.x + wd, x.y, x.x + wd, x.y + 0.14, x.x, x.y + 0.14}})
		}
		json.NewEncoder(w).Encode(map[string]any{"status": "succeeded", "analyzeResult": map[string]any{
			"pages": []map[string]any{{"pageNumber": 1, "width": 8.5, "height": 11.0, "unit": "inch", "words": ws}}}})
	})
	srv = httptest.NewServer(mux)
	return srv, &polls
}

func TestReadScanThroughSameChecks(t *testing.T) {
	// a photographed lab table, as OCR words with positions
	words := []fw{
		{"Test", 0.6, 2.0}, {"Result", 3.2, 2.0}, {"Unit", 4.4, 2.0}, {"Reference", 5.4, 2.0}, {"Range", 6.1, 2.0},
		{"Hemoglobin", 0.6, 2.4}, {"11.2", 3.2, 2.4}, {"g/dL", 4.4, 2.4}, {"13.0", 5.4, 2.4}, {"-", 5.9, 2.4}, {"17.0", 6.1, 2.4},
		{"Platelet", 0.6, 2.7}, {"Count", 1.4, 2.7}, {"245", 3.2, 2.7}, {"10^3/uL", 4.4, 2.7}, {"150", 5.4, 2.7}, {"-", 5.9, 2.7}, {"410", 6.1, 2.7},
		{"Total", 0.6, 3.0}, {"Cholesterol", 1.2, 3.0}, {"212", 3.2, 3.0}, {"mg/dL", 4.4, 3.0}, {"<", 5.4, 3.0}, {"200", 5.55, 3.0},
	}
	srv, polls := fakeService(t, words, "2-3")
	defer srv.Close()
	c := &Client{Endpoint: srv.URL, Key: "k", Poll: 5 * time.Millisecond}
	ws, err := c.Read(context.Background(), []byte("%PDF-fake"), "application/pdf", "2-3")
	if err != nil {
		t.Fatal(err)
	}
	if *polls < 2 {
		t.Errorf("expected the client to wait for the running operation, polls=%d", *polls)
	}
	rd := report.Build(ws, "docintel", 1, nil, "")
	if len(rd.Observations) != 3 {
		t.Fatalf("read %d values, want 3: %+v", len(rd.Observations), rd.Observations)
	}
	got := map[string]string{}
	for _, o := range rd.Observations {
		got[o.Code] = fmt.Sprintf("%g|%s|%s|%s|%d", o.Value, o.Unit, o.Flag, o.Source, o.Box.Page)
		if o.Box.X1 <= o.Box.X0 || o.Box.X1 > 1 || o.Box.Y1 > 1 {
			t.Errorf("%s has a bad box %+v", o.Code, o.Box)
		}
	}
	want := map[string]string{"hgb": "11.2|g/dL|low|docintel|1", "plt": "245|10^3/uL|normal|docintel|1", "chol": "212|mg/dL|high|docintel|1"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: got %q want %q", k, got[k], v)
		}
	}
}

func TestRefusesWithoutConfigAndOnBadKey(t *testing.T) {
	if (&Client{}).Configured() {
		t.Error("empty client must not be configured")
	}
	if _, err := (&Client{}).Read(context.Background(), nil, "x", ""); err == nil {
		t.Error("expected an error when not configured")
	}
	srv, _ := fakeService(t, nil, "")
	defer srv.Close()
	c := &Client{Endpoint: srv.URL, Key: "wrong", Poll: time.Millisecond}
	if _, err := c.Read(context.Background(), []byte("x"), "image/png", ""); err == nil {
		t.Error("expected an error for a rejected key")
	}
}
