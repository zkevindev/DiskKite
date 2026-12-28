const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

const context = vm.createContext({tr:zh=>zh, $: () => ({children: []})});
vm.runInContext(fs.readFileSync(path.join(__dirname,"ports.js"),"utf8"),context);
const items = [
  {protocol:"TCP",port:8080,pid:44,address:"127.0.0.1",process:"Node",path:"/tools/node",cwd:"/Users/dev/DiskKite",command:"node vite --port 8080"},
  {protocol:"UDP",port:8080,pid:45,address:"::1",process:"demo"},
  {protocol:"TCP",port:18080,pid:8080,address:"0.0.0.0",process:"mini"},
  {protocol:"UDP",port:1234,pid:0,address:"::",protected:true}
];
const select = (q,proto="all") => context.filterPorts(items,q,proto).map(x=>x.pid);

test("numeric search matches exact port or PID and allows explicit selectors", () => {
  assert.deepEqual(select("8080"),[44,45,8080]);
  assert.deepEqual(select(":8080"),[44,45]);
  assert.deepEqual(select(" PID:8080 "),[8080]);
  assert.deepEqual(select("pid 44"),[44]);
  assert.deepEqual(select("80"),[]);
});
test("protocol filters combine with ports, names, paths, commands, folders and IPv6", () => {
  assert.deepEqual(select(":8080","UDP"),[45]);
  assert.deepEqual(select("node","TCP"),[44]);
  assert.deepEqual(select("TOOLS"),[44]);
  assert.deepEqual(select("vite"),[44]);
  assert.deepEqual(select("diskkite"),[44]);
  assert.deepEqual(select("::1"),[45]);
  assert.deepEqual(select("","UDP"),[45,0]);
});
test("local HTTP port helpers and CWD formatting behave safely", () => {
  assert.equal(context.portBrowserURL({protocol:"TCP",port:5173,address:"127.0.0.1"}),"http://localhost:5173");
  assert.equal(context.portBrowserURL({protocol:"TCP",port:3000,address:"::1"}),"http://[::1]:3000");
  assert.equal(context.portBrowserURL({protocol:"TCP",port:5432,address:"127.0.0.1"}),"");
  assert.equal(context.portBrowserURL({protocol:"UDP",port:5173,address:"127.0.0.1"}),"");
  assert.equal(context.portBrowserURL({protocol:"TCP",port:8080,address:"192.168.1.5"}),"");
  assert.equal(context.formatPortCWD("/Users/dev/work/app"),"~/work/app");
  assert.equal(context.formatPortCWD("/home/alice/srv"),"~/srv");
  assert.equal(context.formatPortCWD("/"),"");
});
test("uptime shows seconds, includes days and handles missing or future starts", () => {
  assert.equal(context.portElapsed(0,1234),"—");
  assert.equal(context.portElapsed(1234,1000),"00:00:00");
  assert.equal(context.portElapsed(1000,90062999),"1 天 01:01:01");
});
