package web

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/biomarkly/biomarkly/internal/catalog"
	"github.com/biomarkly/biomarkly/internal/explain"
	"github.com/biomarkly/biomarkly/internal/match"
	"github.com/biomarkly/biomarkly/internal/pdftext"
	"github.com/biomarkly/biomarkly/internal/report"
	"github.com/biomarkly/biomarkly/internal/store"
	"github.com/biomarkly/biomarkly/internal/words"
)

func (s *Server) listReports(w http.ResponseWriter, r *http.Request, owner string) {
	rs, err := s.st.ListReports(r.Context(), owner)
	if s.notFound(w, err) {
		return
	}
	writeJSON(w, 200, rs)
}

func sniff(data []byte) (string, bool) {
	switch {
	case len(data) > 5 && string(data[:5]) == "%PDF-":
		return "application/pdf", true
	case len(data) > 8 && string(data[:8]) == "\x89PNG\r\n\x1a\n":
		return "image/png", true
	case len(data) > 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF:
		return "image/jpeg", true
	}
	return "", false
}

// safeName keeps only a display name. It is never used as a path.
func safeName(n string) string {
	n = filepath.Base(strings.ReplaceAll(n, "\\", "/"))
	var b strings.Builder
	for _, r := range n {
		if r >= 32 && r != 127 && r != '<' && r != '>' && r != '"' {
			b.WriteRune(r)
		}
	}
	out := b.String()
	if len(out) > 80 {
		out = out[:80]
	}
	return out
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request, owner string) {
	if s.cfg.ReadOnly {
		fail(w, 503, "Uploads are paused for now. Please try again later.")
		return
	}
	n, err := s.st.CountReportsToday(r.Context(), owner)
	if err == nil && n >= s.cfg.MaxUploadsPerDay {
		fail(w, 429, fmt.Sprintf("You have reached today's limit of %d uploads. Please try again tomorrow.", s.cfg.MaxUploadsPerDay))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, int64(s.cfg.MaxFileMB)<<20+1<<16)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		fail(w, 413, fmt.Sprintf("The file is too big. The limit is %d MB.", s.cfg.MaxFileMB))
		return
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		fail(w, 400, "Please choose a file.")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(s.cfg.MaxFileMB)<<20+1))
	if err != nil || len(data) > s.cfg.MaxFileMB<<20 {
		fail(w, 413, fmt.Sprintf("The file is too big. The limit is %d MB.", s.cfg.MaxFileMB))
		return
	}
	mime, ok := sniff(data)
	if !ok {
		fail(w, 415, "Please upload a PDF, a PNG or a JPG file.")
		return
	}
	pages := 1
	if mime == "application/pdf" {
		n, err := pdftext.Count(data)
		if err != nil {
			fail(w, 422, "This PDF could not be opened. It may be damaged or locked with a password.")
			return
		}
		pages = n
		if pages > s.cfg.MaxPagesPerReport {
			fail(w, 422, fmt.Sprintf("This report has %d pages. The limit is %d pages.", pages, s.cfg.MaxPagesPerReport))
			return
		}
	}
	if ok, _ := s.st.TakeDaily(r.Context(), "uploads", 1, s.cfg.GlobalUploadsDay); !ok {
		fail(w, 503, "Biomarkly is busy today (daily limit reached). Please try again tomorrow.")
		return
	}
	id, err := s.st.CreateReport(r.Context(), owner, safeName(hdr.Filename), mime, pages, data)
	if s.notFound(w, err) {
		return
	}
	go s.process(owner, id, data, mime)
	writeJSON(w, 202, map[string]string{"id": id})
}

