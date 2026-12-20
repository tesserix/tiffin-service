"""Local Chrome checks for notification audio, bell placement and typing."""
import re
import subprocess

from playwright.sync_api import expect, sync_playwright

from localhost_e2e import BASE, RUN, login, send


def bell(page):
    return page.get_by_role("button", name=re.compile("^Notifications,"))


def check_corner(page):
    button = bell(page)
    expect(button).to_be_visible()
    box = button.bounding_box()
    assert box["x"] + box["width"] >= page.viewport_size["width"] - 60, box
    assert box["y"] < 50, box


def chimes(page):
    return page.evaluate("window.chimes")


def check(browser):
    customer = login(browser, "zoe")
    staff = login(browser, "admin2")
    for page, path in [(customer, "/chat"), (staff, "/admin/messages")]:
        page.add_init_script("""
          window.chimes = 0;
          const start = OscillatorNode.prototype.start;
          OscillatorNode.prototype.start = function(...args) {
            if (this.context.state === 'running') window.chimes++;
            return start.apply(this, args);
          };
        """)
        page.goto(BASE + path)
        check_corner(page)
        bell(page).click()
        expect(page.get_by_text("Sound on", exact=True)).to_be_visible()
        page.keyboard.press("Escape")
        assert chimes(page) == 0
    send(customer, "Testing typing " + RUN)
    staff.wait_for_function("window.chimes > 0", timeout=6000)
    staff.get_by_role("button", name=re.compile("Zoe R.*waiting")).click()
    staff.get_by_text("Accept chat", exact=True).click()
    expect(customer.get_by_text("Connected to the kitchen")).to_be_visible()
    customer.wait_for_function("window.chimes > 0", timeout=6000)
    for sender, peer in [(customer, staff), (staff, customer)]:
        box = sender.get_by_label("Message", exact=True)
        box.fill("private draft " + RUN)
        indicator = peer.get_by_text(re.compile("is typing"))
        expect(indicator).to_be_visible()
        expect(peer.get_by_text("private draft " + RUN)).to_have_count(0)
        expect(indicator).to_have_count(0, timeout=6000)
        box.fill("")
    bell(customer).click()
    customer.get_by_text("Sound on", exact=True).click()
    customer.keyboard.press("Escape")
    before = chimes(customer)
    send(staff, "Reply " + RUN)
    expect(customer.get_by_text("Reply " + RUN, exact=True)).to_be_visible()
    customer.wait_for_timeout(2300)
    assert chimes(customer) == before
    # Only advance the deadline of this exact synthetic conversation.
    result = subprocess.run(
        ["docker", "compose", "exec", "-T", "postgres", "psql", "-U", "tiffin",
         "-v", "ON_ERROR_STOP=1", "-v", "reply=Reply " + RUN, "-At"],
        input="""update chat_threads t set reply_due=now()
                 from users u, chat_messages m
                 where u.id=t.user_id and u.email='zoe@example.test'
                 and m.seq=t.last_seq and m.body=:'reply'
                 and t.state='active' and t.reply_due is not null;""",
        check=True, capture_output=True, text=True,
    )
    assert "UPDATE 1" in result.stdout
    expect(customer.get_by_text("Chat ended. Send")).to_be_visible(timeout=10000)
    send(customer, "Resume " + RUN)
    expect(customer.get_by_text("Queue position")).to_be_visible()
    expect(customer.get_by_text("Reply " + RUN, exact=True)).to_be_visible()
    staff.get_by_text("Accept chat", exact=True).click()
    expect(customer.get_by_text("Connected to the kitchen")).to_be_visible()
    staff.get_by_text("End chat", exact=True).click()
    expect(customer.get_by_text("Chat ended. Send")).to_be_visible()
    for page in [customer, staff]:
        page.set_viewport_size({"width": 390, "height": 844})
        page.evaluate("window.scrollTo(0,0)")
        check_corner(page)
    print("Top-right bells, live audio, mute, typing, timeout and resume passed")


if __name__ == "__main__":
    with sync_playwright() as playwright:
        check(playwright.chromium.launch(channel="chrome"))
