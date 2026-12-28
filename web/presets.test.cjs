const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

const context = vm.createContext({
  tr: zh => zh,
  isEn: () => false,
  $: () => null
});
vm.runInContext(fs.readFileSync(path.join(__dirname, "presets.js"), "utf8"), context);

test("summarizePresetSelection aggregates selected counts and bytes per group", () => {
  const report = {
    totalCount: 3,
    groups: [
      {
        key: "installers",
        items: [
          {id: "a", bytes: 100},
          {id: "b", bytes: 250}
        ]
      },
      {
        key: "archives",
        items: [
          {id: "c", bytes: 500}
        ]
      }
    ]
  };
  const all = JSON.parse(JSON.stringify(context.summarizePresetSelection(report, new Set(["a", "b", "c"]))));
  assert.equal(all.count, 3);
  assert.equal(all.bytes, 850);
  assert.deepEqual(all.byGroup.installers, {count: 2, bytes: 350, total: 2});
  assert.deepEqual(all.byGroup.archives, {count: 1, bytes: 500, total: 1});

  const partial = JSON.parse(JSON.stringify(context.summarizePresetSelection(report, new Set(["b"]))));
  assert.equal(partial.count, 1);
  assert.equal(partial.bytes, 250);
  assert.deepEqual(partial.byGroup.installers, {count: 1, bytes: 250, total: 2});
  assert.deepEqual(partial.byGroup.archives, {count: 0, bytes: 0, total: 1});
});
