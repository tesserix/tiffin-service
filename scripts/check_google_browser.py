"""Visit both live sign-in pages in fresh Chromium contexts, without credentials."""
from urllib.parse import urlsplit, parse_qs

from playwright.sync_api import sync_playwright


def check(browser, host):
    with browser.new_context() as context:
        page = context.new_page()
        google_requests = []

        def observe(request):
            target = urlsplit(request.url)
            if target.hostname == "accounts.google.com" and request.is_navigation_request():
                google_requests.append(parse_qs(target.query))

        page.on("request", observe)
        page.goto(f"https://{host}/login")
        page.get_by_role("link", name="Continue with Google").click()
        page.wait_for_url("https://accounts.google.com/**", timeout=30000)
        if not google_requests:
            raise RuntimeError("Missing Google navigation")
        print(host, "reached Google", "account picker requested:",
              "select_account" in google_requests[0].get("prompt", []))
        page.locator('input[type="email"]:visible, [data-identifier]:visible').first.wait_for(timeout=15000)
        print(host, "visible Google sign-in or account selection")


if __name__ == "__main__":
    with sync_playwright() as p:
        browser = p.chromium.launch(channel="chrome", headless=True)
        try:
            for portal in ["mothersden.fe3dr.com", "admin-mothersden.fe3dr.com"]:
                check(browser, portal)
        finally:
            browser.close()
