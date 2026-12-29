let portItems = [];
let portProtocol = "all";

const nonHTTPPorts = new Set([22, 53, 1433, 1521, 3306, 5432, 5672, 6379, 9092, 11211, 27017]);

function isPortOpenable(item) {
  if (!item || item.protocol !== "TCP" || !item.port || nonHTTPPorts.has(item.port)) return false;
  const addr = String(item.address || "").trim().toLowerCase();
  return addr === "127.0.0.1" || addr === "0.0.0.0" || addr === "::" || addr === "::1" || addr === "localhost";
}

function portBrowserURL(item) {
  if (!isPortOpenable(item)) return "";
  const addr = String(item.address || "").trim().toLowerCase();
  return addr === "::1" ? "http://[::1]:" + item.port : "http://localhost:" + item.port;
}

function formatPortCWD(cwd) {
  if (!cwd || cwd === "/") return "";
  return cwd.replace(/^\/(?:Users|home)\/[^/]+(?=\/|$)/, "~");
}

function filterPorts(items, query, protocol) {
  const q = query.trim().toLowerCase();
  return items.filter(item => {
    if (protocol !== "all" && item.protocol !== protocol) return false;
    if (!q) return true;
    if (/^:\d+$/.test(q)) return item.port === Number(q.slice(1));
    if (/^pid[: ]\s*\d+$/.test(q)) return item.pid === Number(q.slice(4));
    if (/^\d+$/.test(q)) return item.port === Number(q) || item.pid === Number(q);
    return [item.process, item.address, item.path, item.cwd, item.command].some(v => v && v.toLowerCase().includes(q));
  });
}

let portClockTimer;
function portElapsed(startedAt, now) {
  if (!startedAt) return "—";
  const seconds = Math.max(0, Math.floor((now - startedAt) / 1000));
  const days = Math.floor(seconds / 86400);
  const clock = [Math.floor(seconds / 3600) % 24, Math.floor(seconds / 60) % 60, seconds % 60]
    .map(v => String(v).padStart(2, "0")).join(":");
  return (days ? days + tr(" 天 ", "d ") : "") + clock;
}

function stopPortClock() {
  clearInterval(portClockTimer);
}

function renderPorts() {
  stopPortClock();
  const clocks = [];
  const now = Date.now();
  const list = $("portRows");
  const rows = filterPorts(portItems, $("portSearch").value, portProtocol);
  const owners = new Set(rows.map(r => r.pid).filter(Boolean));
  $("portSummary").textContent = tr(rows.length + " 个端点 · " + owners.size + " 个已识别进程",
    rows.length + " endpoints · " + owners.size + " known processes");
  list.replaceChildren();
  list.scrollTop = 0;
  if (!rows.length) {
    placeholder("portRows", tr("没有匹配的本机端口。请检查筛选条件或重新扫描。", "No matching local ports. Check the filters or rescan."));
    return;
  }
  for (const item of rows) {
    const row = element("div", "portRow");
    const port = element("div", "portNumber");
    const tag = element("span", "transport " + item.protocol.toLowerCase(), item.protocol);
    tag.title = item.protocol === "TCP" ? tr("TCP 监听", "TCP listener") : tr("UDP 绑定", "UDP binding");
    port.append(tag, element("strong", "", String(item.port)));

    const identity = element("div", "portProcess");
    const head = element("div", "portProcessHead");
    const procName = element("span", "name", item.process);
    procName.title = item.path || item.process;
    const pidLabel = element("span", "portPid", item.pid ? "PID " + item.pid : tr("进程未知", "Unknown process"));
    head.append(procName, pidLabel);
    identity.append(head);
    if (item.residual) identity.append(element("span", "portCmd", item.inTrash ? tr("残留进程 · 应用已移至废纸篓", "Residual · App moved to Trash") : tr("残留进程 · 原路径失效或不可访问", "Residual · Original path unavailable")));
    if (item.pathSource === "lsof") identity.append(element("span", "portCmd", "lsof · " + item.path));
    if (item.command) {
      const cmdEl = element("div", "portCmd", item.command);
      cmdEl.title = item.command;
      identity.append(cmdEl);
    }
    const shortCwd = formatPortCWD(item.cwd);
    if (shortCwd) {
      const cwdBtn = element("button", "portCwd");
      cwdBtn.type = "button";
      cwdBtn.title = tr("定位工作目录：" + item.cwd, "Reveal working directory: " + item.cwd);
      cwdBtn.append(element("i", "i-folder"), element("span", "", shortCwd));
      cwdBtn.onclick = () => call("Reveal", item.cwd).catch(showError);
      identity.append(cwdBtn);
    }

    const addr = element("span", "portAddress", item.address);
    addr.title = item.address;
    const timing = element("div", "portTiming");
    const elapsed = element("span", "name", portElapsed(item.startedAt, now));
    if (item.startedAt) clocks.push({elapsed, startedAt: item.startedAt});
    timing.append(elapsed, element("span", "path", dateTime(item.startedAt, true)));
    timing.title = tr("按最近一次扫描的进程启动时间计算。重新扫描可核实进程是否仍在运行。", "Based on process start time at the last scan. Rescan to check if the process is still running.");

    const action = element("div", "portEnd");
    const openURL = portBrowserURL(item);
    if (openURL) {
      const openBtn = element("button", "subtle portOpen");
      openBtn.type = "button";
      openBtn.disabled = busy;
      openBtn.title = tr("在浏览器打开 " + openURL, "Open " + openURL + " in browser");
      openBtn.setAttribute("aria-label", openBtn.title);
      openBtn.append(element("i", "i-external"));
      openBtn.onclick = () => call("OpenLocalPort", item.port, item.address).catch(showError);
      action.append(openBtn);
    }
    if (item.id && !item.protected) {
      const btn = element("button", "subtle", tr("结束进程…", "End Process…"));
      btn.disabled = busy;
      btn.setAttribute("aria-label", btn.textContent + " " + item.process + " PID " + item.pid);
      btn.onclick = () => endPortProcess(item);
      action.append(btn);
    } else {
      const ro = element("span", "portReadOnly");
      ro.title = item.protectionReason || tr("系统进程、其他用户或无法核实身份的进程受保护。", "System, other-user and unverified processes are protected.");
      ro.append(element("i", "i-lock"), element("span", "", tr("只读", "Read only")));
      action.append(ro);
    }
    row.append(port, identity, addr, timing, action);
    list.append(row);
  }
  if (clocks.length) portClockTimer = setInterval(() => {
    if (document.hidden) return;
    const now = Date.now();
    for (const {elapsed, startedAt} of clocks) elapsed.textContent = portElapsed(startedAt, now);
  }, 1000);
}

