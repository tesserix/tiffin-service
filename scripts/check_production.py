"""Public TLS, static routing, authorization boundaries and Cognito redirect checks."""

import http.client
import json
import os
from urllib.parse import parse_qs, urlsplit


def request(host, path, expected, headers=None, method="GET"):
    conn = http.client.HTTPSConnection(host, timeout=30)
    try:
        conn.request(method, path, headers=headers or {})
        response = conn.getresponse()
        body = response.read()
        label = f"{host}{path.partition('?')[0]}"
        if response.status not in expected:
            raise RuntimeError(f"{label} returned {response.status}, expected {expected}")
        print(label, response.status, flush=True)
        return response.headers, body
    finally:
        conn.close()


def check(host, vendor):
    if vendor:
        headers, _ = request(host, "/", [302])
        assert headers["location"] == "/admin"
    else:
        request(host, "/admin", [404])
    for path in ["/login", "/admin" if vendor else "/", "/admin/settings" if vendor else "/checkout"]:
        headers, body = request(host, path, [200])
        assert "text/html" in headers["content-type"] and b"/_next/" in body
    headers, body = request(host, "/api/v1/config", [200])
    config = json.loads(body)
    assert config["currency"] == "AUD" and config["stripe_enabled"] is False
    request(host, "/api/v1/me", [401], {"X-Mothersden": "1"})
    request(host, "/api/v1/admin/stripe", [401 if vendor else 403], {"X-Mothersden": "1"})
    headers, _ = request(host, "/api/v1/auth/google", [302])
    cookie = headers["set-cookie"].lower()
    assert all(part in cookie for part in ("__host-md-flow=", "secure", "httponly", "samesite=lax"))
    assert "domain=" not in cookie
    target = urlsplit(headers["location"])
    assert target.scheme == "https" and target.netloc == "login.fe3dr.com"
    assert target.path == "/oauth2/authorize"
    query = parse_qs(target.query)
    assert query["redirect_uri"] == ["https://" + host + "/api/v1/auth/callback"]
    assert query["code_challenge_method"] == ["S256"]
    dedicated = query["identity_provider"] == ["MothersDenGoogle"]
    if os.environ.get("GITHUB_EVENT_NAME") == "workflow_dispatch":
        assert dedicated, "Production must request the dedicated provider"
    assert dedicated or query["identity_provider"] == ["Google"]
    headers, _ = request(target.netloc, target.path + "?" + target.query, [302, 303])
    provider = urlsplit(headers["location"])
    if dedicated:
        assert provider.scheme == "https" and provider.netloc == "mothersden.fe3dr.com"
        assert provider.path == "/api/v1/auth/choose"
        headers, _ = request(provider.netloc, provider.path + "?" + provider.query, [302])
        provider = urlsplit(headers["location"])
        google = parse_qs(provider.query)
        assert google["prompt"] == ["select_account"]
        assert google["redirect_uri"] == ["https://login.fe3dr.com/oauth2/idpresponse"]
    assert provider.scheme == "https" and provider.netloc == "accounts.google.com"
    print("Google account selector requested:", "select_account" in parse_qs(provider.query).get("prompt", []))


def check_release():
    host = "mothersden.fe3dr.com"
    admin = "admin-mothersden.fe3dr.com"
    for portal in (host, admin):
        headers, body = request(portal, "/brand/mothers-den.webp", [200])
        assert body.startswith(b"RIFF") and body[8:12] == b"WEBP"
        headers, _ = request(portal, "/api/v1/admin/recipes", [401 if portal == admin else 403],
                             {"X-Mothersden": "1"})
        assert "no-store" in headers["cache-control"]
    request(host, "/admin/recipes", [404])
    for path in ("/admin/recipes", "/admin/menu", "/admin/items"):
        headers, body = request(admin, path, [200])
        assert "text/html" in headers["content-type"] and b"/_next/" in body
    headers, body = request(host, "/address", [200])
    assert "text/html" in headers["content-type"] and b"/_next/" in body
    for path, ttl in [("menu", 3), ("config", 5), ("rewards", 5)]:
        for _ in range(3):
            headers, body = request(host, "/api/v1/" + path, [200])
            assert "s-maxage=" + str(ttl) in headers["cache-control"]
            assert "set-cookie" not in headers
            json.loads(body)
            if headers.get("x-cache") == "Hit from cloudfront":
                break
        else:
            raise RuntimeError(f"No CloudFront hit for {path}")
        print(path, headers.get("x-cache", "unknown cache status"))
    headers, body = request(host, "/api/v1/auth/mobile/start", [200],
                            {"X-Mothersden": "1", "Origin": "https://" + host}, method="POST")
    assert "no-store" in headers["cache-control"]
    flow = json.loads(body)
    target = urlsplit(flow["url"])
    assert target.scheme == "https" and target.netloc == "login.fe3dr.com"
    query = parse_qs(target.query)
    assert query["redirect_uri"] == ["app.tesserix.tiffin://callback"]
    assert query["identity_provider"] == ["MothersDenGoogle"]
    assert query["code_challenge_method"] == ["S256"]
    assert query["state"] == [flow["state"]] and len(flow["verifier"]) >= 43


if __name__ == "__main__":
    check("mothersden.fe3dr.com", False)
    check("admin-mothersden.fe3dr.com", True)
    if os.environ.get("GITHUB_EVENT_NAME") == "workflow_dispatch":
        check_release()
