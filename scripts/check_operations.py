"""Exercise live customer and kitchen updates against the hosted static export."""
from pathlib import Path
from urllib.parse import urlsplit

from PIL import Image
from playwright.sync_api import expect, sync_playwright
import zxingcpp


INVITE = "https://chat.whatsapp.com/JqrrcBezeERE9EOUuLaQZN"
qr = Path("out/mothers-den-whatsapp.png")
assert qr.read_bytes() == Path("public/mothers-den-whatsapp.png").read_bytes(), "Static export changed the QR"
image = Image.open(qr).convert("L")
code = zxingcpp.read_barcode(image, formats=zxingcpp.BarcodeFormat.QRCode)
assert code is not None, f"Cannot read exported QR at {image.size}"
assert code.bytes == (INVITE + "?mode=gi_t").encode("ascii"), f"Unexpected WhatsApp QR payload length {len(code.bytes)}"
print("Verified WhatsApp QR and invite", flush=True)


def exercise(browser, staff):
    page = browser.new_page(viewport={"width": 390, "height": 844})
    page.on("pageerror", lambda error: print("Portal error", error))
    sockets = []
    progress = ["accepted"]
    burst = [False]
    mixed = [True]
    date = "2026-12-29"

    def respond(route):
        request = route.request
        path = urlsplit(request.url).path
        if path.startswith("/_next/") or path.endswith(".png"):
            return route.continue_()
        if request.is_navigation_request():
            return route.fulfill(path=Path("out") / (path.strip("/") + ".html"))
        day = dict(status=progress[0], id="day", order_id="abcd1234", date=date,
                   deliver_at=date+"T07:00:00Z", deliver_until=date+"T08:00:00Z",
                   can_cancel=progress[0] == "accepted", cancel_fee_now_cents=0, total_cents=1400, delivery_fee_cents=0, collect_cents=1400,
                   customer_name="Maya", distance_km=2, payment_method="payid", has_payid_proof=staff and not burst[0],
                   payment_reference="MDABCD12341229", dietary="Peanut allergy", rewards=[], history=[],
                   lines=[dict(id="line", name="Dal", qty=2, item_id="dal", unit_price_cents=700)])
        if not staff and progress[0] == "delivered":
            day["lines"][0]["qty"] = 1
            day["lines"].append(dict(id="second", name="Rice", qty=1, item_id="rice", unit_price_cents=700))
        if path.endswith("/me"):
            return route.fulfill(json=dict(user=dict(id="chef", name="Sam", email="sam@example.test", is_admin=staff)))
        if path.endswith("/config"):
            return route.fulfill(json=dict(today=date, timezone="Australia/Melbourne", free_lead_minutes=1440,
                                           cancellation_tiers=[dict(lead_minutes=120, percent=50)]))
        if path.endswith("/notifications"):
            return route.fulfill(json=dict(events=[]))
        if path.endswith("/order-socket"):
            assert staff == ("/admin/" in path)
            return route.fulfill(json=dict(url="wss://relay.example.test/live", ticket="test.1.4102444800.test"))
        if path.endswith("/menu"):
            return route.fulfill(json=dict(days=[]))
        if path.endswith("/orders"):
            return route.fulfill(json=dict(orders=[dict(id="abcd1234", created_at=date, days=[day], payment_method="payid", payid="pay@example.test")]))
        if path.endswith("/payid-proof"):
            if staff:
                assert request.method == "GET"
                return route.fulfill(path=qr)
            assert request.method == "POST" and "multipart/form-data" in request.headers["content-type"]
            return route.fulfill(status=204)
        if path.endswith("/contact"):
            assert staff and request.method == "POST"
            return route.fulfill(json=dict(address="42 Fixture Street", phone="0400111222", instructions="Gate 1"))
        if path.endswith("/queue"):
            cards = [dict(day, id=str(i), order_id=f"{i:08d}", customer_name=f"Guest {i}") for i in range(1000)] if burst[0] else [day]
            if mixed[0]:
                cards = [dict(day, status="delivered", id="done", customer_name="Completed guest"), day,
                         dict(day, status="placed", id="new", customer_name="Pending guest")]
            return route.fulfill(json=dict(date=date, cards=cards))
        return route.fulfill(status=204)

    page.route_web_socket("wss://relay.example.test/**", lambda ws: sockets.append(ws))
    page.route("**/*", respond)
    page.goto("http://localhost:4173" + ("/admin/queue" if staff else "/orders"))
    expect(page.get_by_text("Live updates", exact=False).first).to_be_visible()
    join = page.get_by_role("link", name="Join WhatsApp group")
    if staff:
        expect(join).to_have_count(0)
        filters = page.get_by_role("combobox", name="Filter kitchen")
        expect(filters).to_contain_text("All orders")
        expect(page.locator("h3").filter(has_text="guest")).to_have_text(["Pending guest", "Completed guest"])
        expect(page.get_by_role("button", name="Accept", exact=True)).to_be_visible()
        mixed[0] = False
        sockets[-1].send("refresh")
        expect(page.get_by_text("Pending guest")).to_have_count(0)
        filters.click()
        page.get_by_role("option", name="My cooking").click()
        expect(page.get_by_text("No matching orders.", exact=False)).to_be_visible()
        filters.press("Enter")
        page.get_by_role("option", name="Open orders").click()
        day_picker = page.get_by_role("button", name="Day", exact=True)
        day_picker.click()
        expect(page.get_by_role("button", name="Tuesday, 29 December 2026")).to_be_visible()
        page.keyboard.press("Escape")
        expect(day_picker).to_be_focused()
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
        expect(page.get_by_role("button", name="Claim item")).to_be_visible()
        expect(page.get_by_text("Peanut allergy", exact=False)).to_be_visible()
        private = page.get_by_text("42 Fixture Street", exact=False)
        expect(private).to_have_count(0)
        page.get_by_role("button", name="Show contact & address").click()
        expect(private).to_be_visible()
        page.evaluate("window.dispatchEvent(new Event('pagehide'))")
        expect(private).to_have_count(0)
    else:
        expect(join).to_have_attribute("href", INVITE+"?mode=gi_t")
        page.get_by_role("button", name="Show QR code").click()
        expect(page.get_by_role("dialog")).to_be_visible()
        page.keyboard.press("Escape")
        expect(page.get_by_role("dialog")).to_have_count(0)
        expect(page.locator('[aria-current="step"]')).to_have_text("Accepted")
    if staff:
        page.get_by_role("button", name="View PayID receipt").click()
        expect(page.get_by_role("dialog")).to_contain_text("MDABCD12341229")
        page.keyboard.press("Escape")
    else:
        page.get_by_text("Share a PayID receipt", exact=False).click()
        page.get_by_label("PayID screenshot").set_input_files(qr)
        page.get_by_role("button", name="Share receipt", exact=True).click()
        expect(page.get_by_text("Receipt shared", exact=False)).to_be_visible()
    page.get_by_role("button", name="Cancel delivery" if staff else "Cancel", exact=True).click()
    dialog = page.get_by_role("dialog")
    submit = dialog.get_by_role("button", name="Cancel delivery", exact=True)
    expect(submit).to_be_disabled()
    dialog.get_by_label("Cancellation reason").fill("Plans changed")
    with page.expect_request("**/day/cancel") as sent:
        submit.click()
    assert sent.value.post_data_json == {"reason": "Plans changed"}
    expect(dialog).to_have_count(0)
    progress[0] = "ready"
    sockets[-1].send("refresh")
    if staff:
        expect(page.get_by_role("button", name="Out for delivery")).to_be_visible(timeout=3000)
    else:
        expect(page.locator('[aria-current="step"]')).to_have_text("Ready", timeout=3000)
    if not staff:
        progress[0] = "delivered"
        sockets[-1].send("refresh")
        page.get_by_role("button", name="Review Rice").click()
        dialog = page.get_by_role("dialog", name="Review your meal")
        expect(dialog.get_by_role("checkbox")).not_to_be_checked()
        expect(dialog.get_by_role("button", name="Send privately")).to_be_disabled()
        dialog.get_by_role("button", name="4 stars").first.click()
        dialog.get_by_role("button", name="5 stars").last.click()
        dialog.get_by_role("checkbox").check()
        with page.expect_request("**/order-days/day/review") as posted:
            dialog.get_by_role("button", name="Post publicly").click()
        assert posted.value.post_data_json == dict(item_id="rice", rating=4, chef_rating=5, public=True, comment="")
    if staff:
        burst[0] = True
        sockets[-1].send("refresh")
        expect(page.get_by_text("1–25 of 1,000")).to_be_visible()
        expect(page.get_by_role("button", name="Out for delivery")).to_have_count(25)
        page.get_by_role("button", name="Next orders").click()
        expect(page.get_by_text("26–50 of 1,000")).to_be_visible()
        page.get_by_role("searchbox", name="Search orders").fill("Guest 999")
        expect(page.get_by_text("Guest 999", exact=True)).to_be_visible()
        expect(page.get_by_role("button", name="Out for delivery")).to_have_count(1)
    page.close()


