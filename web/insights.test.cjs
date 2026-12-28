const {test} = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");

function setup() {
  const nodes = new Map();
  const node = () => ({
    children: [],
    setAttribute(k,v) { this[k] = v; },
    replaceChildren(...items) { this.children = items; },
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
    $, busy:false, view:"insights", document:{addEventListener(){}},
    element: (tag,cls,text) => ({...node(),textContent:text}),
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
