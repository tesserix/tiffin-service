"""Check extracted coordinates on every rendered A4 page, using only synthetic data."""
import sys
from xml.etree import ElementTree as ET

pages = ET.parse(sys.argv[1]).findall(".//{*}page")
assert len(pages) >= 2
values = []
for number, page in enumerate(pages, 1):
    words = page.findall(".//{*}word")
    assert any(w.text == "INVOICE" for w in words)
    assert any(w.text == "Page" for w in words)
    for word in words:
        assert float(word.get("xMin")) >= 40 and float(word.get("xMax")) < 555
        assert float(word.get("yMax")) < 817
        if word.text.startswith("$") and word.text != "$14.00":
            values.append(word.text)
            assert abs(float(word.get("xMax")) - 539) < 2, word.text
assert values.count("$28.00") == values.count("$3.50") == 14
assert values.count("$443.50") == values.count("$2.50") == 1
print(len(pages), "pages with aligned monetary values and one reconciled grand total")
