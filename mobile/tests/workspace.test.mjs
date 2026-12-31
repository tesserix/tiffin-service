import test from "node:test";
import assert from "node:assert/strict";
import { toolsFor, capacityUpdate, cents } from "../src/lib/workspace.ts";

test("only owners get business and scheduling tools", () => {
  for (const user of [null, {}, {is_driver:true}, {is_chef:true}]) {
    for (const area of ["Menu", "Capacity", "Customers", "Finance", "Team"]) {
      assert.equal(toolsFor(user).includes(area), false);
      assert.equal(toolsFor({is_admin:true}).includes(area), true);
    }
  }
  assert.deepEqual(toolsFor(null), []);
  assert.deepEqual(toolsFor({}), []);
  assert.deepEqual(toolsFor({is_driver:true}), ["Deliveries"]);
  assert.deepEqual(toolsFor({is_driver:true,is_chef:true}).slice(0,2), ["Kitchen","Deliveries"]);
  assert.ok(toolsFor({is_chef:true}).includes("Recipes"));
});

test("empty capacity restores the default and invalid limits cannot be sent", () => {
  assert.deepEqual(capacityUpdate("", true, "Holiday"), {closed:true,note:"Holiday",max_meals:null});
  assert.equal(capacityUpdate("12",false,"").max_meals, 12);
  for (const bad of ["-1","1.2","NaN","2e3"]) assert.throws(() => capacityUpdate(bad,false,""));
});

test("entering dollars preserves cents and rejects invalid prices", () => {
  assert.equal(cents("12.30"), 1230);
  assert.equal(cents("1.1"), 110);
  for (const value of ["", "-1", "1.235","Infinity"]) assert.throws(() => cents(value));
});
