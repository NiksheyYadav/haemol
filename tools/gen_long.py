"""Makes made-up 40-page reports: values on page 3 (synth-C) and page 38 (synth-D),
advice text with stray numbers on every other page. Usage: gen_long.py OUT.pdf [--scan]"""
import sys
import pymupdf

out, scan = sys.argv[1], "--scan" in sys.argv
doc = pymupdf.open()
for n in range(1, 41):
    src = {3: "testdata/synth/synth-C-indian-units.pdf", 38: "testdata/synth/synth-D-fourteen.pdf"}.get(n)
    if src:
        doc.insert_pdf(pymupdf.open(src), from_page=0, to_page=0)
        continue
    p = doc.new_page(width=595, height=842)
    p.insert_text((60, 80), f"About your health, page {n} of 40", fontsize=16)
    for i, line in enumerate([
        "This page is made up. It has advice and no test results.",
        "Walk for 30 minutes on 5 days of the week.",
        "Drink 8 glasses of water and sleep 7 to 8 hours.",
        "Ask your doctor before you change any medicine.",
        "Call the help desk between 9 and 18 on any working day."]):
        p.insert_text((60, 130 + i * 24), line, fontsize=11)
if scan:
    img = pymupdf.open()
    for p in doc:
        q = img.new_page(width=p.rect.width, height=p.rect.height)
        q.insert_image(q.rect, stream=p.get_pixmap(dpi=150).tobytes("jpg", jpg_quality=80))
    doc = img
doc.set_metadata({})
doc.save(out, garbage=4, deflate=True)
print(out, doc.page_count, "pages")
