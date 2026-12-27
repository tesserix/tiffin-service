"""Public TLS, static routing, authorization boundaries and Cognito redirect checks."""

import http.client
import json
import os
from urllib.parse import parse_qs, urlsplit


def request(host, path, expected, headers=None):
    conn = http.client.HTTPSConnection(host, timeout=30)
    try:
        conn.request("GET", path, headers=headers or {})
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


if __name__ == "__main__":
    check("mothersden.fe3dr.com", False)
    check("admin-mothersden.fe3dr.com", True)
