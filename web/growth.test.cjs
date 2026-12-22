const {test} = require("node:test");
const assert = require("node:assert/strict");
const vm = require("node:vm");
const fs = require("node:fs");
const context = vm.createContext({$: () => ({})});
vm.runInContext(fs.readFileSync(__dirname + "/growth.js", "utf8"), context);
const changes = [
  {state:"up",delta:10}, {state:"same",delta:0}, {state:"missing",delta:-20},
  {state:"new",delta:0}, {state:"down",delta:-5}, {state:"new",delta:30}
];
test("sort by magnitude without mutating the report and retain new empty directories", () => {
  const selected = context.growthRows(changes,"changes");
  assert.deepEqual(selected.map(e=>e.delta),[30,-20,10,-5,0]);
  assert.equal(selected.at(-1).state,"new");
  assert.equal(changes[0].delta,10);
  assert.equal(context.growthRows(changes,"all").length,6);
});
test("filter by signed size including missing and new paths", () => {
  assert.deepEqual(context.growthRows(changes,"up").map(e=>e.delta),[30,10]);
  assert.deepEqual(context.growthRows(changes,"down").map(e=>e.delta),[-20,-5]);
  assert.deepEqual(context.growthRows([],"changes"),[]);
});
