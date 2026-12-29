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

test("recent caches are visible only in developer presets and never trigger cleanup", () => {
  const source = fs.readFileSync(path.join(__dirname, "app.js"), "utf8");
  const nodes = {};
  let target;
  const sandbox = vm.createContext({
    $: id => nodes[id] ||= {}, tr: zh => zh, format: n => n + " B",
    busy: false, mac: true, switchView: view => { target = view; }
  });
  vm.runInContext(source.slice(source.indexOf("function renderRecentCaches("), source.indexOf("function renderCheckup(")), sandbox);
  const recent = [{kind:"go", name:"Go", bytes:500}, {kind:"pip", name:"pip", bytes:25}];
  sandbox.renderRecentCaches([{key:"safe", recentCaches: recent}]);
  assert.equal(nodes.recentCaches.hidden, false);
  assert.match(nodes.recentCacheTitle.textContent, /525 B/);
  assert.match(nodes.recentCacheDetail.textContent, /Go 500 B/);
  assert.equal(target, undefined);
  nodes.recentCaches.onclick();
  assert.equal(target, "cleanup");
  sandbox.mac = false;
  sandbox.renderRecentCaches([{key:"safe", recentCaches: recent}]);
  nodes.recentCaches.onclick();
  assert.equal(target, "safe");
  sandbox.renderRecentCaches([{key:"docker"}]);
  assert.equal(nodes.recentCaches.hidden, true);
  assert.equal(nodes.recentCaches.onclick, null);
});

test("checkup grades separate protected bytes from reviewable totals", () => {
  const source = fs.readFileSync(path.join(__dirname, "app.js"), "utf8");
  const ctx = vm.createContext({tr: zh => zh});
  vm.runInContext(source.slice(source.indexOf("function gradeLabel("),source.indexOf("function renderGrades(")),ctx);
  const cats = [{recommendedBytes:22,reviewBytes:8,keepBytes:150},{reviewBytes:5},{keepBytes:17}];
  assert.equal(ctx.gradeBytes(cats, "recommended"),22);
  assert.equal(ctx.gradeBytes(cats, "review"),13);
  assert.equal(ctx.gradeBytes(cats, "keep"),167);
  assert.equal(ctx.gradeLabel("keep"),"建议保留");
});
