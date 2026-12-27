import test from "node:test";
import assert from "node:assert/strict";
import { cutoffPhrase, pointsValue, priceFor } from "../lib/format.ts";

test("reward values preserve Australian cents", () => {
  assert.equal(pointsValue(250, 1), "$2.50");
  assert.equal(pointsValue(125, 2), "$2.50");
});

test("a meal size overrides the base price only for that size", () => {
  const item = { price_cents: 1500, sizes: [{ size: "large", price_cents: 1900 }] };
  assert.equal(priceFor(item, "large"), 1900);
  assert.equal(priceFor(item), 1500);
});

test("order cutoffs follow Melbourne time across New Year", () => {
  const cutoff = cutoffPhrase("2026-12-31T22:00:00Z", "Australia/Melbourne", "2026-12-31");
  assert.match(cutoff, /tomorrow$/);
});
