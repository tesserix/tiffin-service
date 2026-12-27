"""Local only. Simulate bank receipt for a new seeded customer's test order."""
import re

from playwright.sync_api import expect, sync_playwright

from localhost_e2e import BASE, RUN, login


def check(browser):
    admin = login(browser, "admin2")
    admin.get_by_role("button", name=re.compile("Ben L")).click()
    expect(admin.get_by_text("Ben Lee", exact=True).first).to_be_visible()
    admin.get_by_text("Add order manually").click()
    expect(admin.get_by_role("radio", name="PayID")).to_be_checked()
    admin.get_by_role("radio", name="Cash").check()
    expect(admin.get_by_text("Place cash order")).to_be_visible()
    admin.goto(BASE + "/admin/settings")
    expect(admin.get_by_label("PayID", exact=False).first).to_have_value("kitchen@example.test")
    print("Owner identity, manual payment choices and test recipient passed")

    customer = login(browser, "ben")
    days = customer.request.get(BASE + "/api/v1/menu").json()["days"]
    date = next(d["date"] for d in days if d["open"])
    customer.get_by_role("button", name=re.compile("^Add ")).first.click()
    customer.get_by_role("link", name=re.compile("Cart,")).click()
    expect(customer.get_by_role("radio", name="PayID")).to_be_checked()
    customer.get_by_role("radio", name="Cash").check()
    expect(customer.get_by_text("Pay the driver in cash")).to_be_visible()
    customer.get_by_role("radio", name="PayID").check()
    note = "Test meal " + RUN
    customer.locator("textarea").fill(note)
    customer.get_by_text("Place order ·").click()
    section = customer.locator("section").filter(has_text=note)
    expect(section.get_by_text("kitchen@example.test", exact=True)).to_be_visible()
    expect(section.get_by_text("Test recipient only")).to_be_visible()
    ref = section.get_by_text(re.compile("^MD[A-F0-9]{12}$")).inner_text()
    amount = section.get_by_text("due at delivery").inner_text().split(" · ")[1].split(" ")[0]
    admin.goto(BASE + "/admin/queue?date=" + date)
    card = admin.get_by_text(note).locator("..")
    expect(card.get_by_text(ref, exact=True)).to_be_visible()
    expect(card.get_by_text(amount, exact=True).first).to_be_visible()
    for label in ("Accept", "Start cooking", "Mark ready", "Out for delivery"):
        card.get_by_role("button", name=label, exact=True).click()
    print("Default PayID, cash switch, amount and delivery reference passed")

    deliver = card.get_by_role("button", name="Delivered", exact=True)
    dialog = admin.get_by_role("dialog", name="Confirm PayID receipt")
    deliver.click()
    expect(dialog).to_contain_text(ref)
    expect(dialog).to_contain_text(amount)
    dialog.get_by_role("button", name="Cancel").click()
    expect(deliver).to_be_visible()
    deliver.click()
    dialog.get_by_role("button", name="Confirm receipt").click()
    expect(card.get_by_text("Received", exact=False)).to_be_visible()
    customer.reload()
    expect(section.get_by_text("PayID received")).to_be_visible()
    print("Receipt dismissal, owner confirmation and customer receipt passed")


if __name__ == "__main__":
    with sync_playwright() as playwright:
        check(playwright.chromium.launch(channel="chrome"))
