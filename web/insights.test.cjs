const {test} = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");

function setup() {
  const nodes = new Map();
  const node = () => ({
    children: [],
    dataset: {},
    setAttribute(k,v) { this[k] = v; },
    replaceChildren(...items) { this.children = items; },
    append(...items) { this.children.push(...items); },
    querySelectorAll() { return []; },
    focus() {}
  });
  const $ = id => {
    if (!nodes.has(id)) nodes.set(id, {...node(), id});
    return nodes.get(id);
  };
  const groups = [];
  const html = fs.readFileSync(__dirname + "/index.html","utf8").split('id="insightCatalog"')[1].split('id="insightModes"')[0];
  for (const part of html.split('<div role="group"').slice(1)) {
    const buttons = Array.from(part.matchAll(/<button id="(\w+)"[^>]*>([^<]+)<\/button>/g), match => $(match[1]));
    const group = {getAttribute: () => part.match(/aria-labelledby="(\w+)"/)[1], querySelectorAll: () => buttons.filter(b=>!b.hidden)};
    for (const b of buttons) Object.assign(b,{parentElement:group,textContent:b.id});
    groups.push(buttons);
  }
  $("insightCatalog").querySelectorAll = () => groups.flat();
  const opened = [];
  const context = vm.createContext({
    $, busy:false, view:"insights", mac:true, separator:"/", document:{addEventListener(){}},
    element: (tag,cls,text) => ({...node(), tag, className:cls, textContent:text}),
    format: b => b + " B",
    shorten: p => p,
    dateTime: () => "2026-12-28",
    localizeReason: r => r,
    revealButton: () => node(),
    quickLookButton: () => node(),
    attachQuickLook(){},
    placeholder(){},
    initSpaceChart(){}, start:async()=>{}, call:async()=>{}, showError(){}, displayRules(){}
  });
  vm.runInContext(fs.readFileSync(__dirname + "/insights.js","utf8"),context);
  context.openInsight = mode => opened.push(mode);
  return {$,groups,context,opened};
}

test("all modes remain reachable and only the active group appears in the strip", () => {
  const {$,groups,context} = setup();
  const ids = groups.flat().map(b=>b.id);
  assert.equal(groups.length,4);
  assert.equal(ids.length,13);
  assert.equal(new Set(ids).size,13);
  for (const id of ids) {
    vm.runInContext('insightMode = "' + id + '"; syncInsightNavigation()', context);
    const tabs = $("insightModes").children;
    assert.ok(tabs.length >= 2 && tabs.length <= 4);
    assert.deepEqual(tabs.filter(b => b["aria-pressed"]==="true").map(b => b.textContent),[id]);
  }
  $("xcode").hidden = true;
  vm.runInContext('insightMode = "projects"; syncInsightNavigation()',context);
  assert.ok(!$("insightModes").children.some(b=>b.textContent==="xcode"));
});

test("opening the catalog, reselecting, protected modes and active scans do not trigger scans", () => {
  const {$,context,opened} = setup();
  context.toggleInsightCatalog(true);
  $("duplicates").onclick();
  assert.equal($("insightCatalog").hidden,true);
  $("xcode").hidden = true;
  context.goToInsight("xcode");
  context.busy = true;
  context.goToInsight("docker");
  assert.deepEqual(opened,[]);
  context.busy = false;
  context.goToInsight("history","timeline");
  assert.equal($("trendMode").value,"timeline");
  assert.deepEqual(opened,["history"]);
});

test("shared insightTables controller registers all 9 reviewable modules and tracks selection cleanly", () => {
  const {$,context} = setup();
  const keys = Array.from(vm.runInContext("Object.keys(insightTables).sort()", context));
  assert.deepEqual(keys, ["aimodels","archives","docker","idecaches","installers","projects","residuals","toolchains","xcode"]);

  // Render sample installers via the shared controller and toggle checkbox selection
  vm.runInContext(`insightTables.installers.render({
    bytes: 300, eligibleBytes: 200,
    items: [
      {id:"t1", name:"App.dmg", source:"下载", ext:"dmg", path:"/tmp/App.dmg", bytes:200, modifiedAt:1000, reason:"可移入"},
      {id:"", name:"Mounted.dmg", source:"下载", ext:"dmg", path:"/tmp/Mounted.dmg", bytes:100, modifiedAt:900, reason:"已挂载"}
    ]
  })`, context);
  const rows = $("insightRows").children;
  assert.equal(rows.length, 2);
  assert.equal(rows[0].dataset.sortBytes, "200");
  assert.equal($("reviewInstallers").disabled, true);

  const chk = rows[0].children[0];
  chk.checked = true;
  chk.onchange();
  assert.equal($("reviewInstallers").disabled, false);
  assert.match($("copyCount").textContent, /已选 1 个安装包/);

  vm.runInContext("resetAllInsightViews()", context);
  assert.equal($("reviewInstallers").disabled, true);
});
