const {test} = require("node:test");
const assert = require("node:assert/strict");
const vm = require("node:vm");
const fs = require("node:fs");
const context = vm.createContext({$: () => ({})});
for (const file of ["space.js","files.js"]) {
  vm.runInContext(fs.readFileSync(__dirname + "/" + file, "utf8"), context);
}
const {filterLargeRows} = context;
const day = 86400000, now = 20000 * day;
const rows = [
  {path:"Downloads/Movie.mov",kind:"video",modifiedAt:now-30*day,id:"1"},
  {path:"Downloads/Recent.mp4",kind:"video",modifiedAt:now-30*day+1,id:"2"},
  {path:"Downloads/app.app/a.mp4",kind:"video",modifiedAt:now-360*day},
  {path:"Music/clip.mp3",kind:"audio",modifiedAt:0,id:"3"}
];

test("large files combine folder, type, age, and selectable filters", () => {
  assert.deepEqual(filterLargeRows(rows,"down","video",30,true,now),[rows[0]]);
  assert.deepEqual(filterLargeRows(rows,"视频","",30,false,now),[rows[0],rows[2]]);
  assert.deepEqual(filterLargeRows(rows,"","audio",30,true,now),[]);
  assert.deepEqual(filterLargeRows(rows,"","",0,false,now),rows);
  assert.deepEqual(filterLargeRows(rows,"","",0,true,now),[rows[0],rows[1],rows[3]]);
});

test("batch grouping uses identity rather than timestamps, including partial and multi-page batches", () => {
  const items = Array.from({length:103},(_,i) => ({
    batchId:"batch-old",id:String(i),storedAt:100,bytes:20,kind:"重复文件"
  }));
  items.push({batchId:"batch-a",storedAt:200,bytes:30,kind:"大文件"},
    {batchId:"batch-b",storedAt:200,bytes:40,kind:"Go 构建缓存"},
    {batchId:"batch-b",storedAt:200,bytes:60,kind:"npm 包缓存"});
  const groups = context.recoveryBatches(items);
  assert.equal(groups.length,3);
  assert.equal(groups[0].storedAt,200);
  const newest = groups.find(g=>g.id==="batch-b");
  assert.equal(newest.bytes,100);
  assert.equal(newest.kinds.size,2);
  assert.equal(groups[2].items.length,103);
  assert.equal(groups[2].bytes,2060);
  assert.equal(context.recoveryBatches(items.slice(102))[2].items.length,1);
  assert.equal(context.recoveryBatches([]).length,0);
});

test("age is inclusive and uses time in recovery, combined with batch and search", () => {
  const cutoff = now - 30 * day;
  const items = [
    {path:"Downloads/A.zip",kind:"大文件",batchId:"a",storedAt:cutoff,modifiedAt:now},
    {path:"Downloads/B.zip",kind:"重复文件",batchId:"b",storedAt:cutoff-1},
    {path:"Downloads/C.zip",kind:"大文件",batchId:"c",storedAt:cutoff+1,modifiedAt:1},
    {path:"cache",kind:"缓存",storedAt:0}
  ];
  assert.deepEqual(context.filterManagedRows(items,"","",cutoff),items.slice(0,2));
  assert.deepEqual(context.filterManagedRows(items,"大文件","a",cutoff),[items[0]]);
  assert.deepEqual(context.filterManagedRows(items,"a.zip","b",cutoff),[]);
  assert.deepEqual(context.filterManagedRows(items,"","",0),items);
});

test("storage breakdown shows untracked bytes separately, including unsupported batches", () => {
  const stats = {sources:{large:{count:2,bytes:20}},tracked:{bytes:20},allocatedBytes:35};
  const groups = context.storageGroups(stats);
  assert.equal(groups.at(-1).bytes,15);
  assert.equal(groups.reduce((sum,g)=>sum+g.bytes,0),35);
  assert.equal(context.storageGroups({sources:{},tracked:{bytes:0},allocatedBytes:42}).at(-1).bytes,42);
});

test("developer overview sorts by actionable space and keeps recognized totals independent of age", () => {
  const groups = [
    {kind:"go",recognized:{bytes:300},eligible:{7:{count:1,bytes:80},30:{count:0,bytes:0}}},
    {kind:"pip",recognized:{bytes:50},eligible:{7:{count:2,bytes:40},30:{count:1,bytes:20}}}
  ];
  const week = context.developerSummary(groups,7), month = context.developerSummary(groups,30);
  assert.equal(week.total,350);
  assert.equal(week.count,3);
  assert.equal(week.bytes,120);
  assert.equal(week.rows[0].kind,"go");
  assert.equal(month.rows[0].kind,"pip");
  assert.equal(month.total,350);
  assert.equal(month.bytes,20);
  assert.equal(month.count,1);
  assert.equal(groups[0].kind,"go");
  assert.equal(context.developerSummary([],90).count,0);
});