def check_preorder(browser, width):
    page = browser.new_page(viewport={"width": width, "height": 844})
    page.clock.set_fixed_time("2027-01-04T12:59:00Z")
    dish = dict(id="dal", name="Dal", kind="single", description="Yellow dal",
                price_cents=300, sizes=[], photos=[])
    dates = ["2027-01-04", "2027-01-05", "2027-01-09", "2027-01-16"]
    days = [dict(date=d, open=i != 1, reason="cutoff" if i == 1 else None,
                 cutoff_at=d+"T09:00:00+11:00", delivery_start="19:30",
                 delivery_end="21:30", items=[dish]) for i, d in enumerate(dates)]

    today = dates[0]

    def respond(route):
        path = urlsplit(route.request.url).path
        if path.endswith("/menu"):
            return route.fulfill(json=dict(community=dict(customers=1), days=[d for d in days if d["date"] >= today]))
        if path.endswith("/config"):
            return route.fulfill(json=dict(today=today, timezone="Australia/Melbourne",
                                           schedule=[dict(open=i != 0) for i in range(7)],
                                           delivery_bands=[], free_lead_minutes=0))
        if "/api/" in path:
            return route.fulfill(status=401)
        return route.continue_()

    page.route("**/*", respond)
    page.goto("http://localhost:4173/")
    community = page.get_by_role("region", name="Our community")
    expect(community).to_have_text("1 customer")
    expect(page.get_by_text("may contain gluten", exact=False)).to_be_visible()
    expect(page.get_by_role("link", name="Privacy & ordering terms")).to_have_attribute("href", "/policies")
    summary = page.locator("summary").filter(has_text="Preorder for the week")
    expect(summary).to_be_in_viewport()
    assert summary.bounding_box()["y"] < page.get_by_role("heading", name="Delivery date").bounding_box()["y"]
    summary.click()
    panel = page.locator("details").filter(has=summary)
    choices = panel.get_by_role("group", name="Days", exact=True).get_by_role("button")
    expect(choices).to_have_count(12)
    expect(choices.filter(has_text="Sun")).to_have_count(0)
    expect(choices.filter(has_text="Tue 5 Jan")).to_be_disabled()
    expect(choices.filter(has_text="Wed 6 Jan")).to_be_disabled()
    expect(choices.filter(has_text="Sat 16 Jan")).to_be_enabled()
    assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
    panel.get_by_role("button", name="All days").click()
    panel.get_by_role("button", name="Add 3 days to cart").click()
    expect(page.get_by_role("link", name="Sign in to order")).to_contain_text("$9.00")
    tabs = page.get_by_role("tab")
    expect(tabs).to_have_count(14)
    expect(tabs.last).to_contain_text("17 Jan")
    expect(tabs.last).to_contain_text("Closed")
    expect(tabs.nth(2)).to_contain_text("Pending")
    expect(tabs.nth(2)).to_be_disabled()
    today = dates[1]
    page.clock.set_fixed_time("2027-01-04T13:01:00Z")
    page.evaluate("window.dispatchEvent(new Event('focus'))")
    expect(tabs.first).to_contain_text("5 Jan")
    expect(tabs.last).to_contain_text("18 Jan")
    expect(tabs).to_have_count(14)
    expect(page.get_by_role("tab", name="Sat 9 Jan")).to_have_attribute("aria-selected", "true")
    days.clear()
    page.reload()
    expect(page.get_by_text("The menu for the coming days", exact=False)).to_be_visible()
    expect(tabs).to_have_count(14)
    expect(page.get_by_role("tab", disabled=False)).to_have_count(0)
    page.close()


with sync_playwright() as pw:
    chrome = pw.chromium.launch(channel="chrome")
    for width in (390, 1280):
        check_preorder(chrome, width)
    exercise(chrome, True)
    exercise(chrome, False)
    chrome.close()
