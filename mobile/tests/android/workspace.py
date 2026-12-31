"""Exercise the installed admin application using Android's accessibility tree."""
import os
import re
import subprocess
import sys
import time
import xml.etree.ElementTree as ET


def shell(*args: str) -> str:
    return subprocess.check_output(["adb", "shell", *args], text=True, timeout=20)


def screen() -> dict[str, tuple[int, int]]:
    output = shell("uiautomator dump /sdcard/ui.xml >/dev/null && cat /sdcard/ui.xml")
    if "<hierarchy" not in output:
        return {}
    result = {}
    for node in ET.fromstring(output).iter("node"):
        left, top, right, bottom = map(int, re.findall(r"-?\d+", node.attrib["bounds"]))
        if right <= left or bottom <= top:
            continue
        for field in ["text", "content-desc"]:
            label = node.attrib.get(field, "").strip()
            if label:
                result[label] = ((left + right) // 2, (top + bottom) // 2)
    return result


def find(label: str, *, scroll: bool = False) -> tuple[int, int]:
    deadline = time.monotonic() + 45
    attempts = 0
    while time.monotonic() < deadline:
        nodes = screen()
        if label in nodes:
            print("Found", label, flush=True)
            return nodes[label]
        for text, center in nodes.items():
            if " ".join(label.casefold().split()) in " ".join(text.casefold().split()):
                print("Found", label, flush=True)
                return center
        attempts += 1
        if scroll and attempts in (2, 3, 4):
            shell("input swipe 540 1660 540 880 400")
        if scroll and attempts in (5, 6, 7):
            shell("input swipe 540 800 540 1720 400")
    raise AssertionError(f"Missing {label!r}. Visible labels: {list(nodes)[:35]}")


def tap(label: str, *, scroll: bool = False) -> None:
    x, y = find(label, scroll=scroll)
    shell("input", "tap", str(x), str(y))


def sign_out() -> None:
    tap("Account")
    tap("Sign out")
    find("Continue with Google")


def owner() -> None:
    tap("Continue with Google")
    find("Owner dashboard")
    find("5 orders")
    for tool, evidence in [
        ("Kitchen", "Accept order"), ("Deliveries", "Pick up delivery"),
        ("Manual order", "Select customer"), ("Customers", "Add order"),
        ("Messages", "Need help"), ("Menu", "1 dishes selected"),
        ("Dishes", "Find a dish"), ("Capacity", "3 booked"),
        ("Recipes", "Dal recipe"), ("Portions", "Basmati"),
        ("Finance", "$42.50 sales"), ("Inventory", "$37.50 profit"),
        ("Reviews", "Lovely food"), ("Loyalty", "Find member"),
        ("Marketing", "Summer specials"), ("Team", "Add team member"),
        ("Settings", "Pause all new orders"),
    ]:
        tap(tool + "  ›", scroll=True)
        find(evidence)
        if tool == "Kitchen":
            tap("Accept order")
            find("Claim item")
        if tool == "Menu":
            tap("Yellow dal")
            tap("Clear menu")
            tap("Confirm")
            tap("OK")
            find("0 dishes selected")
        shell("input keyevent BACK")
        find("Home")
    sign_out()


def roles() -> None:
    owner()
    for title, tool, evidence in [
        ("Kitchen workspace", "Kitchen", "Claim item"),
        ("Delivery workspace", "Deliveries", "Pick up delivery"),
    ]:
        tap("Continue with Google")
        find(title)
        if any("Team  ›" in text or "Finance  ›" in text for text in screen()):
            raise AssertionError("Owner controls visible to staff")
        tap(tool + "  ›")
        find(evidence)
        shell("input keyevent BACK")
        sign_out()
    tap("Continue with Google")
    find("no kitchen or delivery access")
    tap("Sign out")
    find("Continue with Google")


shell("am", "start", "-W", "-n", os.environ["APP"] + "/.MainActivity")
find("Continue with Google")
if sys.argv[1] == "roles":
    roles()