// process reads the file in the background. It must never log health values.
func (s *Server) process(owner, id string, data []byte, mime string) {
	ctx, cancel := context.WithTimeout(s.bg, 4*time.Minute)
	defer cancel()
	defer func() {
		if rec := recover(); rec != nil {
			s.log.Error("process panic", "recover", fmt.Sprint(rec))
			_ = s.st.SetReportStatus(context.Background(), owner, id, "failed", "Something went wrong while reading this file.")
		}
	}()
	var scan []int
	pages := 1
	var nativeWords []words.Word
	if mime == "application/pdf" {
		pr, err := pdftext.Read(data)
		if err != nil {
			_ = s.st.SetReportStatus(ctx, owner, id, "failed", "This PDF could not be read.")
			return
		}
		pages = len(pr.Pages)
		scan = pr.ScanPages
		scanSet := map[int]bool{}
		for _, p := range scan {
			scanSet[p] = true
		}
		for _, p := range pr.Pages {
			if !scanSet[p.Number] {
				nativeWords = append(nativeWords, p.Words...)
			}
		}
	} else {
		scan = []int{1}
	}
	rd := report.Build(nativeWords, "native", pages, scan, "")
	detail := ""
	if len(scan) > 0 {
		switch {
		case !s.di.Configured():
			detail = fmt.Sprintf("%d page(s) are scans or photos and need OCR, which is not set up on this server yet. Only the text pages were read.", len(scan))
		default:
			if ok, _ := s.st.TakeDaily(ctx, "ocr_pages", len(scan), s.cfg.GlobalOCRPagesDay); !ok {
				detail = "The daily limit for scanned pages was reached, so scanned pages were not read. Text pages were read. Please try again tomorrow."
			} else {
				pageList := ""
				if mime == "application/pdf" {
					pageList = pageRanges(scan)
				}
				ws, err := s.di.Read(ctx, data, mime, pageList)
				if err != nil {
					s.log.Warn("ocr failed", "err", err.Error())
					detail = "Reading the scanned pages failed. Please try again later."
				} else {
					ocr := report.Build(ws, "docintel", pages, nil, rd.Sex)
					rd.Observations = append(rd.Observations, ocr.Observations...)
					if rd.Sex == "" {
						rd.Sex, rd.Age = ocr.Sex, ocr.Age
					}
				}
			}
		}
	}
	match.ReportChecks(rd.Observations)
	if len(rd.Observations) == 0 && detail == "" {
		detail = "No test values could be read from this file. Is it a lab report? You can also add values by hand."
	}
	if err := s.st.SetObservations(ctx, owner, id, rd.Observations); err != nil {
		s.log.Error("save observations", "err", err.Error())
		_ = s.st.SetReportStatus(ctx, owner, id, "failed", "Something went wrong while saving.")
		return
	}
	_ = s.st.SetReportFacts(ctx, owner, id, rd.Sex, rd.Age)
	_ = s.st.SetReportStatus(ctx, owner, id, "review", detail)
}

func pageRanges(p []int) string {
	var parts []string
	for i := 0; i < len(p); {
		j := i
		for j+1 < len(p) && p[j+1] == p[j]+1 {
			j++
		}
		if i == j {
			parts = append(parts, fmt.Sprint(p[i]))
		} else {
			parts = append(parts, fmt.Sprintf("%d-%d", p[i], p[j]))
		}
		i = j + 1
	}
	return strings.Join(parts, ",")
}

type obsView struct {
	ID          string            `json:"id"`
	State       string            `json:"state"`
	Obs         match.Observation `json:"obs"`
	NeedsReview bool              `json:"needs_review"`
	Known       bool              `json:"known"` // the guide can explain this test after confirmation
}

func view(id, state string, o match.Observation, review bool) obsView {
	known := o.Guide() != nil
	o.Notes = o.ShownNotes()
	return obsView{id, state, o, review, known}
}

func (s *Server) getReport(w http.ResponseWriter, r *http.Request, owner string) {
	id := r.PathValue("id")
	rep, err := s.st.GetReport(r.Context(), owner, id)
	if s.notFound(w, err) {
		return
	}
	obs, err := s.st.Observations(r.Context(), owner, id)
	if s.notFound(w, err) {
		return
	}
	out := []obsView{}
	for _, o := range obs {
		if o.State == "deleted" {
			continue
		}
		out = append(out, view(o.ID, o.State, o.Obs, o.State == "proposed" && o.Obs.NeedsReview()))
	}
	writeJSON(w, 200, map[string]any{"report": rep, "observations": out})
}

func (s *Server) deleteReport(w http.ResponseWriter, r *http.Request, owner string) {
	if s.notFound(w, s.st.DeleteReport(r.Context(), owner, r.PathValue("id"))) {
		return
	}
	writeJSON(w, 200, map[string]bool{"deleted": true})
}

