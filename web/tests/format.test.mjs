import { availableItem } from "../lib/dishes.ts";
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

test("checkout accepts only published dishes and current serving sizes on open days", () => {
  const rice = { id: "rice", sizes: [] };
  const plate = { id: "plate", sizes: [{size: "large"}] };
  const day = { open: true, items: [rice, plate] };
  assert.equal(availableItem(day, "rice"), rice);
  assert.equal(availableItem(day, "plate", "large"), plate);
  assert.equal(availableItem(day, "plate"), undefined);
  assert.equal(availableItem(day, "plate", "small"), undefined);
  assert.equal(availableItem(day, "rice", "large"), undefined);
  assert.equal(availableItem(day, "removed"), undefined);
  assert.equal(availableItem({...day, open: false}, "rice"), undefined);
  assert.equal(availableItem(undefined, "rice"), undefined);
});
