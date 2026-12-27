"""Two independent sessions against the production export with a synthetic relay."""
from pathlib import Path
from urllib.parse import urlsplit, parse_qs

from playwright.sync_api import sync_playwright, expect


def check(browser):
    messages, sockets = [], {}
    receipts = {"owner": 0, "customer": 0}
    typing_requests = []
    typing = {"owner": False, "customer": False}

    def portal(role):
        staff = role == "owner"
        peer = "customer" if staff else "owner"
        page = browser.new_page()
        page.set_default_timeout(6000)
        page.on("pageerror", lambda error: print("Fixture error", error))

        def connect(ws):
            sockets[role] = ws
            ws.on_message(lambda message: sockets[peer].send(message) if peer in sockets else None)

        def respond(route):
            request = route.request
            url = urlsplit(request.url)
            path = url.path
            if path.startswith("/_next/"):
                return route.continue_()
            if request.is_navigation_request():
                return route.fulfill(path=Path("out") / (path.strip("/") + ".html"))
            if not path.startswith("/api/v1/"):
                return route.abort()
            if path.endswith("/me"):
                return route.fulfill(json={"user": dict(id=role, name=role, email=role+"@example.test", is_admin=staff)})
            if path.endswith("/notifications"):
                return route.fulfill(json=dict(events=[], state="active"))
            if path.endswith("/threads"):
                return route.fulfill(json={"threads": [dict(state="active", ticket=1, agent="owner", user_id="customer", thread_id="test", name="Maya", unread=0, updated_at="2026-12-01T00:00:00Z")], "token": 1})
            if path.endswith("/identity"):
                return route.fulfill(json={"name": "Maya"})
            if path.endswith("/socket"):
                return route.fulfill(json={"url": "wss://relay.example.test/live", "ticket": "fixture"})
            if path.endswith("/read"):
                receipts[role] = request.post_data_json["up_to"]
                return route.fulfill(status=204)
            if path.endswith("/typing"):
                typing_requests.append(request.method)
                if request.method == "POST":
                    typing[role] = request.post_data_json["typing"]
                return route.fulfill(json={"typing": typing[peer]})
            if path.endswith("/messages") and request.method == "POST":
                seq = len(messages)+1
                message = dict(seq=seq, id=str(seq), body=request.post_data_json["body"], created_at="2026-12-01T00:00:00Z")
                message["from"] = role
                messages.append(message)
                return route.fulfill(status=201, json={"message": message})
            if path.endswith(("/chat", "/threads/test")):
                after = int(parse_qs(url.query)["after"][0])
                return route.fulfill(json={"messages": messages[after:], "receipt": {"read": receipts[peer], "delivered": receipts[peer]}})
            return route.fulfill(status=204)

        page.route_web_socket("wss://relay.example.test/**", connect)
        page.route("**/*", respond)
        page.goto("http://localhost:4173" + ("/admin/messages" if staff else "/chat"))
        expect(page.get_by_text("Live", exact=True)).to_be_visible()
        return page

    a, b = portal("customer"), portal("owner")
    for sender, receiver, name, body in [(a, b, "Maya", "When is lunch?"), (b, a, "Mother's Den", "At noon")]:
        box = sender.get_by_role("textbox", name="Message")
        box.fill(body)
        expect(receiver.get_by_text(name+" is typing…")).to_be_visible(timeout=2100)
        box.press("Enter")
        expect(receiver.get_by_role("log").get_by_text(body, exact=True)).to_be_visible(timeout=2000)
        expect(receiver.get_by_text(name+" is typing…")).not_to_be_visible()
        expect(sender.get_by_role("log").get_by_text("Read", exact=True).last).to_be_visible(timeout=3000)
    assert "POST" not in typing_requests
    sockets.pop("customer").close()
    box = a.get_by_role("textbox", name="Message")
    box.fill("Thanks")
    box.press("Enter")
    expect(b.get_by_role("log").get_by_text("Thanks", exact=True)).to_be_visible(timeout=7500)
    assert len(messages) == 3


with sync_playwright() as pw:
    chrome = pw.chromium.launch(channel="chrome")
    check(chrome)
    chrome.close()
