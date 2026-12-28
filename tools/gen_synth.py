"""Generates synthetic lab reports (native-text PDFs) with ground truth.
Dev tool only. Output: testdata/synth/<id>.pdf and <id>.json.
Every value here is invented. No real person's data is used."""
import json, os, sys
import fitz  # PyMuPDF

OUT = os.path.join(os.path.dirname(__file__), "..", "testdata", "synth")
os.makedirs(OUT, exist_ok=True)

def write(doc_id, title, sex, header_lines, columns, rows, order, extra_notes=()):
    """columns: list of (role, x_pt, header_text). rows: list of dicts with name,value,unit,range,flag,code, truth fields.
    order: how to lay out (role -> key in row)."""
    doc = fitz.open()
    page = doc.new_page(width=595, height=842)
    y = 60
    page.insert_text((40, y), title, fontsize=14, fontname="helv"); y += 22
    for h in header_lines:
        page.insert_text((40, y), h, fontsize=9, fontname="helv"); y += 13
    y += 8
    for role, x, text in columns:
        page.insert_text((x, y), text, fontsize=9, fontname="hebo")
    y += 6
    page.draw_line((40, y), (555, y)); y += 14
    truth = []
    for r in rows:
        if r.get("section"):
            page.insert_text((40, y), r["section"], fontsize=10, fontname="hebo"); y += 16
            continue
        if y > 780:
            page = doc.new_page(width=595, height=842); y = 60
        cells = {"name": r["name"], "value": r["value_text"], "unit": r.get("unit", ""), "range": r.get("range", ""), "flag": r.get("flag", "")}
        xs = {role: x for role, x, _ in columns}
        name_lines = r.get("name_lines") or [r["name"]]
        extra = r.get("range_lines") or []
        y0 = y
        for i, nl in enumerate(name_lines[:-1]):
            page.insert_text((xs["name"], y), nl, fontsize=9, fontname="helv"); y += 12
        for role in ("name", "value", "unit", "range", "flag"):
            if role in xs:
                t = cells[role] if role != "name" else name_lines[-1]
                if role == "range" and r.get("range_lines"):
                    t = r["range_lines"][0]
                if t:
                    page.insert_text((xs[role], y), t, fontsize=9, fontname="helv")
        y += 12
        for rl in (r.get("range_lines") or [])[1:]:
            page.insert_text((xs["range"], y), rl, fontsize=8, fontname="helv"); y += 11
        y += 5
        truth.append({"name": r["name"], "code": r["code"], "value": r["value"], "unit": r["unit_canon"], "range_low": r.get("rlow"), "range_high": r.get("rhigh"), "flag": r["truth_flag"], "page": len(doc)})
    for n in extra_notes:
        y += 6
        page.insert_text((40, y), n, fontsize=8, fontname="helv"); y += 11
    doc.save(os.path.join(OUT, doc_id + ".pdf"))
    json.dump({"id": doc_id, "sex": sex, "values": truth}, open(os.path.join(OUT, doc_id + ".json"), "w"), indent=1)

def fl(v, lo, hi):
    return "low" if v < lo else ("high" if v > hi else "normal")

def row(name, code, val, unit, lo, hi, canon_unit=None, flagcol=True, vt=None, factor=1.0, dec=1):
    f = fl(val * factor, lo * factor, hi * factor) if lo is not None else "unknown"
    mark = {"low": "L", "high": "H", "normal": ""}.get(f, "")
    return dict(name=name, code=code, value=round(val * factor, 4), value_text=vt or (f"{val:.{dec}f}"), unit=unit, range=f"{lo:g} - {hi:g}",
                flag=mark if flagcol else "", rlow=lo * factor, rhigh=hi * factor, truth_flag=f, unit_canon=canon_unit or unit)

