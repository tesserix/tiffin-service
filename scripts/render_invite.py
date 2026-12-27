"""Render the invitation locally on the hosted runner without an external QR service."""
import json
from pathlib import Path

import qrcode

url = json.loads(Path("lib/invite.json").read_text())["invite"]
code = qrcode.QRCode(error_correction=qrcode.constants.ERROR_CORRECT_Q, box_size=8, border=4)
code.add_data(url.encode("ascii"), optimize=0)
code.make(fit=True)
image = code.make_image(fill_color="black", back_color="white").convert("L")
image.save("public/mothers-den-whatsapp.png")
