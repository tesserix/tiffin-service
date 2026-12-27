"""Verify public Google sign-in in fresh Chrome sessions without credentials."""
import os
import re
from urllib.parse import urlsplit, parse_qs

from playwright.sync_api import sync_playwright, TimeoutError as PlaywrightTimeout


def check_mobile(browser):
    with browser.new_context(viewport={"width": 375, "height": 812}, is_mobile=True, has_touch=True) as context:
        page = context.new_page()
        page.goto("https://mothersden.fe3dr.com/")
        page.get_by_role("link", name="Sign in", exact=True).wait_for()
        page.get_by_role("article").first.or_(page.get_by_text("The menu for the coming days is being planned.", exact=False)).first.wait_for()
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
        assert not page.get_by_text("Photo credits:", exact=False).count()
        add = page.get_by_role("article").get_by_role("button", name=re.compile("^Add "))
        if add.count():
            add.first.tap()
            page.get_by_role("link", name="Cart, 1 meal", exact=True).wait_for()
            page.goto("https://mothersden.fe3dr.com/checkout")
            page.get_by_role("heading", name="Sign in to place your order").wait_for()
            assert not page.get_by_role("button", name=re.compile("^Place order")).count()
            assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
            print("Mobile guest cart requires sign-in", flush=True)
        page.goto("https://admin-mothersden.fe3dr.com/admin/queue")
        page.get_by_role("link", name="Sign in", exact=True).wait_for()
        assert not page.get_by_role("navigation", name="Workspace").count()
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
        print("Mobile storefront and protected staff entry passed", flush=True)


def check(browser, host, switch=False):
    with browser.new_context(locale="en-US") as context:
        page = context.new_page()
        google_requests = []

        def observe(request):
            target = urlsplit(request.url)
            if target.hostname == "accounts.google.com" and request.is_navigation_request():
                google_requests.append(parse_qs(target.query))

        page.on("request", observe)
        page.goto(f"https://{host}/login" + ("?error=access" if switch else ""))
        if switch:
            page.get_by_role("button", name="Use a different Google account").click()
        else:
            page.get_by_role("link", name="Continue with Google").click()
        page.wait_for_url("https://accounts.google.com/**", timeout=30000)
        if not google_requests:
            raise RuntimeError("Missing Google navigation")
        prompt = "select_account" in google_requests[0].get("prompt", [])
        print(host, "reached Google", "account picker requested:", prompt, flush=True)
        try:
            page.locator('input[name="identifier"]:visible, input[type="email"]:visible, [data-identifier]:visible').or_(page.get_by_text("Email or phone", exact=True)).first.wait_for(timeout=15000)
        except PlaywrightTimeout:
            text = page.locator("body").inner_text().lower()
            clues = ["access blocked", "redirect_uri_mismatch", "couldn’t sign you in",
                     "browser or app may not be secure", "choose an account", "email or phone",
                     "this app", "error 400", "error 403", "unusual traffic", "captcha",
                     "sign in with google", "sign in", "invalid_request", "try again"]
            print(host, "Google screen markers:", [c for c in clues if c in text],
                  "path category:", urlsplit(page.url).path.split("/")[1][:16], flush=True)
            return False
        print(host, "visible Google sign-in or account selection", flush=True)
        return prompt or os.environ.get("GITHUB_EVENT_NAME") == "pull_request"


if __name__ == "__main__":
    with sync_playwright() as p:
        browser = p.chromium.launch(channel="chrome", headless=False,
                                    args=["--disable-dev-shm-usage"])
        try:
            check_mobile(browser)
            results = [check(browser, portal) for portal in
                       ["mothersden.fe3dr.com", "admin-mothersden.fe3dr.com"]]
            if os.environ.get("GITHUB_EVENT_NAME") == "workflow_dispatch":
                results.append(check(browser, "admin-mothersden.fe3dr.com", switch=True))
            if not all(results):
                raise SystemExit(1)
        finally:
            browser.close()