func (s *Server) reportFile(w http.ResponseWriter, r *http.Request, owner string) {
	b, mime, err := s.st.ReportFile(r.Context(), owner, r.PathValue("id"))
	if s.notFound(w, err) {
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Disposition", "inline")
	w.Write(b)
}

func (s *Server) keepReport(w http.ResponseWriter, r *http.Request, owner string) {
	var body struct{ Keep bool }
	if readJSON(r, &body) != nil {
		fail(w, 400, "bad request")
		return
	}
	if s.notFound(w, s.st.SetKeep(r.Context(), owner, r.PathValue("id"), body.Keep)) {
		return
	}
	writeJSON(w, 200, map[string]bool{"keep": body.Keep})
}

func (s *Server) retryReport(w http.ResponseWriter, r *http.Request, owner string) {
	id := r.PathValue("id")
	if _, err := s.st.GetReport(r.Context(), owner, id); s.notFound(w, err) {
		return
	}
	data, mime, err := s.st.ReportFile(r.Context(), owner, id)
	if s.notFound(w, err) {
		return
	}
	_ = s.st.SetReportStatus(r.Context(), owner, id, "reading", "")
	go s.process(owner, id, data, mime)
	writeJSON(w, 202, map[string]string{"id": id})
}

type obsEdit struct {
	Name  *string `json:"name"`
	Value *string `json:"value"` // as printed, e.g. "14.2" or "<0.5"
	Unit  *string `json:"unit"`
	Range *string `json:"range"`
}

func rebuild(prev match.Observation, e obsEdit, sex string) (match.Observation, bool) {
	row := match.Row{Name: prev.RawName, Result: prev.PrintedValue, Unit: prev.PrintedUnit, Range: prev.RangeRaw, Box: prev.Box, Source: "user", Urine: prev.Panel == "Urine"}
	if e.Name != nil {
		row.Name = *e.Name
	}
	if e.Value != nil {
		row.Result = *e.Value
	}
	if e.Unit != nil {
		row.Unit = *e.Unit
	}
	if e.Range != nil {
		row.Range = *e.Range
	}
	o, ok := match.Observation{}, false
	if !match.IsWord(row.Result) {
		o, ok = match.Build(row, sex)
	} else if prev.Text != "" || row.Urine || catalog.Lookup(row.Name) == nil {
		o, ok = match.BuildText(row, sex) // a word makes no sense for a test that has a number
	}
	o.Source = "user"
	o.Confidence = 0.99
	return o, ok
}

func (s *Server) editObservation(w http.ResponseWriter, r *http.Request, owner string) {
	rid, oid := r.PathValue("id"), r.PathValue("oid")
	rep, err := s.st.GetReport(r.Context(), owner, rid)
	if s.notFound(w, err) {
		return
	}
	obs, err := s.st.Observations(r.Context(), owner, rid)
	if s.notFound(w, err) {
		return
	}
	var cur *store.Obs
	for i := range obs {
		if obs[i].ID == oid && obs[i].State != "deleted" {
			cur = &obs[i]
		}
	}
	if cur == nil {
		fail(w, 404, "not found")
		return
	}
	var e obsEdit
	if readJSON(r, &e) != nil {
		fail(w, 400, "bad request")
		return
	}
	n, ok := rebuild(cur.Obs, e, rep.Sex)
	if !ok {
		fail(w, 422, "Please type the result as printed, for example 14.2 or Negative. This test may need a number.")
		return
	}
	if s.notFound(w, s.st.UpdateObservation(r.Context(), owner, rid, oid, "edited", n)) {
		return
	}
	_ = s.st.ReopenReport(r.Context(), owner, rid)
	writeJSON(w, 200, view(oid, "edited", n, false))
}

func (s *Server) addObservation(w http.ResponseWriter, r *http.Request, owner string) {
	rid := r.PathValue("id")
	rep, err := s.st.GetReport(r.Context(), owner, rid)
	if s.notFound(w, err) {
		return
	}
	var e obsEdit
	if readJSON(r, &e) != nil || e.Name == nil || e.Value == nil {
		fail(w, 400, "Please give a test name and a value.")
		return
	}
	n, ok := rebuild(match.Observation{}, e, rep.Sex)
	if !ok {
		fail(w, 422, "Please type the result as printed, for example 14.2 or Negative. This test may need a number.")
		return
	}
	n.Notes = append(n.Notes, "Added by you. It is not linked to a place on the page.")
	id, err := s.st.AddObservation(r.Context(), owner, rid, n)
	if s.notFound(w, err) {
		return
	}
	_ = s.st.ReopenReport(r.Context(), owner, rid)
	writeJSON(w, 201, view(id, "edited", n, false))
}

func (s *Server) removeObservation(w http.ResponseWriter, r *http.Request, owner string) {
	rid := r.PathValue("id")
	if s.notFound(w, s.st.DeleteObservation(r.Context(), owner, rid, r.PathValue("oid"))) {
		return
	}
	_ = s.st.ReopenReport(r.Context(), owner, rid)
	writeJSON(w, 200, map[string]bool{"deleted": true})
}

func live(obs []store.Obs) []match.Observation {
	var out []match.Observation
	for _, o := range obs {
		if o.State != "deleted" {
			out = append(out, o.Obs)
		}
	}
	return out
}

func (s *Server) confirm(w http.ResponseWriter, r *http.Request, owner string) {
	rid := r.PathValue("id")
	rep, err := s.st.GetReport(r.Context(), owner, rid)
	if s.notFound(w, err) {
		return
	}
	if rep.Status != "review" && rep.Status != "confirmed" {
		fail(w, 409, "This report is not ready to confirm.")
		return
	}
	obs, err := s.st.Observations(r.Context(), owner, rid)
	if s.notFound(w, err) {
		return
	}
	lv := live(obs)
	if len(lv) == 0 {
		fail(w, 409, "There are no values to confirm. Add a value or upload another file.")
		return
	}
	// Every value that needs review must have been looked at: the page sends the ids it showed.
	var body struct {
		Reviewed []string `json:"reviewed"`
	}
	_ = readJSON(r, &body)
	seen := map[string]bool{}
	for _, id := range body.Reviewed {
		seen[id] = true
	}
	missing := 0
	for _, o := range obs {
		if o.State == "proposed" && o.Obs.NeedsReview() && !seen[o.ID] {
			missing++
		}
	}
	if missing > 0 {
		fail(w, 409, fmt.Sprintf("%d value(s) still need your check. Please look at them on the page first.", missing))
		return
	}
	if err := s.st.ConfirmReport(r.Context(), owner, rid, explain.SetHash(lv)); s.notFound(w, err) {
		return
	}
	writeJSON(w, 200, map[string]any{"confirmed": true, "values": len(lv)})
}

func (s *Server) confirmedObs(w http.ResponseWriter, r *http.Request, owner string) ([]match.Observation, store.Report, bool) {
	rid := r.PathValue("id")
	rep, err := s.st.GetReport(r.Context(), owner, rid)
	if s.notFound(w, err) {
		return nil, rep, false
	}
	if rep.Status != "confirmed" {
		fail(w, 409, "Please confirm your values first. Explanations are only made from values you confirmed.")
		return nil, rep, false
	}
	obs, err := s.st.Observations(r.Context(), owner, rid)
	if s.notFound(w, err) {
		return nil, rep, false
	}
	return live(obs), rep, true
}

func (s *Server) results(w http.ResponseWriter, r *http.Request, owner string) {
	obs, rep, ok := s.confirmedObs(w, r, owner)
	if !ok {
		return
	}
	writeJSON(w, 200, map[string]any{"report": rep, "medical": explain.BuildMedical(obs, nil), "patient": explain.BuildPatient(obs)})
}

func (s *Server) exportCSV(w http.ResponseWriter, r *http.Request, owner string) {
	obs, _, ok := s.confirmedObs(w, r, owner)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="biomarkly-values.csv"`)
	w.Write(explain.CSV(obs))
}

func (s *Server) exportFHIR(w http.ResponseWriter, r *http.Request, owner string) {
	obs, rep, ok := s.confirmedObs(w, r, owner)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "application/fhir+json")
	w.Header().Set("Content-Disposition", `attachment; filename="biomarkly-report.fhir.json"`)
	w.Write(explain.FHIR(obs, rep.ID))
}
