const {test} = require("node:test");
const assert = require("node:assert/strict");
const vm = require("node:vm");
const fs = require("node:fs");
const context = vm.createContext({});
vm.runInContext(fs.readFileSync(__dirname + "/space.js", "utf8"), context);
const {tileLayout, rankedEntries} = context;

test("treemap conserves area with no overlaps in narrow and wide windows", () => {
  for (const weights of [[], [9], [6, 3, 1], [99, 1, 0.1, 0.01], Array(16).fill(7)]) {
    for (const [width, height] of [[220,480], [470,320], [1000,140]]) {
      const rects = tileLayout(weights,width,height);
      const total = weights.reduce((a,b) => a+b,0);
      assert.equal(rects.length,weights.length);
      rects.forEach(({x,y,w,h},i) => {
        assert.ok(x>=0 && y>=0 && w>0 && h>0);
        assert.ok(x+w<=width+1e-8 && y+h<=height+1e-8);
        assert.ok(Math.abs(w*h/(width*height)-weights[i]/total)<1e-9);
        for (const r of rects.slice(0,i)) {
          assert.ok(x+w<=r.x+1e-8 || r.x+r.w<=x+1e-8 || y+h<=r.y+1e-8 || r.y+r.h<=y+1e-8);
        }
      });
    }
  }
});

test("ranking filters before grouping, ignores zero sizes and preserves totals", () => {
  const items = Array.from({length:21},(_,i) => ({name:"Item"+i,bytes:i}));
  const result = rankedEntries(items,"");
  assert.equal(result.length,16);
  assert.equal(result[0].name,"Item20");
  assert.equal(result.at(-1).more,true);
  assert.equal(result.at(-1).bytes,15);
  assert.equal(result.reduce((n,r) => n+r.bytes,0),210);
  assert.equal(rankedEntries(items,"item1").length,11);
  assert.equal(rankedEntries(items,"not found").length,0);
  assert.equal(items[0].bytes,0);
});

test("a single allocated category makes a complete ring, even with empty files", () => {
  const arcs = context.ringArcs([{bytes:0},{bytes:11000},{bytes:0}],11000);
  assert.equal(arcs[0],null);
  assert.equal(arcs[1].start,0);
  assert.equal(arcs[1].span,2*Math.PI);
  assert.equal(arcs[2],null);
  assert.equal(context.ringArcs([{bytes:0}],0)[0],null);
  assert.equal(context.ringArcs([],0).length,0);
});

test("ring gaps stay within each category's share, including tiny segments", () => {
  const entries = [{bytes:900000000},{bytes:99999999},{bytes:1}];
  const arcs = context.ringArcs(entries,1e9);
  let offset = 0;
  arcs.forEach(({start,span},i) => {
    const share = 2*Math.PI*entries[i].bytes/1e9;
    assert.ok(span > 0 && span < share);
    assert.ok(start >= offset && start+span <= offset+share);
    assert.ok(Math.abs(start+span/2-offset-share/2)<1e-12);
    offset += share;
  });
  assert.ok(Math.abs(offset-2*Math.PI)<1e-12);
});

test("remaining map entries count and select only eligible rows after filtering", () => {
  const items = Array.from({length:19}, (_,i) => ({
    name: (i === 1 ? "excluded" : "archive") + i, bytes:i + 1,
    advice:i === 2 ? {state:"keep"} : {id:"row-"+i,count:2,bytes:i+1}
  }));
  const tail = rankedEntries(items,"").at(-1);
  assert.equal(tail.bytes,10);
  assert.equal(tail.advice.bytes,7);
  assert.equal(tail.advice.count,6);
  assert.deepEqual(tail.members.map(item => item.advice.id), ["row-3","row-1","row-0"]);
  const filtered = rankedEntries(items,"archive").at(-1);
  assert.equal(filtered.advice.bytes,5);
  assert.equal(filtered.advice.count,4);
  assert.deepEqual(filtered.members.map(item => item.advice.id), ["row-3","row-0"]);
  assert.equal(rankedEntries(items.map(item => ({...item,advice:{state:"keep"}})),"").at(-1).advice,null);
});

test("buildBreadcrumbs splits POSIX and Windows paths relative to base", () => {
  const posix = JSON.parse(JSON.stringify(context.buildBreadcrumbs("/Users/dev/Downloads", "/Users/dev/Downloads/work/DiskKite", "/")));
  assert.deepEqual(posix, [
    {label: "Downloads", path: "/Users/dev/Downloads"},
    {label: "work", path: "/Users/dev/Downloads/work"},
    {label: "DiskKite", path: "/Users/dev/Downloads/work/DiskKite"}
  ]);
  const win = JSON.parse(JSON.stringify(context.buildBreadcrumbs("C:\\Users\\dev", "C:\\Users\\dev\\code\\app", "\\")));
  assert.deepEqual(win, [
    {label: "dev", path: "C:\\Users\\dev"},
    {label: "code", path: "C:\\Users\\dev\\code"},
    {label: "app", path: "C:\\Users\\dev\\code\\app"}
  ]);
});