# ---------- Layout A: Test | Result | Unit | Reference Range | Flag (CBC + lipids + LFT)
A_cols = [("name", 40, "Test"), ("value", 215, "Result"), ("unit", 285, "Unit"), ("range", 370, "Reference Range"), ("flag", 500, "Flag")]
A_rows = [
 {"section": "COMPLETE BLOOD COUNT"},
 row("Haemoglobin", "hgb", 11.2, "g/dL", 13.0, 17.0),
 row("Total RBC Count", "rbc", 4.1, "10^6/uL", 4.5, 5.5, dec=2),
 row("Total WBC Count", "wbc", 7.4, "10^3/uL", 4.0, 11.0),
 row("Platelet Count", "plt", 245, "10^3/uL", 150, 410, dec=0),
 row("Hematocrit (PCV)", "hct", 34.1, "%", 40, 50),
 row("MCV", "mcv", 83.2, "fL", 80, 100),
 row("MCH", "mch", 27.3, "pg", 27, 32),
 row("MCHC", "mchc", 32.8, "g/dL", 31.5, 34.5),
 {"section": "LIPID PROFILE"},
 row("Total Cholesterol", "chol", 212, "mg/dL", 0, 200, dec=0),
 row("Triglycerides", "tg", 140, "mg/dL", 0, 150, dec=0),
 row("HDL Cholesterol", "hdl", 38, "mg/dL", 40, 60, dec=0),
 row("LDL Cholesterol", "ldl", 146, "mg/dL", 0, 100, dec=0),
 {"section": "LIVER FUNCTION"},
 row("SGPT (ALT)", "alt", 52, "U/L", 0, 45, dec=0),
 row("SGOT (AST)", "ast", 31, "U/L", 0, 40, dec=0),
 row("Bilirubin Total", "bil_t", 0.8, "mg/dL", 0.2, 1.2),
]
# make LDL consistent-ish: 212 - 38 - 140/5 = 146  (ok)
write("synth-A-cbc-lipid-lft", "Sample Diagnostics Pvt Ltd  -  Laboratory Report", "male",
      ["Patient Name: TEST PATIENT ONE        Age/Sex: 34 Y / Male", "Sample ID: 2026120045         Collected: 12/12/2026 08:10", "Referred by: Dr. Example"],
      A_cols, A_rows, None, ["Note: Results relate only to the sample tested. Page 1 of 1"])

# ---------- Layout B: Investigation | Observed Value | Reference Range | Units, banded + wrapped names
B_cols = [("name", 40, "Investigation"), ("value", 230, "Observed Value"), ("range", 330, "Reference Range"), ("unit", 480, "Units")]
def rowB(name, code, val, unit, lines, lo, hi, dec=1, name_lines=None, canon=None, factor=1.0):
    r = row(name, code, val, unit, lo, hi, dec=dec, canon_unit=canon, factor=factor)
    r["range_lines"] = lines
    r["flag"] = ""
    if name_lines:
        r["name_lines"] = name_lines
    return r
B_rows = [
 {"section": "BIOCHEMISTRY"},
 rowB("Glucose Fasting", "glu_f", 108, "mg/dL", ["70 - 99"], 70, 99, dec=0),
 rowB("HbA1c", "hba1c", 5.9, "%", ["Normal: < 5.7", "Prediabetes: 5.7 - 6.4", "Diabetes: >= 6.5"], 0, 5.7),
 rowB("Total Cholesterol", "chol", 232, "mg/dL", ["Desirable: < 200", "Borderline: 200 - 239", "High: >= 240"], 0, 200, dec=0),
 rowB("Creatinine", "creat", 0.9, "mg/dL", ["0.7 - 1.3"], 0.7, 1.3),
 rowB("Uric Acid", "uric", 7.8, "mg/dL", ["3.5 - 7.2"], 3.5, 7.2),
 rowB("Vitamin D (25-OH)", "vitd", 18.0, "ng/mL", ["Deficient: < 20", "Insufficient: 20 - 29", "Sufficient: 30 - 100"], 30, 100),
 rowB("Vitamin B12", "b12", 310, "pg/mL", ["200 - 900"], 200, 900, dec=0),
 {"section": "THYROID"},
 rowB("TSH", "tsh", 6.1, "uIU/mL", ["0.4 - 4.2"], 0.4, 4.2),
 rowB("Free T4", "ft4", 1.1, "ng/dL", ["0.8 - 1.8"], 0.8, 1.8),
 rowB("Sodium", "na", 139, "mmol/L", ["135 - 145"], 135, 145, dec=0),
 rowB("Potassium", "k", 4.4, "mmol/L", ["3.5 - 5.1"], 3.5, 5.1),
]
# fix truth for banded: vitD low (18<30), hba1c high(5.9>=5.7), chol high(232>200)
for r in B_rows:
    if r.get("code") == "hba1c": r.update(truth_flag="high", rlow=None, rhigh=5.7)
    if r.get("code") == "chol": r.update(truth_flag="high", rlow=None, rhigh=200)
    if r.get("code") == "vitd": r.update(truth_flag="low", rlow=30, rhigh=100)
write("synth-B-banded", "Demo Path Labs  |  Health Check Report", "female",
      ["Name: TEST PATIENT TWO     Age: 41 Years     Sex: Female", "Lab No: 77120934    Registered: 12-Dec-2026", "Ref. Doctor: SELF"],
      B_cols, B_rows, None, ["--- End of report ---"])

# ---------- Layout C: Parameter | Value | Unit | Normal Range (no flag col); lakh/cumm style units; wrapped test name
C_cols = [("name", 40, "Parameter"), ("value", 240, "Value"), ("unit", 310, "Unit"), ("range", 400, "Normal Range")]
def rowC(name, code, vt, val, unit, rng, lo, hi, canon, factor, name_lines=None):
    f = fl(val * factor, lo, hi)
    d = dict(name=name, code=code, value=round(val * factor, 4), value_text=vt, unit=unit, range=rng, flag="", rlow=lo, rhigh=hi, truth_flag=f, unit_canon=canon)
    if name_lines: d["name_lines"] = name_lines
    return d
