// Package catalog holds the curated list of blood tests Biomarkly understands.
// Everything here is plain data. Patient text is deliberately general and hedged:
// it never names a disease or predicts one.
package catalog

import "strings"

// Test describes one measurable thing on a lab report.
type Test struct {
	Code     string   // internal stable code
	Name     string   // display name
	LOINC    string   // mapping used for FHIR export (to be clinically verified)
	Panel    string   // grouping for the patient view
	Aliases  []string // names as printed by labs (lowercase, normalised by Norm)
	Unit     string   // canonical unit
	PlausLow float64  // physiologically plausible limits in canonical unit (for read-error checks)
	PlausHi  float64
	// Fallback reference range, used ONLY when the report prints none. Always labelled.
	FbLow, FbHigh float64
	HasFb         bool
	FbFemale      *[2]float64
	Percent       bool
	What          string      // one plain sentence: what the test measures
	LowNote       string      // neutral note when below the lab range
	HighNote      string      // neutral note when above the lab range
	Urgent        *[2]float64 // curated "contact a clinician soon" limits (low, high); needs clinical review
}

// Norm lowercases and strips punctuation so names from different labs match.
func Norm(s string) string {
	s = strings.ToLower(s)
	r := strings.NewReplacer("µ", "u", "μ", "u", "&", " and ", "_", " ", "-", " ", "/", " ", ".", " ", ",", " ", ":", " ", "(", " ", ")", " ", "*", " ")
	s = r.Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

var (
	byCode  = map[string]*Test{}
	byAlias = map[string]*Test{}
)

// All returns every test in catalog order.
func All() []*Test { return all }

// ByCode finds a test by code.
func ByCode(c string) *Test { return byCode[c] }

// Lookup finds a test by a printed name. Tries the whole name, then pieces
// (for names like "SGPT (ALT)" or "Serum Creatinine").
func Lookup(raw string) *Test {
	n := Norm(raw)
	if n == "" {
		return nil
	}
	if t, ok := byAlias[n]; ok {
		return t
	}
	// drop common prefixes
	for _, p := range []string{"serum ", "s ", "total ", "blood ", "plasma ", "p "} {
		if strings.HasPrefix(n, p) {
			if t, ok := byAlias[strings.TrimPrefix(n, p)]; ok && p != "total " {
				return t
			}
		}
	}
	// bracketed alternative: "sgpt (alt)" -> try each part
	if i := strings.IndexAny(raw, "("); i > 0 {
		j := strings.IndexAny(raw, ")")
		if j > i {
			if t, ok := byAlias[Norm(raw[:i])]; ok {
				return t
			}
			if t, ok := byAlias[Norm(raw[i+1:j])]; ok {
				return t
			}
		}
	}
	// drop trailing method words
	for _, suf := range []string{" calculated", " calc", " direct", " method", " measured", " serum"} {
		if strings.HasSuffix(n, suf) {
			if t, ok := byAlias[strings.TrimSuffix(n, suf)]; ok && suf != " direct" {
				return t
			}
		}
	}
	return nil
}

func init() {
	for _, t := range all {
		byCode[t.Code] = t
		byAlias[Norm(t.Name)] = t
		for _, a := range t.Aliases {
			byAlias[Norm(a)] = t
		}
	}
}

func rng(a, b float64) *[2]float64 { return &[2]float64{a, b} }

const generalHigh = "A value above the lab's range has many possible everyday and medical reasons. Your doctor can tell what it means for you."
const generalLow = "A value below the lab's range has many possible everyday and medical reasons. Your doctor can tell what it means for you."

var all = []*Test{
	// ---- Complete blood count
	{Code: "hgb", Name: "Hemoglobin", LOINC: "718-7", Panel: "Blood count", Aliases: []string{"haemoglobin", "hb", "hgb", "hemoglobin hb", "haemoglobin hb"}, Unit: "g/dL", PlausLow: 3, PlausHi: 25, FbLow: 13, FbHigh: 17, HasFb: true, FbFemale: rng(12, 15),
		What: "the protein in red blood cells that carries oxygen.", LowNote: "Low hemoglobin is often looked at together with iron, vitamin B12 and other results.", HighNote: generalHigh, Urgent: rng(7, 20)},
	{Code: "rbc", Name: "RBC count", LOINC: "789-8", Panel: "Blood count", Aliases: []string{"rbc", "red blood cell count", "red blood cells", "total rbc count", "red cell count", "erythrocyte count", "rbc count"}, Unit: "10^6/uL", PlausLow: 1, PlausHi: 9, FbLow: 4.5, FbHigh: 5.5, HasFb: true, FbFemale: rng(3.8, 4.8),
		What: "how many red blood cells are in a small sample of blood.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "wbc", Name: "WBC count", LOINC: "6690-2", Panel: "Blood count", Aliases: []string{"wbc", "total wbc count", "white blood cell count", "white blood cells", "total leucocyte count", "total leukocyte count", "tlc", "leucocyte count", "leukocyte count", "wbc count"}, Unit: "10^3/uL", PlausLow: 0.5, PlausHi: 100, FbLow: 4, FbHigh: 11, HasFb: true,
		What: "how many white blood cells, which help fight infection, are in a sample of blood.", LowNote: generalLow, HighNote: generalHigh, Urgent: rng(1.0, 40)},
	{Code: "plt", Name: "Platelet count", LOINC: "777-3", Panel: "Blood count", Aliases: []string{"platelets", "platelet count", "plt", "platelet", "thrombocyte count"}, Unit: "10^3/uL", PlausLow: 5, PlausHi: 1500, FbLow: 150, FbHigh: 410, HasFb: true,
		What: "the small cell pieces that help blood to clot.", LowNote: generalLow, HighNote: generalHigh, Urgent: rng(20, 1000)},
	{Code: "hct", Name: "Hematocrit (PCV)", LOINC: "4544-3", Panel: "Blood count", Aliases: []string{"hematocrit", "haematocrit", "hct", "pcv", "packed cell volume", "hematocrit pcv", "haematocrit pcv"}, Unit: "%", Percent: true, PlausLow: 10, PlausHi: 70, FbLow: 40, FbHigh: 50, HasFb: true, FbFemale: rng(36, 46),
		What: "the share of your blood made up of red blood cells.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "mcv", Name: "MCV", LOINC: "787-2", Panel: "Blood count", Aliases: []string{"mcv", "mean corpuscular volume", "mean cell volume"}, Unit: "fL", PlausLow: 40, PlausHi: 140, FbLow: 80, FbHigh: 100, HasFb: true,
		What: "the average size of your red blood cells.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "mch", Name: "MCH", LOINC: "785-7", Panel: "Blood count", Aliases: []string{"mch", "mean corpuscular hemoglobin", "mean corpuscular haemoglobin", "mean cell hemoglobin"}, Unit: "pg", PlausLow: 10, PlausHi: 50, FbLow: 27, FbHigh: 32, HasFb: true,
		What: "the average amount of hemoglobin in one red blood cell.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "mchc", Name: "MCHC", LOINC: "786-4", Panel: "Blood count", Aliases: []string{"mchc", "mean corpuscular hemoglobin concentration", "mean corpuscular haemoglobin concentration"}, Unit: "g/dL", PlausLow: 20, PlausHi: 45, FbLow: 31.5, FbHigh: 34.5, HasFb: true,
		What: "how concentrated the hemoglobin is inside red blood cells.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "rdw", Name: "RDW", LOINC: "788-0", Panel: "Blood count", Aliases: []string{"rdw", "rdw cv", "red cell distribution width", "rdw sd"}, Unit: "%", Percent: true, PlausLow: 8, PlausHi: 35, FbLow: 11.6, FbHigh: 14, HasFb: true,
		What: "how much your red blood cells differ in size.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "neut", Name: "Neutrophils", LOINC: "770-8", Panel: "White cell types", Aliases: []string{"neutrophils", "neutrophil", "neutrophils percent", "polymorphs", "neutrophils %"}, Unit: "%", Percent: true, PlausLow: 0, PlausHi: 100, FbLow: 40, FbHigh: 80, HasFb: true,
		What: "the share of white blood cells that are neutrophils.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "lymph", Name: "Lymphocytes", LOINC: "736-9", Panel: "White cell types", Aliases: []string{"lymphocytes", "lymphocyte", "lymphocytes percent", "lymphocytes %"}, Unit: "%", Percent: true, PlausLow: 0, PlausHi: 100, FbLow: 20, FbHigh: 40, HasFb: true,
		What: "the share of white blood cells that are lymphocytes.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "mono", Name: "Monocytes", LOINC: "5905-5", Panel: "White cell types", Aliases: []string{"monocytes", "monocyte", "monocytes percent", "monocytes %"}, Unit: "%", Percent: true, PlausLow: 0, PlausHi: 100, FbLow: 2, FbHigh: 10, HasFb: true,
		What: "the share of white blood cells that are monocytes.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "eos", Name: "Eosinophils", LOINC: "713-8", Panel: "White cell types", Aliases: []string{"eosinophils", "eosinophil", "eosinophils percent", "eosinophils %"}, Unit: "%", Percent: true, PlausLow: 0, PlausHi: 100, FbLow: 1, FbHigh: 6, HasFb: true,
		What: "the share of white blood cells that are eosinophils.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "baso", Name: "Basophils", LOINC: "706-2", Panel: "White cell types", Aliases: []string{"basophils", "basophil", "basophils percent", "basophils %"}, Unit: "%", Percent: true, PlausLow: 0, PlausHi: 100, FbLow: 0, FbHigh: 2, HasFb: true,
		What: "the share of white blood cells that are basophils.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "esr", Name: "ESR", LOINC: "4537-7", Panel: "Blood count", Aliases: []string{"esr", "erythrocyte sedimentation rate", "e s r"}, Unit: "mm/h", PlausLow: 0, PlausHi: 150, FbLow: 0, FbHigh: 20, HasFb: true,
		What: "how fast red blood cells settle in a tube, a general sign of inflammation.", LowNote: generalLow, HighNote: generalHigh},
	// ---- Sugar
	{Code: "glu_f", Name: "Fasting glucose", LOINC: "1558-6", Panel: "Blood sugar", Aliases: []string{"fasting blood sugar", "fasting glucose", "glucose fasting", "fbs", "blood sugar fasting", "fasting plasma glucose", "glucose f", "fasting blood glucose", "blood glucose fasting", "blood sugar f"}, Unit: "mg/dL", PlausLow: 20, PlausHi: 800, FbLow: 70, FbHigh: 99, HasFb: true,
		What: "the sugar in your blood after not eating for several hours.", LowNote: generalLow, HighNote: generalHigh, Urgent: rng(40, 500)},
	{Code: "glu_pp", Name: "Post-meal glucose", LOINC: "1521-4", Panel: "Blood sugar", Aliases: []string{"post prandial blood sugar", "postprandial glucose", "ppbs", "glucose pp", "blood sugar pp", "glucose post prandial", "post meal glucose", "pp blood sugar", "glucose 2 hr"}, Unit: "mg/dL", PlausLow: 20, PlausHi: 800, FbLow: 70, FbHigh: 140, HasFb: true,
		What: "the sugar in your blood about two hours after a meal.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "hba1c", Name: "HbA1c", LOINC: "4548-4", Panel: "Blood sugar", Aliases: []string{"hba1c", "glycosylated hemoglobin", "glycated hemoglobin", "glycohemoglobin", "hb a1c", "a1c", "glycosylated haemoglobin", "glycated haemoglobin"}, Unit: "%", Percent: true, PlausLow: 3, PlausHi: 20, FbLow: 4, FbHigh: 5.6, HasFb: true,
		What: "your average blood sugar over roughly the last three months.", LowNote: generalLow, HighNote: generalHigh},
	// ---- Lipids
	{Code: "chol", Name: "Total cholesterol", LOINC: "2093-3", Panel: "Cholesterol and fats", Aliases: []string{"cholesterol", "total cholesterol", "cholesterol total", "serum cholesterol", "t cholesterol"}, Unit: "mg/dL", PlausLow: 50, PlausHi: 600, FbLow: 0, FbHigh: 200, HasFb: true,
		What: "the total amount of cholesterol, a fat-like substance, in your blood.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "tg", Name: "Triglycerides", LOINC: "2571-8", Panel: "Cholesterol and fats", Aliases: []string{"triglycerides", "triglyceride", "tg", "serum triglycerides"}, Unit: "mg/dL", PlausLow: 20, PlausHi: 3000, FbLow: 0, FbHigh: 150, HasFb: true,
		What: "a type of fat carried in your blood.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "hdl", Name: "HDL cholesterol", LOINC: "2085-9", Panel: "Cholesterol and fats", Aliases: []string{"hdl", "hdl cholesterol", "hdl c", "hdl cholesterol direct", "cholesterol hdl"}, Unit: "mg/dL", PlausLow: 5, PlausHi: 150, FbLow: 40, FbHigh: 200, HasFb: true,
		What: "the \"good\" cholesterol carried in your blood.", LowNote: "For HDL a lower number is the one usually discussed with a doctor.", HighNote: generalHigh},
	{Code: "ldl", Name: "LDL cholesterol", LOINC: "13457-7", Panel: "Cholesterol and fats", Aliases: []string{"ldl", "ldl cholesterol", "ldl c", "ldl cholesterol calculated", "ldl cholesterol direct", "cholesterol ldl", "ldl calculated"}, Unit: "mg/dL", PlausLow: 5, PlausHi: 400, FbLow: 0, FbHigh: 100, HasFb: true,
		What: "the \"bad\" cholesterol carried in your blood.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "vldl", Name: "VLDL cholesterol", LOINC: "13458-5", Panel: "Cholesterol and fats", Aliases: []string{"vldl", "vldl cholesterol", "vldl c", "cholesterol vldl"}, Unit: "mg/dL", PlausLow: 1, PlausHi: 200, FbLow: 5, FbHigh: 40, HasFb: true,
		What: "a type of cholesterol carrier made mostly of triglycerides.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "chol_hdl", Name: "Cholesterol/HDL ratio", LOINC: "9830-1", Panel: "Cholesterol and fats", Aliases: []string{"chol hdl ratio", "cholesterol hdl ratio", "total cholesterol hdl ratio", "tc hdl ratio", "chol hdl", "cholesterol hdl c ratio", "total chol hdl cholesterol ratio", "total chol hdl ratio"}, Unit: "ratio", PlausLow: 0.5, PlausHi: 20, FbLow: 0, FbHigh: 5, HasFb: true,
		What: "total cholesterol divided by HDL cholesterol.", LowNote: generalLow, HighNote: generalHigh},
	// ---- Liver
	{Code: "alt", Name: "ALT (SGPT)", LOINC: "1742-6", Panel: "Liver", Aliases: []string{"alt", "sgpt", "alt sgpt", "sgpt alt", "alanine aminotransferase", "alanine transaminase", "sgpt alt"}, Unit: "U/L", PlausLow: 1, PlausHi: 3000, FbLow: 0, FbHigh: 45, HasFb: true,
		What: "an enzyme found mostly in the liver.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "ast", Name: "AST (SGOT)", LOINC: "1920-8", Panel: "Liver", Aliases: []string{"ast", "sgot", "ast sgot", "sgot ast", "aspartate aminotransferase", "aspartate transaminase"}, Unit: "U/L", PlausLow: 1, PlausHi: 3000, FbLow: 0, FbHigh: 40, HasFb: true,
		What: "an enzyme found in the liver and other organs such as muscle.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "alp", Name: "Alkaline phosphatase", LOINC: "6768-6", Panel: "Liver", Aliases: []string{"alkaline phosphatase", "alp", "alk phos", "alkaline phosphatase alp"}, Unit: "U/L", PlausLow: 5, PlausHi: 2000, FbLow: 40, FbHigh: 130, HasFb: true,
		What: "an enzyme found in the liver and bones.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "ggt", Name: "GGT", LOINC: "2324-2", Panel: "Liver", Aliases: []string{"ggt", "gamma gt", "gamma glutamyl transferase", "gamma glutamyl transpeptidase", "ggtp"}, Unit: "U/L", PlausLow: 1, PlausHi: 2000, FbLow: 0, FbHigh: 55, HasFb: true,
		What: "an enzyme found mostly in the liver.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "bil_t", Name: "Total bilirubin", LOINC: "1975-2", Panel: "Liver", Aliases: []string{"bilirubin total", "total bilirubin", "bilirubin", "t bilirubin", "serum bilirubin total"}, Unit: "mg/dL", PlausLow: 0.05, PlausHi: 40, FbLow: 0.2, FbHigh: 1.2, HasFb: true,
		What: "a yellow substance made when old red blood cells are broken down.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "bil_d", Name: "Direct bilirubin", LOINC: "1968-7", Panel: "Liver", Aliases: []string{"bilirubin direct", "direct bilirubin", "conjugated bilirubin", "d bilirubin"}, Unit: "mg/dL", PlausLow: 0, PlausHi: 30, FbLow: 0, FbHigh: 0.3, HasFb: true,
		What: "the part of bilirubin that the liver has already processed.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "alb", Name: "Albumin", LOINC: "1751-7", Panel: "Liver", Aliases: []string{"albumin", "serum albumin", "albumin serum"}, Unit: "g/dL", PlausLow: 1, PlausHi: 7, FbLow: 3.5, FbHigh: 5.2, HasFb: true,
		What: "the main protein in blood, made by the liver.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "tp", Name: "Total protein", LOINC: "2885-2", Panel: "Liver", Aliases: []string{"total protein", "protein total", "serum protein", "proteins total"}, Unit: "g/dL", PlausLow: 3, PlausHi: 11, FbLow: 6.4, FbHigh: 8.3, HasFb: true,
		What: "all the proteins in your blood together.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "glob", Name: "Globulin", LOINC: "10834-0", Panel: "Liver", Aliases: []string{"globulin", "serum globulin"}, Unit: "g/dL", PlausLow: 0.5, PlausHi: 8, FbLow: 2, FbHigh: 3.5, HasFb: true,
		What: "a group of proteins in blood, many made by the immune system.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "ag", Name: "Albumin/Globulin ratio", LOINC: "1759-0", Panel: "Liver", Aliases: []string{"a g ratio", "albumin globulin ratio", "albumin globulin", "ag ratio"}, Unit: "ratio", PlausLow: 0.2, PlausHi: 5, FbLow: 1, FbHigh: 2.2, HasFb: true,
		What: "albumin divided by globulin.", LowNote: generalLow, HighNote: generalHigh},
	// ---- Kidney
	{Code: "creat", Name: "Creatinine", LOINC: "2160-0", Panel: "Kidney", Aliases: []string{"creatinine", "serum creatinine", "creatinine serum"}, Unit: "mg/dL", PlausLow: 0.1, PlausHi: 20, FbLow: 0.7, FbHigh: 1.3, HasFb: true, FbFemale: rng(0.6, 1.1),
		What: "a waste product that your kidneys clear from the blood.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "urea", Name: "Urea", LOINC: "3091-6", Panel: "Kidney", Aliases: []string{"urea", "blood urea", "serum urea"}, Unit: "mg/dL", PlausLow: 2, PlausHi: 300, FbLow: 17, FbHigh: 43, HasFb: true,
		What: "a waste product made when your body breaks down protein.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "bun", Name: "Blood urea nitrogen (BUN)", LOINC: "3094-0", Panel: "Kidney", Aliases: []string{"bun", "blood urea nitrogen", "urea nitrogen"}, Unit: "mg/dL", PlausLow: 1, PlausHi: 150, FbLow: 7, FbHigh: 20, HasFb: true,
		What: "the nitrogen part of urea, a waste product cleared by the kidneys.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "uric", Name: "Uric acid", LOINC: "3084-1", Panel: "Kidney", Aliases: []string{"uric acid", "serum uric acid"}, Unit: "mg/dL", PlausLow: 0.5, PlausHi: 20, FbLow: 3.5, FbHigh: 7.2, HasFb: true, FbFemale: rng(2.6, 6),
		What: "a waste product made when the body breaks down certain foods.", LowNote: generalLow, HighNote: generalHigh},
	// ---- Electrolytes and minerals
	{Code: "na", Name: "Sodium", LOINC: "2951-2", Panel: "Salts and minerals", Aliases: []string{"sodium", "na", "serum sodium", "sodium na"}, Unit: "mmol/L", PlausLow: 90, PlausHi: 180, FbLow: 135, FbHigh: 145, HasFb: true,
		What: "a salt that helps control body water and nerve function.", LowNote: generalLow, HighNote: generalHigh, Urgent: rng(120, 160)},
	{Code: "k", Name: "Potassium", LOINC: "2823-3", Panel: "Salts and minerals", Aliases: []string{"potassium", "k", "serum potassium", "potassium k"}, Unit: "mmol/L", PlausLow: 1.5, PlausHi: 9, FbLow: 3.5, FbHigh: 5.1, HasFb: true,
		What: "a salt that matters for muscles and the heart.", LowNote: generalLow, HighNote: generalHigh, Urgent: rng(2.5, 6.5)},
	{Code: "cl", Name: "Chloride", LOINC: "2075-0", Panel: "Salts and minerals", Aliases: []string{"chloride", "cl", "serum chloride"}, Unit: "mmol/L", PlausLow: 60, PlausHi: 140, FbLow: 98, FbHigh: 107, HasFb: true,
		What: "a salt that helps keep fluid balance in the body.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "ca", Name: "Calcium", LOINC: "17861-6", Panel: "Salts and minerals", Aliases: []string{"calcium", "serum calcium", "calcium total", "total calcium"}, Unit: "mg/dL", PlausLow: 4, PlausHi: 18, FbLow: 8.6, FbHigh: 10.2, HasFb: true,
		What: "a mineral important for bones, muscles and nerves.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "phos", Name: "Phosphorus", LOINC: "2777-1", Panel: "Salts and minerals", Aliases: []string{"phosphorus", "phosphate", "inorganic phosphorus", "serum phosphorus"}, Unit: "mg/dL", PlausLow: 0.5, PlausHi: 12, FbLow: 2.5, FbHigh: 4.5, HasFb: true,
		What: "a mineral that works with calcium for bones.", LowNote: generalLow, HighNote: generalHigh},
	// ---- Thyroid
	{Code: "tsh", Name: "TSH", LOINC: "3016-3", Panel: "Thyroid", Aliases: []string{"tsh", "thyroid stimulating hormone", "tsh ultrasensitive", "tsh 3rd generation", "ultrasensitive tsh", "tsh ultra sensitive"}, Unit: "uIU/mL", PlausLow: 0.001, PlausHi: 200, FbLow: 0.4, FbHigh: 4.2, HasFb: true,
		What: "a hormone from the brain that tells the thyroid how much to work.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "t3", Name: "Total T3", LOINC: "3053-6", Panel: "Thyroid", Aliases: []string{"t3", "total t3", "triiodothyronine", "t3 total", "tri iodothyronine"}, Unit: "ng/dL", PlausLow: 10, PlausHi: 800, FbLow: 80, FbHigh: 200, HasFb: true,
		What: "an active thyroid hormone in the blood.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "t4", Name: "Total T4", LOINC: "3026-0", Panel: "Thyroid", Aliases: []string{"t4", "total t4", "thyroxine", "t4 total"}, Unit: "ug/dL", PlausLow: 0.5, PlausHi: 30, FbLow: 5.1, FbHigh: 14.1, HasFb: true,
		What: "the main hormone made by the thyroid.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "ft3", Name: "Free T3", LOINC: "3051-0", Panel: "Thyroid", Aliases: []string{"free t3", "ft3", "free triiodothyronine"}, Unit: "pg/mL", PlausLow: 0.3, PlausHi: 20, FbLow: 2, FbHigh: 4.4, HasFb: true,
		What: "the active thyroid hormone T3 that is not attached to proteins.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "ft4", Name: "Free T4", LOINC: "3024-7", Panel: "Thyroid", Aliases: []string{"free t4", "ft4", "free thyroxine"}, Unit: "ng/dL", PlausLow: 0.1, PlausHi: 10, FbLow: 0.8, FbHigh: 1.8, HasFb: true,
		What: "the thyroid hormone T4 that is not attached to proteins.", LowNote: generalLow, HighNote: generalHigh},
	// ---- Vitamins and iron
	{Code: "b12", Name: "Vitamin B12", LOINC: "2132-9", Panel: "Vitamins and iron", Aliases: []string{"vitamin b12", "vit b12", "b12", "cyanocobalamin", "vitamin b 12", "vitamin b12 cobalamin"}, Unit: "pg/mL", PlausLow: 30, PlausHi: 3000, FbLow: 200, FbHigh: 900, HasFb: true,
		What: "a vitamin needed to make blood cells and for nerves.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "vitd", Name: "Vitamin D (25-OH)", LOINC: "1989-3", Panel: "Vitamins and iron", Aliases: []string{"vitamin d", "vit d", "25 oh vitamin d", "25 hydroxy vitamin d", "vitamin d 25 hydroxy", "vitamin d3", "25 oh vit d", "vitamin d total", "25 hydroxy cholecalciferol"}, Unit: "ng/mL", PlausLow: 2, PlausHi: 200, FbLow: 30, FbHigh: 100, HasFb: true,
		What: "the main storage form of vitamin D, which helps keep bones healthy.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "fe", Name: "Iron", LOINC: "2498-4", Panel: "Vitamins and iron", Aliases: []string{"iron", "serum iron", "iron serum"}, Unit: "ug/dL", PlausLow: 5, PlausHi: 500, FbLow: 65, FbHigh: 175, HasFb: true,
		What: "the amount of iron circulating in your blood.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "tibc", Name: "TIBC", LOINC: "2500-7", Panel: "Vitamins and iron", Aliases: []string{"tibc", "total iron binding capacity", "iron binding capacity"}, Unit: "ug/dL", PlausLow: 100, PlausHi: 700, FbLow: 250, FbHigh: 450, HasFb: true,
		What: "how much iron your blood could carry.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "ferr", Name: "Ferritin", LOINC: "2276-4", Panel: "Vitamins and iron", Aliases: []string{"ferritin", "serum ferritin"}, Unit: "ng/mL", PlausLow: 1, PlausHi: 3000, FbLow: 30, FbHigh: 400, HasFb: true, FbFemale: rng(13, 150),
		What: "a protein that stores iron in the body.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "crp", Name: "C-reactive protein (CRP)", LOINC: "1988-5", Panel: "Inflammation", Aliases: []string{"crp", "c reactive protein", "c reactive protein crp", "hs crp", "high sensitivity crp"}, Unit: "mg/L", PlausLow: 0, PlausHi: 500, FbLow: 0, FbHigh: 5, HasFb: true,
		What: "a protein that rises in the blood with inflammation.", LowNote: generalLow, HighNote: generalHigh},
	// ---- Tests with no general range of our own: only the lab's printed range is used
	{Code: "bil_i", Name: "Indirect bilirubin", LOINC: "1971-1", Panel: "Liver", Aliases: []string{"bilirubin indirect", "indirect bilirubin", "unconjugated bilirubin", "serum bilirubin indirect"}, Unit: "mg/dL", PlausLow: 0, PlausHi: 35,
		What: "the part of bilirubin that the liver has not processed yet.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "nonhdl", Name: "Non-HDL cholesterol", LOINC: "43396-1", Panel: "Cholesterol and fats", Aliases: []string{"non hdl cholesterol", "non hdl", "non hdl c", "cholesterol non hdl"}, Unit: "mg/dL", PlausLow: 5, PlausHi: 550,
		What: "total cholesterol with the HDL part taken away.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "ldl_hdl", Name: "LDL/HDL ratio", LOINC: "11054-4", Panel: "Cholesterol and fats", Aliases: []string{"ldl hdl ratio", "ldl hdl cholesterol ratio", "ldl hdl"}, Unit: "ratio", PlausLow: 0.05, PlausHi: 20,
		What: "LDL cholesterol divided by HDL cholesterol.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "apoa1", Name: "Apolipoprotein A1", LOINC: "1869-7", Panel: "Cholesterol and fats", Aliases: []string{"apo a1", "apo a 1", "apolipoprotein a1", "apolipoprotein a 1", "apoa1"}, Unit: "mg/dL", PlausLow: 10, PlausHi: 400,
		What: "the main protein in the particles that carry HDL cholesterol.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "apob", Name: "Apolipoprotein B", LOINC: "1884-6", Panel: "Cholesterol and fats", Aliases: []string{"apo b", "apolipoprotein b", "apob"}, Unit: "mg/dL", PlausLow: 5, PlausHi: 400,
		What: "the main protein in the particles that carry LDL cholesterol.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "amyl", Name: "Amylase", LOINC: "1798-8", Panel: "Pancreas enzymes", Aliases: []string{"amylase", "serum amylase", "amylase serum"}, Unit: "U/L", PlausLow: 1, PlausHi: 5000,
		What: "an enzyme that breaks down starch, made by the pancreas and the salivary glands.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "lipase", Name: "Lipase", LOINC: "3040-3", Panel: "Pancreas enzymes", Aliases: []string{"lipase", "serum lipase", "lipase serum"}, Unit: "U/L", PlausLow: 1, PlausHi: 10000,
		What: "an enzyme that breaks down fat, made mostly by the pancreas.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "uibc", Name: "UIBC", LOINC: "2501-5", Panel: "Vitamins and iron", Aliases: []string{"uibc", "unsaturated iron binding capacity"}, Unit: "ug/dL", PlausLow: 10, PlausHi: 700,
		What: "how much more iron your blood could still carry.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "tsat", Name: "Transferrin saturation", LOINC: "2502-3", Panel: "Vitamins and iron", Aliases: []string{"transferrin saturation", "transferrin saturation %", "iron saturation", "% transferrin saturation"}, Unit: "%", PlausLow: 0, PlausHi: 100, Percent: true,
		What: "the share of your iron-carrying protein that is holding iron.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "hcy", Name: "Homocysteine", LOINC: "13965-9", Panel: "Vitamins and iron", Aliases: []string{"homocysteine", "serum homocysteine", "homocysteine total"}, Unit: "umol/L", PlausLow: 1, PlausHi: 500,
		What: "an amino acid in the blood that your body processes with the help of B vitamins.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "testo", Name: "Total testosterone", LOINC: "2986-8", Panel: "Hormones", Aliases: []string{"testosterone", "testosterone total", "total testosterone", "serum testosterone"}, Unit: "ng/dL", PlausLow: 1, PlausHi: 3000,
		What: "a hormone made mainly in the testicles, and in small amounts in the ovaries and adrenal glands.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "rf", Name: "Rheumatoid factor", LOINC: "11572-5", Panel: "Inflammation", Aliases: []string{"rheumatoid factor", "ra factor", "rheumatoid factor ra", "rf"}, Unit: "IU/mL", PlausLow: 0, PlausHi: 5000,
		What: "an antibody that some people have in their blood.", LowNote: generalLow, HighNote: generalHigh},
	{Code: "egfr", Name: "Estimated GFR", LOINC: "", Panel: "Kidney", Aliases: []string{"egfr", "gfr estimated", "estimated gfr", "estimated glomerular filtration rate", "glomerular filtration rate estimated"}, Unit: "mL/min/1.73m2", PlausLow: 1, PlausHi: 250,
		What: "an estimate of how much blood your kidneys filter each minute.", LowNote: generalLow, HighNote: generalHigh},
}