function portBusy(active, text) {
  setBusy(active, text);
  for (const control of document.querySelectorAll("#portsView button,#portSearch")) control.disabled = active;
}

async function loadPorts() {
  if (busy) return;
  stopPortClock();
  portBusy(true, tr("读取本机端口…", "Reading local ports…"));
  $("portResult").hidden = true;
  try {
    portItems = (await call("ListeningPorts")).items;
    renderPorts();
  } catch (error) {
    portItems = [];
    $("portSummary").textContent = "";
    placeholder("portRows", tr("无法读取端口，请重新扫描。", "Could not read ports. Rescan to retry."));
    showError(error);
  } finally {
    portBusy(false, "");
  }
}

async function endPortProcess(item) {
  if (busy || !item.id) return;
  portBusy(true, tr("核对进程…", "Checking process…"));
  $("portResult").hidden = true;
  let failure;
  try {
    const sent = await call("EndListener", item.id);
    if (!sent) return;
    // The system may accept a termination request while a service cleans up.
    await new Promise(resolve => setTimeout(resolve, 500));
  } catch (error) {
    failure = error;
  } finally {
    portBusy(false, "");
  }
  await loadPorts();
  if (failure) return showError(failure);
  if (!$("feedback").hidden) return;
  const same = portItems.some(p => p.pid === item.pid);
  const occupied = portItems.some(p => p.protocol === item.protocol && p.port === item.port);
  const status = same ? tr("已请求退出，进程仍有端口在用。稍后请重新扫描。", "Exit requested. The process still owns ports. Rescan shortly.") :
    occupied ? tr("已请求退出，该端口仍有其他进程占用。", "Exit requested. Another process still uses this port.") :
      tr("已请求退出，未再检测到该端口。", "Exit requested. This port is no longer listed.");
  $("portResult").textContent = item.protocol + " " + item.port + " · " + status;
  $("portResult").hidden = false;
}

$("ports").onclick = () => switchView("ports");
$("portSearch").oninput = renderPorts;
for (const btn of $("portProtocols").children) {
  btn.onclick = () => {
    portProtocol = btn.dataset.protocol;
    for (const other of $("portProtocols").children) other.setAttribute("aria-pressed", String(other === btn));
    renderPorts();
  };
}