C_rows = [
 {"section": "HAEMATOLOGY"},
 rowC("Hemoglobin", "hgb", "15.8", 15.8, "gm/dL", "13.0 - 17.0", 13.0, 17.0, "g/dL", 1),
 rowC("Total Leucocyte Count", "wbc", "11800", 11800, "/cumm", "4000 - 11000", 4.0, 11.0, "10^3/uL", 0.001, name_lines=["Total Leucocyte", "Count"]),
 rowC("Platelet Count", "plt", "2.1", 2.1, "lakhs/cumm", "1.5 - 4.1", 150, 410, "10^3/uL", 100),
 rowC("Neutrophils", "neut", "62", 62, "%", "40 - 80", 40, 80, "%", 1),
 rowC("Lymphocytes", "lymph", "28", 28, "%", "20 - 40", 20, 40, "%", 1),
 rowC("Monocytes", "mono", "6", 6, "%", "2 - 10", 2, 10, "%", 1),
 rowC("Eosinophils", "eos", "4", 4, "%", "1 - 6", 1, 6, "%", 1),
 rowC("Basophils", "baso", "0", 0, "%", "0 - 2", 0, 2, "%", 1),
 rowC("ESR", "esr", "18", 18, "mm/hr", "0 - 15", 0, 15, "mm/h", 1),
]
write("synth-C-indian-units", "City Pathology Centre", "male",
      ["Patient: TEST PATIENT THREE (M)   Age: 29   Date: 12/12/2026", "Barcode: 55012233"],
      C_cols, C_rows, None, ["Please correlate clinically."])

# ---------- Layout D: the 14-value acceptance case (old code got 2 of 14)
D_cols = [("name", 50, "Test Name"), ("value", 230, "Result"), ("unit", 310, "Units"), ("range", 400, "Biological Ref. Interval")]
D_rows = [
 row("Haemoglobin", "hgb", 12.1, "g/dL", 13.5, 17.5),
 row("RBC Count", "rbc", 4.4, "10^6/uL", 4.5, 5.9, dec=2),
 row("WBC Count", "wbc", 6.8, "10^3/uL", 4.0, 11.0),
 row("Platelets", "plt", 198, "10^3/uL", 150, 450, dec=0),
 row("Hematocrit", "hct", 38.0, "%", 41, 53),
 row("MCV", "mcv", 86.4, "fL", 80, 100),
 row("MCH", "mch", 27.5, "pg", 27, 33),
 row("MCHC", "mchc", 31.8, "g/dL", 31.5, 36),
 row("Glucose Fasting", "glu_f", 92, "mg/dL", 70, 99, dec=0),
 row("Creatinine", "creat", 1.0, "mg/dL", 0.7, 1.3),
 row("ALT", "alt", 28, "U/L", 7, 56, dec=0),
 row("AST", "ast", 24, "U/L", 10, 40, dec=0),
 row("TSH", "tsh", 2.3, "uIU/mL", 0.4, 4.0),
 row("Total Cholesterol", "chol", 176, "mg/dL", 0, 200, dec=0),
]
for r in D_rows: r["flag"] = ""
write("synth-D-fourteen", "Acceptance Case: 14 values", "male",
      ["Name: TEST PATIENT FOUR    Age: 33    Sex: Male", "ID: 9001"], D_cols, D_rows, None, [])
print("ok")

