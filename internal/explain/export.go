package explain

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"strconv"
	"time"

	"github.com/biomarkly/biomarkly/internal/match"
)

// CSV exports the confirmed values.
func CSV(obs []match.Observation) []byte {
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	w.Write([]string{"test", "printed_name", "value", "unit", "lab_range_printed", "range_used", "range_source", "flag", "lab_flag", "page", "source", "loinc"})
	for _, o := range obs {
		v := strconv.FormatFloat(o.Value, 'f', -1, 64)
		if o.Text != "" {
			v = o.Text
		}
		w.Write([]string{o.DisplayName, o.RawName, v, o.Unit, o.RangeRaw, o.RangeText, o.RangeSource, o.Flag, o.LabFlag, strconv.Itoa(o.Box.Page), o.Source, o.LOINC})
	}
	w.Flush()
	return b.Bytes()
}

// FHIR exports a simple FHIR R4 Bundle. It has not been checked with an official validator.
func FHIR(obs []match.Observation, reportID string) []byte {
	var entries []map[string]any
	var refs []map[string]string
	for i, o := range obs {
		id := "obs-" + strconv.Itoa(i+1)
		code := map[string]any{"text": o.DisplayName}
		if o.LOINC != "" {
			code["coding"] = []map[string]string{{"system": "http://loinc.org", "code": o.LOINC, "display": o.DisplayName}}
		}
		res := map[string]any{"resourceType": "Observation", "id": id, "status": "final", "code": code,
			"category":      []map[string]any{{"coding": []map[string]string{{"system": "http://terminology.hl7.org/CodeSystem/observation-category", "code": "laboratory"}}}},
			"valueQuantity": map[string]any{"value": o.Value, "unit": o.Unit}}
		if o.Text != "" {
			delete(res, "valueQuantity")
			res["valueString"] = valueText(o)
			if o.RangeText != "" {
				res["referenceRange"] = []map[string]any{{"text": o.RangeText}}
			}
		}
		var rr map[string]any
		if o.RangeLow != nil || o.RangeHigh != nil {
			rr = map[string]any{"text": o.RangeText}
			if o.RangeLow != nil {
				rr["low"] = map[string]any{"value": *o.RangeLow, "unit": o.Unit}
			}
			if o.RangeHigh != nil {
				rr["high"] = map[string]any{"value": *o.RangeHigh, "unit": o.Unit}
			}
			res["referenceRange"] = []map[string]any{rr}
		}
		switch o.Flag {
		case "high":
			res["interpretation"] = []map[string]any{{"coding": []map[string]string{{"system": "http://terminology.hl7.org/CodeSystem/v3-ObservationInterpretation", "code": "H"}}}}
		case "low":
			res["interpretation"] = []map[string]any{{"coding": []map[string]string{{"system": "http://terminology.hl7.org/CodeSystem/v3-ObservationInterpretation", "code": "L"}}}}
		case "differs":
			res["interpretation"] = []map[string]any{{"coding": []map[string]string{{"system": "http://terminology.hl7.org/CodeSystem/v3-ObservationInterpretation", "code": "A"}}}}
		case "normal":
			res["interpretation"] = []map[string]any{{"coding": []map[string]string{{"system": "http://terminology.hl7.org/CodeSystem/v3-ObservationInterpretation", "code": "N"}}}}
		}
		entries = append(entries, map[string]any{"fullUrl": "urn:uuid:" + id, "resource": res})
		refs = append(refs, map[string]string{"reference": "Observation/" + id})
	}
	dr := map[string]any{"resourceType": "DiagnosticReport", "id": reportID, "status": "final",
		"code": map[string]any{"text": "Blood report (values confirmed by the patient in Biomarkly)"}, "result": refs,
		"issued": time.Now().UTC().Format(time.RFC3339)}
	entries = append([]map[string]any{{"fullUrl": "urn:uuid:" + reportID, "resource": dr}}, entries...)
	out, _ := json.MarshalIndent(map[string]any{"resourceType": "Bundle", "type": "collection", "entry": entries}, "", " ")
	return out
}
