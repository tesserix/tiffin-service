import test from "node:test";
import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { expo: config } = require("../app.json");

for (const variant of ["admin", "customer"]) {
  test(`${variant} APK has a separate test identity and registered Cognito scheme`, () => {
    process.env.EXPO_PUBLIC_PORTAL = variant;
    const app = require("../app.config.js")({ config });
    assert.equal(app.android.package, `app.tesserix.tiffin.${variant}.test`);
    assert.equal(app.name, variant === "admin" ? "Mother’s Den Admin" : "Mother’s Den");
    assert.deepEqual(app.scheme, ["app.tesserix.tiffin"]);
  });
}