# ---------- Layout E: harder. Right-aligned numbers, inline H/L, ranges without spaces, decoys, a paragraph with numbers
def write_E():
    doc = fitz.open(); page = doc.new_page(width=595, height=842)
    page.insert_text((40, 60), "Metro Lab Network - Patient Report", fontsize=14, fontname="helv")
    for i, t in enumerate(["Patient: TEST PATIENT FIVE   Gender: Female   Age: 52", "Ref ID: 20261212-77   Report date 12/12/2026   Pin 560001", "Phone 080 4000 1234  Fax 080 4000 1235"]):
        page.insert_text((40, 80 + 13 * i), t, fontsize=9, fontname="helv")
    y = 140
    heads = [("TEST DESCRIPTION", 40), ("RESULT", 250), ("UNITS", 330), ("REFERENCE VALUE", 410)]
    for t, x in heads: page.insert_text((x, y), t, fontsize=9, fontname="hebo")
    y += 18
    data = [
        ("Hemoglobin", 10.9, "g/dL", "12.0-15.5", "hgb", "L", 10.9, 12.0, 15.5, "g/dL", "low"),
        ("Total Leukocyte Count", 6.2, "10^3/uL", "4.0-11.0", "wbc", "", 6.2, 4.0, 11.0, "10^3/uL", "normal"),
        ("Ferritin", 9.0, "ng/mL", "13-150", "ferr", "L", 9.0, 13, 150, "ng/mL", "low"),
        ("Creatinine", 0.7, "mg/dL", "0.6-1.1", "creat", "", 0.7, 0.6, 1.1, "mg/dL", "normal"),
        ("TSH", 3.1, "uIU/mL", "0.4-4.2", "tsh", "", 3.1, 0.4, 4.2, "uIU/mL", "normal"),
        ("Vitamin B12", 188, "pg/mL", "200-900", "b12", "L", 188, 200, 900, "pg/mL", "low"),
        ("LDL Cholesterol", 131, "mg/dL", "<100", "ldl", "H", 131, None, 100, "mg/dL", "high"),
    ]
    truth = []
    for name, val, unit, rng, code, flag, v, lo, hi, cu, tf in data:
        vt = f"{val:g}" + (f" {flag}" if flag else "")
        page.insert_text((40, y), name, fontsize=9, fontname="helv")
        w = fitz.get_text_length(vt, fontname="helv", fontsize=9)
        page.insert_text((290 - w, y), vt, fontsize=9, fontname="helv")   # right aligned at x=290
        page.insert_text((330, y), unit, fontsize=9, fontname="helv")
        page.insert_text((410, y), rng, fontsize=9, fontname="helv")
        truth.append({"name": name, "code": code, "value": v, "unit": cu, "range_low": lo, "range_high": hi, "flag": tf, "page": 1})
        y += 17
    y += 10
    for t in ["Interpretation: Values marked L or H are outside the reference interval. 1 in 3 people may see variation of 5 to 10 percent.",
              "Call 1800 120 4455 for home collection. Next test due in 6 months.", "Page 1 of 1"]:
        page.insert_text((40, y), t, fontsize=8, fontname="helv"); y += 11
    doc.save(os.path.join(OUT, "synth-E-hard.pdf"))
    json.dump({"id": "synth-E-hard", "sex": "", "values": truth}, open(os.path.join(OUT, "synth-E-hard.json"), "w"), indent=1)
write_E()

# ---------- Layout F: no table header, "Name : value unit (range)" lines
def write_F():
    doc = fitz.open(); page = doc.new_page(width=595, height=842)
    page.insert_text((40, 60), "Home Health Lab - Summary", fontsize=14, fontname="helv")
    page.insert_text((40, 80), "Name: TEST PATIENT SIX    Age: 45    Sex: Male", fontsize=9, fontname="helv")
    y = 120
    lines = [("Haemoglobin", "14.9 g/dL (13.0 - 17.0)", "hgb", 14.9, "g/dL", 13.0, 17.0, "normal"),
             ("Fasting Blood Sugar", "131 mg/dL (70 - 99)", "glu_f", 131, "mg/dL", 70, 99, "high"),
             ("HbA1c", "6.8 % (4.0 - 5.6)", "hba1c", 6.8, "%", 4.0, 5.6, "high"),
             ("Serum Creatinine", "1.1 mg/dL (0.7 - 1.3)", "creat", 1.1, "mg/dL", 0.7, 1.3, "normal")]
    truth = []
    for name, rest, code, v, u, lo, hi, tf in lines:
        page.insert_text((40, y), f"{name} : {rest}", fontsize=10, fontname="helv"); y += 18
        truth.append({"name": name, "code": code, "value": v, "unit": u, "range_low": lo, "range_high": hi, "flag": tf, "page": 1})
    page.insert_text((40, y + 10), "Sample taken at 07:30. Lab no 4411.", fontsize=8, fontname="helv")
    doc.save(os.path.join(OUT, "synth-F-inline.pdf"))
    json.dump({"id": "synth-F-inline", "sex": "", "values": truth}, open(os.path.join(OUT, "synth-F-inline.json"), "w"), indent=1)
write_F()
print("ok2")

# ---------- Layout G: needs-review case: an unknown test name and an implausible value (misread hemoglobin 31.0)
def write_G():
    cols = [("name", 40, "Test"), ("value", 230, "Result"), ("unit", 300, "Unit"), ("range", 380, "Reference Range")]
    rows = [row("Haemoglobin", "hgb", 31.0, "g/dL", 13.0, 17.0), row("Total WBC Count", "wbc", 7.1, "10^3/uL", 4.0, 11.0)]
    rows.append(dict(name="Zonulin Marker", code="", value=55.0, value_text="55.0", unit="ng/mL", range="0 - 60", flag="", rlow=0, rhigh=60, truth_flag="unknown", unit_canon="ng/mL"))
    write("synth-G-needs-review", "Review Case Lab", "male", ["Name: TEST PATIENT SEVEN   Sex: Male   Age: 50"], cols, rows, None, [])
write_G()
print("ok3")
