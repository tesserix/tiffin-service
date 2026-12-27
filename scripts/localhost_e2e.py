"""Run with Playwright and Chrome against the seeded local Compose stack."""
import re
import time

from playwright.sync_api import expect, sync_playwright

BASE = "http://localhost:3000"
RUN = str(time.time_ns())[-8:]


def login(browser, name):
    page = browser.new_page()
    page.set_default_timeout(10000)
    page.on("pageerror", lambda e: print(name, "browser error", e))
    page.goto(BASE + "/login")
    page.locator('input[type=email]').fill(name + "@example.test")
    page.get_by_text("Continue", exact=True).click()
    page.wait_for_url(lambda url: "/login" not in url)
    if name.startswith("admin"):
        page.goto(BASE + "/admin/messages")
    return page


def send(page, text):
    box = page.get_by_label("Message", exact=True)
    box.fill(text)
    box.press("Enter")
    expect(page.get_by_role("log").get_by_text(text, exact=True)).to_have_count(1)


def check(browser):
    mia, ben, zoe, alex, jo, chef = [
        login(browser, name) for name in ("mia", "ben", "zoe", "admin1", "admin2", "chef")
    ]
    expect(chef.get_by_role("heading", name="Messages")).to_be_visible()
    expect(chef.get_by_role("link", name="Finance")).to_have_count(0)
    days = mia.request.get(BASE + "/api/v1/menu").json()["days"]
    closed = next(d for d in days if d.get("reason") in ("cutoff", "sold_out"))
    opened = next(d for d in days if d["open"])
    mia.get_by_role("tab").nth(days.index(closed)).click()
    mia.get_by_text("Ask the kitchen").click()
    prompt = mia.get_by_label("Message", exact=True).input_value()
    assert "still take an order" in prompt
    send(mia, prompt + "Rice " + RUN)
    expect(mia.get_by_text("Queue position 1")).to_be_visible()
    for n, page in enumerate((ben, zoe), 2):
        page.goto(BASE + "/chat")
        send(page, f"Question {n} {RUN}")
        expect(page.get_by_text(f"Queue position {n}")).to_be_visible()
        expect(page.get_by_text("Rice " + RUN)).to_have_count(0)
    print("Private chats and FIFO positions 1, 2, 3 passed")
    alex.get_by_role("button", name=re.compile("Notifications, [1-9]")).click()
    expect(alex.get_by_text("Chat added to queue").first).to_be_visible()
    alex.get_by_text("Mark all read").click()
    expect(alex.get_by_role("button", name="Notifications, 0 unread")).to_be_visible()
    alex.keyboard.press("Escape")
    alex.get_by_text("Accept chat", exact=True).click()
    expect(mia.get_by_text("Connected to the kitchen")).to_be_visible()
    expect(zoe.get_by_text("1 waiting ahead · 1 in service")).to_be_visible()
    send(alex, "Yes, agreed " + RUN)
    expect(mia.get_by_text("Yes, agreed " + RUN)).to_be_visible()
    mia.get_by_role("button", name=re.compile("Notifications, [1-9]")).click()
    expect(mia.get_by_text("New kitchen reply").first).to_be_visible()
    mia.keyboard.press("Escape")
    alex.get_by_text("End chat", exact=True).click()
    expect(mia.get_by_text("Chat ended. Send")).to_be_visible()
    expect(zoe.get_by_text("Queue position 2")).to_be_visible()
    jo.get_by_text("Accept chat", exact=True).click()
    expect(ben.get_by_text("Connected to the kitchen")).to_be_visible()
    send(jo, "Second " + RUN)
    expect(ben.get_by_text("Second " + RUN)).to_be_visible()
    chef.get_by_text("Accept chat", exact=True).click()
    expect(zoe.get_by_text("Connected to the kitchen")).to_be_visible()
    send(chef, "Third " + RUN)
    expect(zoe.get_by_text("Third " + RUN)).to_be_visible()
    for page in (jo, chef):
        page.get_by_text("End chat", exact=True).click()
    mia.reload()
    expect(mia.get_by_text("Yes, agreed " + RUN)).to_be_visible()
    expect(mia.get_by_text("Second " + RUN)).to_have_count(0)
    print("Handoff, concurrent service, bells, chef and transcript reload passed")
    alex.get_by_role("button", name=re.compile("Mia P")).click()
    alex.get_by_text("Add order manually").click()
    expect(alex.get_by_role("combobox", name="Customer")).to_contain_text("Mia P")
    alex.get_by_role("combobox", name="Delivery day").click()
    alex.locator('[role="option"][data-value="' + closed["date"] + '"]').click()
    alex.get_by_role("spinbutton").first.fill("2")
    note = "Peanut allergy " + RUN
    alex.locator("textarea").fill(note)
    expect(alex.get_by_role("radio", name="PayID")).to_be_checked()
    alex.get_by_role("radio", name="Cash").check()
    alex.get_by_text("Place cash order").click()
    expect(alex.get_by_text(note)).to_be_visible()
    mia.get_by_role("button", name=re.compile("Notifications, [1-9]")).click()
    expect(mia.get_by_text("Order placed ·").first).to_contain_text(closed["date"])
    mia.get_by_text("Order placed ·").first.click()
    expect(mia.get_by_text(note)).to_be_visible()
    print("Manual closed-day order, dietary note and notification link passed")
    ben.goto(BASE)
    ben.get_by_role("button", name=re.compile("^Add ")).first.click()
    ben.get_by_role("link", name=re.compile("Cart,")).click()
    note = "Dairy free " + RUN
    ben.locator("textarea").fill(note)
    expect(ben.get_by_role("radio", name="PayID")).to_be_checked()
    ben.get_by_text("Place order ·").click()
    expect(ben.get_by_text(note)).to_be_visible()
    expect(ben.get_by_text("PayID ·", exact=False).first).to_be_visible()
    alex.get_by_role("button", name=re.compile("Notifications, [1-9]")).click()
    expect(alex.get_by_text("Order placed ·").first).to_contain_text(opened["date"])
    alex.get_by_text("Order placed ·").first.click()
    expect(alex.get_by_text(note)).to_be_visible()
    print("Customer checkout and kitchen dietary warning passed")


if __name__ == "__main__":
    with sync_playwright() as playwright:
        check(playwright.chromium.launch(channel="chrome"))
