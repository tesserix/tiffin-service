import test from "node:test";
import assert from "node:assert/strict";
import { staffAreas, workActions, callbackCode, parseItem, matchesDish } from "../src/lib/portal.ts";

test("staff tools require explicit capabilities", () => {
  assert.deepEqual(staffAreas(null), []);
  assert.deepEqual(staffAreas({}), []);
  assert.deepEqual(staffAreas({is_chef:true}), ["Kitchen"]);
  assert.deepEqual(staffAreas({is_driver:true}), ["Deliveries"]);
  assert.deepEqual(staffAreas({is_admin:true}), ["Kitchen","Deliveries"]);
});
test("a chef can finish only their own active work", () => {
  const event = {action:"claim", actor:"a"};
  assert.deepEqual(workActions("accepted", undefined, "a"), ["claim"]);
  assert.deepEqual(workActions("preparing", event, "a"), ["release","finish"]);
  assert.deepEqual(workActions("preparing", event, "b"), []);
  assert.deepEqual(workActions("delivered", event, "a"), []);
});
test("only accept the current sign-in callback", () => {
  assert.equal(callbackCode("app.tesserix.tiffin://callback?code=ok&state=s","s"), "ok");
  for (const url of ["https://callback?code=x&state=s","app.tesserix.tiffin://callback?code=x&state=t","app.tesserix.tiffin://callback?error=denied&state=s"]) {
    assert.throws(() => callbackCode(url,"s"));
  }
});
test("menu search and quote preserve selected size", () => {
  assert.equal(matchesDish({name:"Dal",description:"Yellow lentil"}," LENTIL "),true);
  assert.equal(matchesDish({name:"Rice"},"dal"),false);
  assert.deepEqual(parseItem("dal@large"), {item_id:"dal",size:"large"});
  assert.deepEqual(parseItem("rice"), {item_id:"rice"});
});
