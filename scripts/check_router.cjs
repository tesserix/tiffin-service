const assert = require("node:assert/strict");
const handler = require("node:vm").runInNewContext(require("node:fs").readFileSync(0, "utf8") + "\nhandler");
const admin = "admin-mothersden.fe3dr.com";
const shop = "mothersden.fe3dr.com";
const root = "/api/v1/marketing/";
function request(host, uri, method, headers = {}) {
  return handler({ request: { uri, method, headers: { host: { value: host }, ...headers } } });
}
assert.equal(request(shop, root + "register", "POST").statusCode, 404);
assert.equal(request(admin, root + "unknown", "POST").statusCode, 404);
assert.equal(request(admin, root + "token", "GET").statusCode, 405);
assert.equal(request(admin, root + "mcp", "POST", {"content-length": {value: "16385"}}).statusCode, 413);
assert.equal(request(admin, root + "mcp", "POST", {origin: {value: "https://other.test"}}).statusCode, 403);
assert.equal(request(admin, root + "mcp", "POST").uri, root + "mcp");
assert.equal(request(admin, root + "authorize", "GET").uri, root + "authorize");
assert.equal(request(shop, "/api/v1/orders", "POST").uri, "/api/v1/orders");
assert.equal(request(admin, "/api/v1/admin/marketing/security", "POST").uri, "/api/v1/admin/marketing/security");
