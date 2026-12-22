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
