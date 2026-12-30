"""Exercise the exported portals with isolated synthetic identities in Chrome."""
import json
import re
from datetime import datetime, timedelta, timezone
from pathlib import Path
from urllib.parse import urlsplit

from playwright.sync_api import sync_playwright, expect

PHOTO = "https://lh3.googleusercontent.com/a/fixture"


def check(browser, staff, width, picture):
    with browser.new_context(viewport={"width": width, "height": 780}) as context:
        page = context.new_page()
        user = dict(id="1", name="Maya Rao", email="maya@example.test", is_admin=staff)
        catalogue = [dict(id=str(i), name="Aloo Gobi" + suffix, active=True, price_cents=price,
                          description="Fresh · Photo credits: /media/md27-credits.txt", sizes=[],
                          photos=["md27-gobi.jpg"], photo_key="md27-gobi.jpg", kind="thali" if i == 0 else "item")
                     for i, (suffix, price) in enumerate(zip([" Thali", " · 150 g", " · 300 g", " · 450 g"],
                                                           [1200, 400, 700, 900]))]
        published = [dict(date="2026-12-29", items=[catalogue[0]])]
        recipe = dict(item_id="0", name=catalogue[0]["name"], servings=0, ingredients="", steps="", notes="", revision=0)
        address = {}
        logout = []
        submitted = []
        expenses = []
        campaigns = []
        review_group = []
        invite = "https://chat.whatsapp.com/ABCDEFGHIJKLMNOPQRSTUV"
        security = dict(daily=3, blocked=2, today=25, month=75, sessions=[], recent=[], paused=False,
                        assistants_off=False, publishing_off=False, review_only=False, worker=False, publishing=False)
        grants = {"chatgpt": (datetime.now(timezone.utc) + timedelta(minutes=15)).isoformat()}
        connected = []
        preference = {"interest": ""}
        portions = [dict(size=size, pieces=count, amount=ml, revision=1)
                    for size, count, ml in [("small", 2, 250), ("medium", 3, 500), ("large", 5, 750)]]
        failures = {320: [503], 768: [503, 503]}.get(width, [])

        def respond(route):
            path = urlsplit(route.request.url).path
            if path == "/api/v1/me/address/suggest":
                assert list(route.request.post_data_json) == ["query"]
                return route.fulfill(json={"suggestions": [dict(line1="1 Test Street", suburb="Richmond", postcode="3121", state="VIC")]})
            if path == "/api/v1/me/address/estimate":
                assert set(route.request.post_data_json) == {"line1", "suburb", "postcode"}
                return route.fulfill(json=dict(distance_km=5.001, delivery_fee_cents=350))
            if path == "/api/v1/me/address":
                assert route.request.method == "PUT"
                address.update(route.request.post_data_json)
                return route.fulfill(json={"address": address})
            if path == "/api/v1/me":
                if route.request.method == "PUT":
                    user.update(route.request.post_data_json)
                if failures:
                    return route.fulfill(status=failures.pop(), json={"error": "Temporary outage"})
                return route.fulfill(json={"user": user, "picture": picture, "address": address or None})
            if path == "/api/v1/auth/logout":
                logout.append(route.request.method)
                return route.fulfill(status=204)
            if path.endswith("/notifications"):
                return route.fulfill(json={"events": []})
            if path == "/api/v1/orders/quote":
                return route.fulfill(json=dict(distance_km=5, total_cents=1950, owed_cents=0,
                    days=[dict(date="2026-12-29", items_cents=1600, delivery_fee_cents=350)]))
            if path == "/api/v1/orders":
                if route.request.method == "POST":
                    submitted.append(route.request.post_data_json)
                    return route.fulfill(status=201, json={"id": "abc12345"})
                day = dict(status="placed", id="day", date="2026-12-29", total_cents=1400,
                           delivery_fee_cents=0, lines=[], rewards=[], cancel_fee_cents=0)
                return route.fulfill(json={"orders": [dict(id="abc12345", created_at="2026-12-27", payment_method="cod",
                                                            days=[day], owed_applied_cents=250)]})
            if path == "/api/v1/admin/items":
                if route.request.method == "POST":
                    entry = dict(route.request.post_data_json, id=str(len(catalogue)), photos=[], sizes=[])
                    catalogue.append(entry)
                    return route.fulfill(json=entry)
                return route.fulfill(json={"items": catalogue})
            if path.startswith("/api/v1/admin/items/"):
                entry = catalogue[int(path.split("/")[5])]
                if route.request.method == "DELETE":
                    catalogue.remove(entry)
                    return route.fulfill(status=204)
                if path.endswith("/photos") and route.request.method == "POST":
                    entry["photos"].append("fixture.webp")
                    return route.fulfill(json=dict(photo_key="fixture.webp"))
                if path.endswith("/photos"):
                    entry.update(photos=route.request.post_data_json["keys"], photo_key=route.request.post_data_json["keys"][0])
                else:
                    entry.update(route.request.post_data_json)
                return route.fulfill(json=entry)
            if path == "/api/v1/admin/portions":
                return route.fulfill(json=dict(profiles=[dict(profile="chicken", piece_unit="chicken piece",
                    measure="ml", dishes=["Chicken Curry", "Chicken Kasha"], sizes=portions)]))
            if path == "/api/v1/admin/portions/chicken" and route.request.method == "PUT":
                portions[:] = route.request.post_data_json["sizes"]
                return route.fulfill(status=204)
            if path == "/api/v1/admin/recipes":
                missing = dict(recipe, item_id="1", name=catalogue[1]["name"], revision=0, steps="", ingredients="")
                return route.fulfill(json={"recipes": [recipe, missing]})
            if path == "/api/v1/admin/recipes/0" and route.request.method == "PUT":
                recipe.update(route.request.post_data_json)
                recipe["revision"] += 1
                return route.fulfill(status=204)
            if path == "/api/v1/admin/menu":
                return route.fulfill(json={"days": published})
            if path == "/api/v1/admin/menu/2026-12-29":
                assert route.request.post_data_json == {"item_ids": []}
                published.clear()
                return route.fulfill(status=204)
            if path == "/api/v1/admin/analytics":
                return route.fulfill(json=dict(orders=0, revenue_cents=0, customers=0, new_customers=0,
                    returning_customers=0, cancellation_rate=0, cancelled_days=0, cancel_fee_cents=0,
                    avg_rating=0, per_day=[], top_items=[]))
            if path == "/api/v1/admin/queue":
                return route.fulfill(json={"cards": []})
            if path == "/api/v1/me/meal-updates":
                if route.request.method == "GET":
                    return route.fulfill(json=preference)
                if route.request.method == "PUT":
                    assert route.request.post_data_json == {"interest": "two", "consent": True}
                    preference["interest"] = "two"
                else:
                    assert route.request.method == "DELETE"
                    preference["interest"] = ""
                return route.fulfill(status=204)
            if path == "/api/v1/admin/marketing/subscribers":
                return route.fulfill(json={"subscribers": []})
            if path == "/api/v1/admin/marketing/leads":
                return route.fulfill(json={"leads": [dict(name="Local Hub", segment="Community centres",
                    reason="Group meals", km=4, source="https://www.openstreetmap.org/way/4")]})
            if path == "/api/v1/admin/marketing/connections/drive":
                if route.request.method == "DELETE":
                    connected.clear()
                    return route.fulfill(status=204)
                assert route.request.method == "PUT"
                assert route.request.post_data_json["refresh"] == "demo-refresh"
                return route.fulfill(status=204)
            if path == "/api/v1/admin/marketing/connections/drive/start":
                assert route.request.post_data_json["target"] == "demo-folder"
                return route.fulfill(json=dict(url="https://accounts.google.com/o/oauth2/v2/auth?state=fixture"))
            if route.request.url.startswith("https://accounts.google.com/o/oauth2/v2/auth?state=fixture"):
                # A fresh navigation lets the export fixture apply the production .html rewrite.
                return route.fulfill(content_type="text/html", body=(
                    '<script>location.replace("http://localhost:4173/admin/marketing?code=demo&state=fixture")</script>'))
            if path == "/api/v1/admin/marketing/connections/drive/finish":
                assert route.request.post_data_json == dict(code="demo", state="fixture")
                connected.append(True)
                return route.fulfill(status=204)
            if path == "/api/v1/admin/marketing/review-group":
                if route.request.method == "PUT":
                    assert route.request.post_data_json == {"invite": invite}
                    review_group.append(invite)
                    return route.fulfill(status=204)
                return route.fulfill(json=dict(invite=review_group[0]))
            if path == "/api/v1/admin/marketing/draft":
                data = route.request.post_data_json
                assert data["model"] == "vertex-chat" and data["channel"] == "whatsapp"
                followup = "Make it warmer" in data["brief"]
                if followup:
                    assert "Dinner is ready" in data["brief"]
                return route.fulfill(json=dict(copy="Come home to dinner" if followup else "Dinner is ready", review="Check details", held=not followup))
            if path == "/api/v1/admin/marketing/status":
                return route.fulfill(json=dict(review_group=bool(review_group), drive_app=True, drive=bool(connected), agent=True, models=["bedrock-chat", "vertex-chat"], facebook="", whatsapp="", claude=True, chatgpt=True))
            if path == "/api/v1/admin/marketing/security":
                if route.request.method == "POST":
                    assert route.request.post_data_json == {"action": "pause"}
                    security["paused"] = True
                    return route.fulfill(status=204)
                return route.fulfill(json=security)
            if path == "/api/v1/admin/marketing/disconnect":
                assert route.request.post_data_json == {"client_id": "chatgpt"}
                assert grants.pop("chatgpt")
                return route.fulfill(status=204)
            if path == "/api/v1/admin/marketing":
                if route.request.method == "POST":
                    data = route.request.post_data_json
                    assert data["action"] == "save" and data["channel"] == "whatsapp"
                    assert data["copy"] == "Our lunch menu is ready."
                    campaigns.append(dict(data, revision=1, source="owner", events=[], state="review", ready=False, destination=""))
                    return route.fulfill(status=204)
                return route.fulfill(json=dict(owners=2, posts=campaigns, connections=grants))
            if path == "/api/v1/admin/inventory":
                if route.request.method == "POST":
                    body = route.request.post_data_json
                    assert body["payer_id"] == "2" and body["cents"] == 1250 and body["kind"] == "expense"
                    assert body["shares"] == {"2": 625, "1": 625}
                    return route.fulfill(status=204)
                return route.fulfill(json=dict(sales=0, costs=0, profit=0, deliveries=0, purchases=0, fees=0,
                                               stock=[], entries=[], balances=[], settlements=[]))
            if path == "/api/v1/me/expenses":
                if route.request.method == "POST":
                    body = route.request.post_data_json
                    assert "payer_id" not in body and body["cents"] == 325 and body["label"] == "Milk"
                    expenses.append(dict(body, status="pending"))
                    return route.fulfill(status=204)
                return route.fulfill(json={"expenses": expenses})
            if path == "/api/v1/admin/expenses":
                return route.fulfill(json=dict(pending=[], payers=[
                                                   dict(id="1", name="Maya Rao", role="Owner", ref="654321"),
                                                   dict(id="2", name="Anita", role="Chef", ref="123456")]))
            if path == "/api/v1/admin/availability":
                return route.fulfill(json={"days": []})
            if path == "/api/v1/config":
                return route.fulfill(json=dict(today="2026-12-29", timezone="Australia/Melbourne",
                    loyalty=dict(enabled=False), delivery_bands=[dict(max_km=5)], free_lead_minutes=1440,
                    cancellation_tiers=[dict(lead_minutes=120, percent=50)]))
            if path == "/api/v1/menu":
                dishes = [dict(id=name, name=name, kind="single", sizes=[], price_cents=700,
                               description="Fresh · Photo credits: /media/md27-credits.txt", photo_key="md27-chapati-0-7d01819526.jpg",
                               photos=["md27-chapati-0-7d01819526.jpg", "second.webp"]) for name in ("Dal", "Rice")]
                dishes[1].update(id="chicken", name="Chicken Curry Thali", kind="thali", sizes=[
                    dict(size="small", price_cents=700, portion="2 chicken pieces", components=[]),
                    dict(size="large", price_cents=900, portion="5 chicken pieces", components=[])])
                delivery = dict(delivery_start="18:00", delivery_end="19:00", cutoff_at="2026-12-28T22:00:00Z")
                return route.fulfill(json=dict(community=dict(customers=1234, orders=11), days=[
                    dict(date="2026-12-29", open=True, items=dishes, **delivery),
                    dict(date="2026-12-30", open=False, reason="closed_day", items=[], **delivery),
                ]))
            if path.startswith("/api/"):
                return route.fulfill(status=503, json={"error": "Fixture"})
            if route.request.url == PHOTO:
                return route.fulfill(content_type="image/svg+xml", body='<svg xmlns="http://www.w3.org/2000/svg" width="36" height="36"/>')
            if path.startswith(("/_next/", "/dishes/", "/brand/")):
                return route.continue_()
            if route.request.is_navigation_request():
                return route.fulfill(path=Path("out") / ((path.strip("/") or "index") + ".html"))
            return route.abort()

        page.route("**/*", respond)
        page.goto("http://localhost:4173" + ("/admin" if staff else "/"))
        if width == 768:
            alert = page.get_by_role("alert").filter(has_text="check your session")
            alert.get_by_role("button", name="Retry").click(timeout=5000)
            expect(alert).to_have_count(0)
        trigger = page.get_by_role("button", name="Account for Maya Rao")
        expect(trigger).to_be_visible()
        emblem = page.locator("header img[src='/brand/mothers-den.webp']")
        expect(emblem).to_have_js_property("naturalWidth", 320)
        box = trigger.bounding_box()
        assert width - 100 <= box["x"] + box["width"] <= width and box["y"] < 50
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
        if picture == PHOTO:
            expect(trigger.locator("img")).to_have_js_property("naturalWidth", 36)
            expect(trigger.locator("img")).to_have_attribute("referrerpolicy", "no-referrer")
        else:
            expect(trigger.get_by_text("MR", exact=True)).to_be_visible()
        if staff:
            last_card = page.get_by_text("Nothing ordered in this period.", exact=True)
            expect(last_card).to_be_visible()
            expect(page.get_by_text("Ready to dispatch", exact=True)).to_be_visible()
            # Only dashboard content should scroll, never a blank document underneath it.
            main = page.get_by_role("main")
            main.evaluate("el => el.scrollTop = el.scrollHeight")
            page.evaluate("window.scrollTo(0, document.documentElement.scrollHeight)")
            expect(last_card).to_be_in_viewport()
            assert page.evaluate("window.scrollY === 0"), page.evaluate(
                "({viewport: innerHeight, document: document.documentElement.scrollHeight, scroll: scrollY})")
            if main.evaluate("el => el.scrollTop > 0"):
                assert last_card.evaluate("el => innerHeight - el.closest('[data-slot=card]').getBoundingClientRect().bottom <= 32")
            main.evaluate("el => el.scrollTop = 0")
            toggle = page.get_by_role("button", name="Open navigation")
            if width < 1024:
                toggle.press("Enter")
            nav = page.get_by_role("navigation", name="Workspace")
            expect(nav.get_by_role("link", name="Dashboard")).to_have_attribute("aria-current", "page")
            expect(nav.get_by_role("link", name="Team access")).to_have_attribute("href", "/admin/team")
            if width < 1024:
                page.keyboard.press("Escape")
                expect(toggle).to_be_focused()
                expect(nav).to_be_hidden()
            campaigns.append(dict(id="demo", brief="Weekend menu", revision=2, source="chatgpt", state="review",
                                  channel="facebook", destination="", ready=False, events=[
                                      dict(action="save", revision=1, name="Priya", created="2026-12-22T01:00:00Z"),
                                      dict(action="save", revision=2, name="Maya", created="2026-12-22T02:00:00Z")]))
            page.goto("http://localhost:4173/admin/marketing")
            expect(page.get_by_text("Submitted by Priya via ChatGPT", exact=True)).to_be_visible()
            expect(page.get_by_text("Edited by Maya", exact=True)).to_be_visible()
            page.get_by_role("button", name="AI security", exact=True).click()
            expect(page.get_by_text("2 blocked today", exact=True)).to_be_visible()
            page.get_by_role("button", name="Pause AI agent").click()
            page.get_by_role("button", name="Cancel", exact=True).click()
            assert not security["paused"]
            page.get_by_role("button", name="Pause AI agent").click()
            page.get_by_role("button", name="Confirm change").click()
            expect(page.get_by_role("button", name="Resume AI agent")).to_be_visible()
            expect(page.get_by_text("Publishing off", exact=True)).to_be_visible()
            assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
            page.get_by_role("button", name="AI security", exact=True).click()
            expect(page.get_by_text("Expires soon", exact=True)).to_be_visible()
            page.get_by_role("button", name="Renew ChatGPT").click()
            expect(page.get_by_role("link", name="Open ChatGPT")).to_have_attribute("href", "https://chatgpt.com/plugins")
            page.keyboard.press("Escape")
            page.get_by_role("button", name="Connect my Claude").click()
            expect(page.get_by_role("link", name="Open Claude")).to_have_attribute("href", "https://claude.ai/plugins/yours?filter=connectors-only")
            expect(page.get_by_text("Add → Add custom connector", exact=False)).to_be_visible()
            expect(page.get_by_label("MCP server URL")).to_have_value("https://admin-mothersden.fe3dr.com/api/v1/marketing/mcp")
            page.keyboard.press("Escape")
            page.get_by_role("button", name="Disconnect ChatGPT").click()
            page.get_by_role("button", name="Cancel", exact=True).click()
            expect(page.get_by_role("button", name="Renew ChatGPT")).to_be_visible()
            page.get_by_role("button", name="Disconnect ChatGPT").click()
            page.get_by_role("button", name="Disconnect", exact=True).click()
            expect(page.get_by_role("button", name="Connect my ChatGPT")).to_be_visible()
            assert not grants
            assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
            page.get_by_role("button", name="Manage connections").click()
            expect(page.get_by_label("Google refresh token")).to_have_count(0)
            page.get_by_label("Drive folder link or ID").fill("https://drive.google.com/drive/folders/demo-folder?usp=sharing")
            page.get_by_role("button", name="Connect Google Drive").click()
            expect(page.get_by_text("Google Drive connected.", exact=True)).to_be_visible()
            assert "code=" not in page.url
            page.get_by_role("button", name="Manage connections").click()
            page.get_by_role("button", name="Disconnect Google Drive").click()
            page.get_by_role("button", name="Confirm disconnect").click()
            expect(page.get_by_text("Google Drive disconnected.", exact=True)).to_be_visible()
            page.get_by_text("Advanced setup", exact=True).click()
            registration = page.get_by_role("combobox", name="Integration", exact=True)
            expect(registration).to_have_value("drive_app")
            registration.select_option("drive")
            page.get_by_label("Drive folder ID").fill("demo-folder")
            page.get_by_label("Google client ID").fill("demo-client")
            page.get_by_label("Google client secret").fill("demo-secret")
            page.get_by_label("Google refresh token").fill("demo-refresh")
            page.get_by_role("button", name="Save connection").click()
            expect(page.get_by_text("Connection saved securely.", exact=True)).to_be_visible()
            expect(page.get_by_label("Google refresh token")).to_have_value("")
            page.keyboard.press("Escape")
            page.get_by_role("button", name="Set up review group").click()
            page.get_by_label("Private WhatsApp invite").fill(invite)
            page.get_by_label("Only reviewers can access this group").check()
            page.get_by_role("button", name="Save review group").click()
            expect(page.get_by_role("button", name="Change review group")).to_be_visible()
            editor = page.get_by_label("Post to review", exact=True)
            editor.fill("❤️ Dinner for two! 🍲🍲\nOrders open: 2 January 2027\nFirst deliveries: 4 January 2027\nhttps://mothersden.fe3dr.com/\nFollow us! " + "Thank you! " * 30)
            page.get_by_role("button", name="Review my post", exact=True).click()
            short = page.get_by_label("Suggested post", exact=True)
            expect(short).to_be_visible()
            text = short.input_value()
            assert "Dinner for two" in text and "2 January 2027" in text and "4 January 2027" in text
            assert "🍲" not in text and "❤" not in text and len(text) <= 240
            assert text.count("https://mothersden.fe3dr.com/") == 1
            assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
            page.get_by_role("button", name="Make shorter", exact=True).click()
            assert len(short.input_value()) <= 160 and "4 January 2027" in short.input_value()
            page.get_by_role("button", name="Start over", exact=True).click()
            expect(editor).to_have_value("")
            existing_campaigns = list(campaigns)
            editor.fill("Promote dinner")
            page.get_by_label("AI model", exact=True).select_option("vertex-chat")
            page.get_by_role("button", name="AI rewrite", exact=True).click()
            expect(short).to_have_value("Dinner is ready")
            expect(page.get_by_role("button", name="Send to owners", exact=True)).to_be_disabled()
            page.get_by_label("Follow-up", exact=True).fill("Make it warmer")
            page.get_by_role("button", name="Refine with AI").click()
            expect(short).to_have_value("Come home to dinner")
            assert campaigns == existing_campaigns
            page.get_by_role("button", name="Start over", exact=True).click()
            page.get_by_role("button", name="New campaign").click()
            expect(page.get_by_label("Private draft photo")).to_be_visible()
            expect(page.get_by_role("button", name="Save approved photo to Drive")).to_have_count(0)
            page.get_by_label("Campaign brief").fill("Promote lunch")
            page.get_by_label("Post text").fill("Our lunch menu is ready.")
            page.get_by_role("button", name="Submit for review").click()
            expect(page.get_by_text("Our lunch menu is ready.", exact=True)).to_be_visible()
            expect(page.get_by_role("button", name="Queue for publishing")).to_have_count(0)
            assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
            page.get_by_role("button", name="Review in WhatsApp").click()
            preview = page.get_by_label("Review message").input_value()
            assert "Draft" in preview and "Our lunch menu is ready." in preview
            assert "Promote lunch" not in preview and invite not in preview
            expect(page.get_by_role("link", name="Open review group")).to_have_attribute("href", invite)
            page.keyboard.press("Escape")
            assert len(campaigns) == 2 and not campaigns[-1]["ready"]
            page.get_by_role("button", name="Find local leads").click()
            expect(page.get_by_text("Local Hub", exact=True)).to_be_visible()
            page.get_by_role("button", name="Create brief").click()
            expect(page.get_by_label("Campaign brief")).to_have_value(re.compile(".*Group meals.*"))
            page.goto("http://localhost:4173/admin/inventory")
            expect(page.get_by_label("Quantity")).to_have_count(0)
            page.get_by_label("What did you buy?").fill("Fuel")
            page.get_by_label("Total paid (AUD)").fill("12.50")
            page.get_by_role("combobox", name="Paid by").click()
            page.get_by_role("option", name="Anita").click()
            page.get_by_label("Split this expense").check()
            page.get_by_role("combobox", name="Add person").click()
            page.get_by_role("option", name="Maya Rao").click()
            expect(page.get_by_text("$6.25", exact=True)).to_have_count(2)
            page.get_by_role("button", name="Save expense").click()
            expect(page.get_by_text("Expense saved", exact=True)).to_be_visible()
        else:
            if width == 1280:
                page.get_by_role("link", name="Add delivery address").click()
                expect(page.get_by_label("Street address", exact=False)).to_be_visible()
                page.get_by_role("button", name="Save details").click()
                assert not address
                page.get_by_label("Phone number", exact=False).fill("0400000000")
                page.get_by_label("Street address", exact=False).fill("1 Test")
                page.get_by_role("option", name="1 Test Street, Richmond VIC 3121").click(timeout=5000)
                expect(page.get_by_label("Suburb", exact=False)).to_have_value("Richmond")
                expect(page.get_by_label("Postcode", exact=False)).to_have_value("3121")
                expect(page.get_by_text("$3.50 per delivery", exact=False)).to_be_visible()
                page.get_by_role("button", name="Save details").click()
                expect(page.get_by_text("Delivery details saved.")).to_be_visible()
                page.reload()
                expect(page.get_by_label("Street address", exact=False)).to_have_value("1 Test Street")
                page.goto("http://localhost:4173/")
                expect(page.get_by_role("link", name="Richmond 3121")).to_be_visible()
            community = page.get_by_role("region", name="Our community")
            expect(community).to_contain_text("1,234 customers")
            expect(community).to_contain_text("11 orders placed")
            search = page.get_by_role("searchbox", name="Search dishes")
            expect(page.get_by_role("article").first).to_contain_text("Fresh")
            expect(page.get_by_text("Photo credits:", exact=False)).to_have_count(0)
            expect(page.get_by_role("article").filter(has_text="Dal").locator("img")).to_have_attribute("src", "/media/md27-chapati-0-7d01819526.jpg")
            opener = page.get_by_role("button", name="View Dal details", exact=True)
            opener.click()
            gallery = page.get_by_role("dialog", name="Dal")
            expect(gallery).to_contain_text("Fresh")
            expect(gallery).to_contain_text("$7.00")
            gallery.get_by_role("button", name="Show photo 2").click()
            expect(gallery.get_by_role("img", name="Dal", exact=True)).to_have_attribute("src", "/media/second.webp")
            assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
            page.keyboard.press("Escape")
            expect(opener).to_be_focused()
            sheets = json.loads(Path("menu-assets/seed.json").read_text())["sheets"]
            assert {p.stem for p in Path("out/dishes").glob("*.webp")} == {
                asset for assets in sheets.values() for asset in assets
            }
            dates = page.get_by_role("tab")
            expect(dates).to_have_count(14)
            expect(dates.first).to_contain_text("29 Dec")
            expect(dates.last).to_contain_text("11 Jan")
            expect(dates.last).to_be_disabled()
            page.get_by_role("button", name="Thalis", exact=True).click()
            expect(page.get_by_role("article")).to_have_count(1)
            expect(page.get_by_role("article")).to_contain_text("Chicken Curry Thali")
            page.get_by_role("button", name="All dishes").click()
            search.fill("DAL")
            expect(page.get_by_role("article")).to_have_count(1)
            page.get_by_role("button", name="Add Dal").click()
            search.fill("missing")
            expect(page.get_by_text("No dishes match your search.")).to_be_visible()
            page.get_by_role("button", name="Clear search").click()
            expect(page.get_by_role("article")).to_have_count(2)
            page.get_by_role("tab", name="Today").press("ArrowRight")
            expect(page.get_by_role("tab", name="Tomorrow")).to_have_attribute("aria-selected", "true")
            expect(page.get_by_text("The kitchen is closed on this day.", exact=False)).to_be_visible()
            expect(page.get_by_role("button", name="Add Dal")).to_have_count(0)
            page.keyboard.press("ArrowLeft")
            expect(page.get_by_role("button", name="Fewer Dal")).to_be_visible()
            expect(page.get_by_role("link", name="Cart, 1 meal", exact=True)).to_be_visible()
            assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
            if width == 1280:
                expect(page.get_by_text("2 chicken pieces per serving")).to_be_visible()
                page.get_by_role("button", name="Large", exact=True).click()
                expect(page.get_by_text("5 chicken pieces per serving")).to_be_visible()
                page.get_by_role("button", name="Add Chicken Curry Thali (Large)").click()
                expect(page.get_by_role("link", name="Cart, 2 meals", exact=True)).to_be_visible()
                page.evaluate("localStorage.setItem('tiffin.cart', JSON.stringify({'2026-12-29': {Dal:1, 'chicken@large':1, 'chicken@medium':3}}))")
                page.goto("http://localhost:4173/checkout")
                expect(page.get_by_text("This option is no longer available.")).to_be_visible()
                expect(page.get_by_role("button", name="Place order")).to_have_count(0)
                page.get_by_role("button", name="Remove unavailable item").click()
                expect(page.get_by_role("link", name="Cart, 2 meals", exact=True)).to_be_visible()
                expect(page.get_by_text("5 chicken pieces per serving")).to_be_visible()
                page.get_by_label("Spice level").select_option("medium")
                expect(page.get_by_label("Allergies or dietary requirements", exact=False)).to_have_count(0)
                expect(page.get_by_label("Special requests")).to_have_count(0)
                expect(page.get_by_text("may contain gluten", exact=False)).to_be_visible()
                place = page.get_by_role("button", name="Place order", exact=False)
                place.click()
                page.wait_for_url("**/orders?placed=abc12345", timeout=5000)
                assert len(submitted) == 1 and submitted[0]["spice_level"] == "medium"
                assert "dietary" not in submitted[0] and "kitchen_notes" not in submitted[0]
            page.goto("http://localhost:4173/orders?placed=unknown")
            expect(page.get_by_text("Order #ABC12345 · Placed", exact=False)).to_be_visible()
            expect(page.get_by_text("Order received", exact=True)).to_have_count(0)
            page.goto("http://localhost:4173/orders?placed=abc12345")
            confirmation = page.get_by_role("status").filter(has_text="Order received")
            expect(confirmation).to_contain_text("$16.50")
            expect(confirmation).to_contain_text(user["email"])
            page.goto("http://localhost:4173/meal-updates")
            page.get_by_label("Weeknight dinners for two").check()
            page.get_by_role("button", name="Subscribe by email").click()
            page.get_by_role("button", name="Unsubscribe").click()
            expect(page.get_by_role("button", name="Subscribe by email")).to_be_visible()
            page.goto("http://localhost:4173/expenses")
            expect(page.get_by_role("combobox", name="Paid by")).to_have_count(0)
            page.get_by_label("What did you buy?").fill("Milk")
            page.get_by_label("Total paid (AUD)").fill("3.25")
            page.get_by_role("button", name="Submit expense").click()
            expect(page.get_by_text("pending", exact=True)).to_be_visible()
        trigger.press("Enter")
        panel = page.get_by_role("dialog", name="My account")
        expect(panel.get_by_text(user["email"])).to_be_visible()
        expect(panel.get_by_role("link", name="Settings" if staff else "My orders")).to_be_visible()
        assert panel.bounding_box()["x"] >= 0
        page.keyboard.press("Escape")
        expect(trigger).to_be_focused()
        trigger.click()
        page.evaluate("localStorage.setItem('tiffin.cart', JSON.stringify({privateFixture: 1}))")
        panel.get_by_role("button", name="Sign out").click()
        page.wait_for_url("**/login")
        assert logout == ["POST"]
        assert page.evaluate("localStorage.getItem('tiffin.cart')") in (None, "{}")
        if not staff and width in (320, 1280):
            code = "MD-1234-5678"
            context.grant_permissions(["clipboard-read", "clipboard-write"])
            page.route("**/api/v1/config", lambda r: r.fulfill(json=dict(
                today="2026-12-29", timezone="Australia/Melbourne", delivery_bands=[],
                loyalty=dict(enabled=True, points_per_dollar=5, point_value_cents=1,
                             tiers=[dict(name="Bronze", min_lifetime=0, multiplier_pct=100)]))))
            page.route("**/api/v1/rewards", lambda r: r.fulfill(json={"rewards": []}))
            page.route("**/api/v1/me/loyalty", lambda r: r.fulfill(json=dict(
                user_id="1", loyalty_id=code, balance=200, lifetime=0, tier="Bronze", point_value_cents=1,
                pending_referrals=2, completed_referrals=1, referral_points=200, referral_bonuses=[200, 250, 300], recent=[])))
            page.goto("http://localhost:4173/rewards")
            expect(page.get_by_text("2 pending · 1 rewarded · 200 pts earned")).to_be_visible()
            page.get_by_role("button", name="Copy invite link").click()
            expect(page.get_by_text("Invite link copied.")).to_be_visible()
            link = page.evaluate("navigator.clipboard.readText()")
            assert link == f"http://localhost:4173/login?ref={code}&next=%2Frewards"
            page.route("**/api/v1/me", lambda r: r.fulfill(status=401, json={"error": "Sign in"}))
            page.goto(link)
            expect(page.get_by_label("Referral code", exact=False)).to_have_value(code)
            expect(page.get_by_role("link", name="Continue with Google")).to_have_attribute(
                "href", f"/api/v1/auth/google?next=%2Frewards&ref={code}")
            assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
        print("Kitchen" if staff else "Customer", width, "passed")
        if staff and width == 1280:
            page.goto("http://localhost:4173/admin/items")
            expect(page.get_by_alt_text("Aloo Gobi Thali")).to_have_attribute("src", "/media/md27-gobi.jpg")
            expect(page.get_by_text("Photo credits:", exact=False)).to_have_count(0)
            page.get_by_role("button", name="Thalis", exact=True).click()
            expect(page.get_by_role("link", name="Recipe", exact=True)).to_have_count(1)
            page.get_by_role("button", name="All", exact=True).click()
            page.get_by_role("searchbox", name="Search items").fill("150 g")
            page.get_by_role("link", name="Recipe", exact=True).click()
            page.wait_for_url("**/admin/recipes?item=1")
            expect(page.get_by_role("heading", name="Recipes", exact=True)).to_be_visible()
            expect(page.get_by_role("heading", name="Aloo Gobi · 150 g")).to_be_visible()
            page.goto("http://localhost:4173/admin/menu")
            page.get_by_role("checkbox", name="Select Tuesday").first.check()
            expect(page.get_by_role("checkbox", name="Aloo Gobi Thali")).to_be_checked()
            page.get_by_role("button", name="Next week").click()
            expect(page.get_by_role("checkbox", name="Select Tuesday").first).not_to_be_checked()
            page.get_by_role("button", name="Previous week").click()
            expect(page.get_by_role("checkbox", name="Select Tuesday").first).to_be_checked()
            page.get_by_role("checkbox", name="Select Wednesday").check()
            page.get_by_role("button", name="Review changes").click()
            expect(page.get_by_role("dialog").get_by_text("New menu")).to_be_visible()
            page.get_by_role("dialog").get_by_role("button", name="Back").click()
            assert len(published) == 1
            page.get_by_role("searchbox", name="Find dishes").fill("150 g")
            expect(page.get_by_role("checkbox", name="Aloo Gobi · 150 g")).to_be_visible()
            page.get_by_role("button", name="Reset", exact=True).click()
            page.get_by_role("button", name="Remove day").click()
            page.get_by_role("dialog").get_by_role("button", name="Remove day").click()
            expect(page.get_by_role("button", name="Remove day")).to_have_count(0)
            assert not published
            catalogue[0]["sizes"] = [dict(size="small", price_cents=1200, components=[
                dict(item_id="main", name="Aloo Gobi · 200 ml", qty=1),
                dict(item_id="bread", name="Chapati", qty=2)])]
            page.get_by_text("Catalogue setup", exact=True).click()
            page.get_by_role("button", name="Add missing dishes").click()
            expect(page.get_by_text("Import complete", exact=False)).to_be_visible(timeout=20000)
            for curry in ("Rajma", "Cholle Ki Sabji", "Paneer Lababdar"):
                plate = next(i for i in catalogue if i["name"] == curry + " Thali")
                main = next(i for i in catalogue if i["name"] == curry + " · 200 ml")
                assert not main["active"] and plate["active"] and plate["photos"]
                assert plate["sizes"][0]["components"] == [
                    dict(item_id=main["id"], qty=1), dict(item_id="bread", qty=2)]
            plate.update(price_cents=1850, description="Edited", active=False, photos=["custom.jpg"])
            before = repr(catalogue)
            page.get_by_role("button", name="Add missing dishes").click()
            expect(page.get_by_text("Import complete. 0 sets added.", exact=True)).to_be_visible()
            assert repr(catalogue) == before
            rajma = next(i for i in catalogue if i["name"] == "Rajma · 200 ml")
            source = next(i for i in catalogue if i["name"] == "Rajma · 150 g")
            source.update(photos=["edited.webp"], photo_key="edited.webp")
            page.goto("http://localhost:4173/admin/items")
            expect(page.get_by_role("heading", name=rajma["name"])).to_have_count(0)
            page.get_by_role("button", name="Fill missing photos", exact=False).click()
            expect(page.get_by_text("Empty galleries filled", exact=False)).to_be_visible()
            assert rajma["photos"] == ["edited.webp"] and not rajma["active"]
            assert plate["photos"] == ["custom.jpg"]
            page.reload()
            page.get_by_role("button", name="Hidden", exact=True).click()
            expect(page.get_by_alt_text(rajma["name"], exact=True)).to_have_attribute("src", "/media/edited.webp")
            page.get_by_role("button", name="Available", exact=True).click()
            page.get_by_role("group", name=source["name"], exact=True).get_by_role("button", name="Photos (1)").click()
            page.get_by_role("button", name="Sync portion photos").click()
            expect(page.get_by_text("Portion photos saved.", exact=True)).to_be_visible()
            assert all(i["photos"] == source["photos"] for i in catalogue if i["name"].startswith("Rajma · "))
            page.goto("http://localhost:4173/admin/items")
            page.get_by_role("button", name="Edit", exact=True).first.click()
            page.get_by_label("Name", exact=True).fill("Gobi lunch")
            page.get_by_role("button", name="Save changes").click()
            expect(page.get_by_role("heading", name="Gobi lunch")).to_be_visible()
            assert catalogue[0]["description"] == "Fresh · Photo credits: /media/md27-credits.txt"
            page.get_by_role("button", name="Delete", exact=True).first.click()
            page.get_by_role("button", name="Delete item").click()
            expect(page.get_by_role("heading", name="Gobi lunch")).to_have_count(0)
        if staff and width == 320:
            page.goto("http://localhost:4173/admin/recipes")
            page.get_by_role("button", name="Create recipe").click()
            page.get_by_label("Servings").fill("8")
            page.get_by_label("Ingredients").fill("1 kg cauliflower")
            page.get_by_label("Method").fill("Roast for 20 minutes")
            page.get_by_role("button", name="Save recipe").click()
            expect(page.get_by_text("Roast for 20 minutes")).to_be_visible()
            page.get_by_role("button", name="Edit recipe").click()
            page.get_by_label("Method").fill("Steam for 10 minutes")
            page.get_by_role("button", name="Cancel", exact=True).click()
            page.get_by_role("button", name="Keep editing").click()
            expect(page.get_by_label("Method")).to_have_value("Steam for 10 minutes")
            page.get_by_role("button", name="Cancel", exact=True).click()
            page.get_by_role("button", name="Discard changes").click()
            user.update(is_admin=False, is_chef=True)
            page.goto("http://localhost:4173/admin/recipes")
            expect(page.get_by_text("Roast for 20 minutes")).to_be_visible()
            expect(page.get_by_role("button", name="Edit recipe")).to_have_count(0)
            assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
            page.goto("http://localhost:4173/admin/queue")
            toggle.click()
            expect(nav.get_by_role("link")).to_have_text(["Kitchen", "Recipes", "Portion sizes", "Reviews", "My expenses"])
            nav.get_by_role("link", name="Portion sizes").click()
            page.get_by_label("Small pieces").fill("3")
            page.get_by_label("Small amount (ml)").fill("275")
            page.get_by_role("button", name="Save portions").click()
            expect(page.get_by_text("Portions saved.", exact=False)).to_be_visible()
            assert portions[0]["pieces"] == 3 and portions[0]["amount"] == 275
            assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
            user.update(is_chef=False, is_driver=True)
            page.goto("http://localhost:4173/admin/deliveries")
            toggle.click()
            expect(nav.get_by_role("link")).to_have_text(["Deliveries"])


with sync_playwright() as playwright:
    chrome = playwright.chromium.launch(channel="chrome")
    for vendor in (False, True):
        for size, photo in [(1280, PHOTO), (320, PHOTO + "-broken"), (768, None)]:
            check(chrome, vendor, size, photo)
    chrome.close()
