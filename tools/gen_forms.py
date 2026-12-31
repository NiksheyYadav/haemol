"""Makes a made-up report laid out the way some lab systems print: text inside nested
form blocks, one long page cut into printed pages by clip windows, one page printed
smaller than its column titles, method lines, section titles and advice tables.
Usage: gen_forms.py OUT.pdf"""
import sys
import pymupdf

X = (50, 330, 480, 590)      # name, value, unit, range (on an 800 wide sheet)
sheets = [
    [("T", "Glucose study"), ("R", "Glucose, Fasting", "91.5", "mg/dl", "70 - 100"), ("M", "Method: Hexokinase"),
     ("M", "Machine: MADE UP 100"), ("A", "Normal", "< 100 mg/dl"), ("T", "Vitamin B12"),
     ("R", "VITAMIN B12", "205", "pg/mL", "222\u00a0\u2013\u00a01439"), ("M", "Method: CLIA"),
     ("H", "VITAMIN STATUS", "Adult", "Pediatric"), ("A3", "DEFICIENCY", "<20", "<15"), ("A3", "INSUFFICIENCY", "20 - 30", "15 - 20")],
    [("T", "Inflammation"), ("R", "HS-CRP (HIGH SENSITIVITY C-REACTIVE", "2.75", "mg/L", "< 1.0"), ("C", "PROTEIN)"),
     ("M", "Method: Latex"), ("T", "Potassium - Serum"), ("R", "Serum Potassium", "4.40", "mmol/L", "3.5 - 5.5"),
     ("M", "Machine: MADE UP 100"), ("R", "RHEUMATOID FACTOR", "<10", "IU/mL", "<14")],
    [("T", "Lipid Profile"), ("R", "Total Cholesterol", "221.0", "mg/dL", "Desirable : <200"), ("B", "Method: CHO-POD", "Borderline: 200-239"),
     ("B", "Machine: MADE UP 100", "High : >/=240"), ("R", "Serum HDL Cholesterol", "51.3", "mg/dL", "40 - 60"),
     ("G", "Low risk group", "<100", "<130", "<90"), ("G", "High risk group", "<70", "<100", "<80"),
     ("H", "Age (Years)", "Male", "Female"), ("A3", "17\u201324", "93\u2013131", "\u2014")],
    [("T", "Urine Routine"), ("R", "Colour", "Pale Yellow", "", "Pale Yellow"), ("R", "Creatinine", "88.0", "mg/dl", "20 - 300"),
     ("R", "pH", "6.5", "", "4.5 - 7.5"), ("R", "Glucose", "Negative", "", "Negative"), ("R", "Pus Cells", "1-2", "/HPF", "0 - 5")],
]
FONT = "C:/Windows/Fonts/arial.ttf"


def put(p, x, y, s, size=13):
    p.insert_text((x, y), s, fontsize=size, fontname="ar", fontfile=FONT)


# the long sheet: every printed page's rows one under another, 700 points apart
long = pymupdf.open()
lp = long.new_page(width=800, height=700 * len(sheets))
for n, rows in enumerate(sheets):
    y = 700 * n + 40
    for r in rows:
        k, r = r[0], r[1:]
        if k == "T":
            y += 14
            put(lp, 36, y, r[0], 14)
        elif k == "M":
            put(lp, 52, y - 8, r[0], 10)
            y -= 8
        elif k == "C":
            put(lp, 50, y - 8, r[0])
            y -= 8
        elif k == "B":
            put(lp, 52, y - 8, r[0], 10)
            put(lp, X[3], y - 8, r[1])
            y -= 8
        elif k == "A":
            put(lp, 40, y, r[0], 10)
            put(lp, 180, y, ": " + r[1], 10)
        elif k in ("H", "A3"):
            for x, s in zip((95, 318, 575), r):
                put(lp, x, y, s, 10)
        elif k == "G":
            for x, s in zip((50, 200, 330, 590), r):
                put(lp, x, y, s, 10)
        else:
            for x, s in zip(X, r):
                if s:
                    put(lp, x, y, s)
        y += 26

frames = pymupdf.open()
for n in range(len(sheets)):
    f = frames.new_page(width=800, height=1130)
    for i, (a, b) in enumerate([("Patient Name", ": Made Up Person"), ("Age/Gender", ": 34Y 2M 0D /Male"), ("Sample Type", ": Urine" if n == 3 else ": Serum")]):
        put(f, 50, 60 + 20 * i, a, 11)
        put(f, 220, 60 + 20 * i, b, 11)
    for i, (a, b) in enumerate([("Barcode", ": X000001"), ("Collected On", ": 01/Jan/2020 10:00AM"), ("Status", ": Final")]):
        put(f, 400, 60 + 20 * i, a, 11)
        put(f, 545, 60 + 20 * i, b, 11)
    for x, s in zip(X, ("Test Name", "Value", "Unit", "Bio. Ref Interval")):
        put(f, x, 160, s, 14)
    shrink = 0.92 if n == 1 else 1.0
    f.show_pdf_page(pymupdf.Rect(0, 180, 800 * shrink, 180 + 700 * shrink), long, 0, clip=pymupdf.Rect(0, 700 * n, 800, 700 * (n + 1)))

out = pymupdf.open()
for n in range(len(sheets)):
    out.new_page(width=595, height=842).show_pdf_page(pymupdf.Rect(0, 0, 595, 842), frames, n)
out.subset_fonts()
out.set_metadata({})
out.save(sys.argv[1], garbage=4, deflate=True)
