"use strict";

const $ = id => document.getElementById(id);
const call = (method, ...args) => window.mygo.call("Disk." + method, ...args);
const selected = new Set();
const chosenRows = new Set();
const chosenFiles = new Set();
let manifest = [];
let onlyEligible = false;
let matchingRows = [];
let report, roots, breakdown;
let pendingScan;
let busy = false;
let view = "checkup";
let checkupReport;
let volumesList = [];
let activeVolumePath = "";
let updateInfo = null;
let appSettings = {language: "zh", theme: "system", unit: "binary", startView: "checkup", autoCheckUpdates: true, showMenuBar: true, closeToTray: false, developerDays: 7, projectDays: 30, largeMinMiB: 100};
let lastVolume = null;
let folderPath = "";
let byApp = false;
let mac = false;
let osPlatform = "";
let separator = "/";
let pickedRoot;
let pickedVolume = null;
let fileManager = "文件管理器";
let catalog = [];
let appQuery = "";
const browsingApps = () => byApp && !folderPath && !$("apps").value;
const cacheTitle = () => mac ? "工具缓存" : "缓存统计";
const custom = () => !byApp && $("roots").value === "chosen";
const analyzingVolume = () => !byApp && $("roots").value === "volume";
const readOnly = () => !mac || custom() || analyzingVolume();
const analysisStatus = () => readOnly() ? "只读分析" : "智能分析";
let nextMode;
const parents = [];
const order = {
  cleanup: {field: "bytes", descending: true},
  analysis: {field: "bytes", descending: true}
};
const gib = 1024 ** 3;

function element(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

function format(bytes) {
  if (bytes === 0) return "0 B";
  const decimal = appSettings.unit === "decimal";
  const base = decimal ? 1000 : 1024;
  const units = decimal ? ["B", "KB", "MB", "GB", "TB"] : ["B", "KiB", "MiB", "GiB", "TiB"];
  const order = Math.min(Math.floor(Math.log(bytes) / Math.log(base)), units.length - 1);
  const value = bytes / (base ** order);
  return value.toFixed(order === 0 ? 0 : value < 10 ? 2 : 1) + " " + units[order];
}

function shorten(path) {
  return path.replace(/^\/(Users|home)\/[^/]+\//, "~/").replace(/^[a-z]:\\Users\\[^\\]+\\/i, "~\\");
}

function dateTime(ms, exact = false) {
  if (!ms) return "—";
  const d = new Date(ms);
  const pad = n => String(n).padStart(2, "0");
  const ymd = value => [value.getFullYear(), pad(value.getMonth() + 1), pad(value.getDate())].join("-");
  const date = !exact && ymd(d) === ymd(new Date()) ? "今天" : ymd(d);
  const time = pad(d.getHours()) + ":" + pad(d.getMinutes());
  return date + " " + time + (exact ? ":" + pad(d.getSeconds()) : "");
}

function updateCell(item) {
  const cell = element("span", "updated", dateTime(item.modifiedAt));
  let reason = "文件最近修改";
  if (item.kind === "docker") reason = "闲置构建层最近使用或创建";
  else if (item.kind) reason = "该组可识别缓存文件中最近一次修改";
  else if (item.folder) reason = "目录自身的修改时间，不含子目录内的更新";
  cell.title = item.modifiedAt ? reason + " · " + dateTime(item.modifiedAt, true) : "暂无可用时间";
  return cell;
}

function sorted(items, section) {
  const {field, descending} = order[section];
  return [...items].sort((a, b) => {
    if (field === "modifiedAt" && !!a[field] !== !!b[field]) return a[field] ? -1 : 1;
    return (descending ? -1 : 1) * (a[field] - b[field]) || b.bytes - a.bytes;
  });
}

function sortButtons(section) {
  for (const button of $(section).querySelectorAll(".sort")) {
    const state = order[section];
    button.setAttribute("aria-pressed", String(state.field === button.dataset.field));
    button.dataset.order = state.descending ? "desc" : "asc";
    button.onclick = () => {
      if (busy) return;
      state.descending = state.field !== button.dataset.field || !state.descending;
      state.field = button.dataset.field;
      sortButtons(section);
      if (section === "cleanup" && report) renderReport();
      if (section === "analysis") renderDirectories();
      $(section).querySelector(".scroll").scrollTop = 0;
    };
  }
}

function showError(error) {
  $("feedback").textContent = error?.message || String(error);
  $("feedback").hidden = false;
}

function showVolume(volume) {
  lastVolume = volume;
  const other = Math.max(0, volume.total - volume.available - volume.data);
  const decimal = appSettings.unit === "decimal";
  const unitDiv = decimal ? 1000 ** 3 : gib;
  $("capacity").textContent = format(volume.total);
  $("free").textContent = (volume.available / unitDiv).toFixed(1);
  $("freeUnit").textContent = (decimal ? "GB" : "GiB") + tr(" 可用", " free");
  $("available").textContent = format(volume.available);
  $("others").textContent = format(other);
  $("data").textContent = format(volume.data);
  const canvas = $("ring");
  const pen = canvas.getContext("2d");
  const palette = getComputedStyle(document.documentElement);
  const color = property => palette.getPropertyValue(property).trim();
  pen.setTransform(1, 0, 0, 1, 240, 240);
  pen.clearRect(-240, -240, 480, 480);
  pen.save();
  for (let tick = 0; tick < 100; tick++) {
    pen.fillStyle = color("--muted");
    pen.globalAlpha = tick % 5 ? .28 : .65;
    pen.fillRect(-1, -232, tick % 5 ? 1.6 : 3, tick % 5 ? 8 : 13);
    pen.rotate(Math.PI / 50);
  }
  pen.restore();
  let angle = -Math.PI / 2;
  for (const [amount, variable] of [[volume.data, "--used"], [other, "--other"], [volume.available, "--free"]]) {
    const next = angle + amount / volume.total * Math.PI * 2;
    const gap = Math.min(.022, (next - angle) / 4);
    if (next > angle) {
      pen.beginPath();
      pen.lineWidth = 40;
      pen.strokeStyle = color(variable);
      pen.arc(0, 0, 186, angle + gap, next - gap);
      pen.stroke();
    }
    angle = next;
  }
}

function setBusy(active, text = "") {
  busy = active;
  $("status").textContent = text;
  $("progress").hidden = !active;
  $("stop").hidden = !active || !pendingScan;
  $("refresh").hidden = !$("stop").hidden;
  for (const id of ["refresh", "ports", "checkup", "recentCaches", "checkupSpace", "exportCheckupMd", "exportCheckupJson", "space", "caches", "roots", "apps", "back", "choose", "eligibleOnly", "query", "uninstall", "volumeSelect", "analyzeVolume", "settingsBtn"]) $(id).disabled = active;
  for (const button of document.querySelectorAll(".checkup-card")) button.disabled = active;
  for (const id of ["byFolder", "byApp"]) $(id).disabled = active && !pendingScan;
  for (const input of document.querySelectorAll("#items input, #directories input, #ranking input")) {
    input.disabled = active || input.dataset.locked === "true";
  }
  if (active) $("feedback").hidden = true;
  for (const button of $("spaceModes").children) button.disabled = active;
  setFileBusy(active);
  setInsightBusy(active);
  updateSelection();
  updateReview();
}

function placeholder(id, text) {
  $(id).replaceChildren(element("div", "placeholder", text));
}

function revealButton(path) {
  const button = element("button", "row-action");
  button.title = "在" + fileManager + "中显示 " + path;
  button.setAttribute("aria-label", button.title);
  button.append(element("i", "i-finder"));
  button.onclick = () => call("Reveal", path).catch(showError);
  return button;
}

function canClean(item) {
  return mac && !!item.id && item.bytes > 0 && !item.blocked;
}

function updateSelection() {
  if (!mac) {
    $("selection").textContent = "只读统计 · 仅识别默认位置的 Go 和 npm 缓存";
    return;
  }
  const enabled = report?.items.filter(canClean) || [];
  const chosen = enabled.filter(item => selected.has(item.id));
  const bytes = chosen.reduce((total, item) => total + item.bytes, 0);
  $("all").disabled = busy || !enabled.length;
  $("all").checked = chosen.length > 0 && enabled.length === chosen.length;
  $("all").indeterminate = chosen.length > 0 && chosen.length < enabled.length;
  $("clean").disabled = busy || !chosen.length;
  $("selection").textContent = chosen.length ? "已选 " + chosen.length + " 项 · 不可恢复" : "直接删除，不进入回收区";
  if (chosen.length) $("selection").append(element("b", "", format(bytes)));
}

function renderReport() {
  showVolume(report.volume);
  $("lastCleaned").hidden = !report.lastCleanedAt;
  $("lastCleaned").textContent = "上次清理 " + dateTime(report.lastCleanedAt);
  $("lastCleaned").title = dateTime(report.lastCleanedAt, true);
  const enabled = mac ? report.items.filter(canClean) : report.items.filter(item => item.bytes > 0);
  const total = enabled.reduce((sum, item) => sum + item.bytes, 0);
  const [number, unit] = format(total).split(" ");
  $("estimate").textContent = number;
  $("estimateUnit").textContent = unit;
  $("count").textContent = mac ? (enabled.length ? enabled.length + " 项可清理" : "暂无可清理缓存") :
    "已识别 " + report.items.reduce((n, item) => n + item.count, 0) + " 个缓存文件";
  $("strip").replaceChildren();
  for (const item of enabled) {
    const part = element("span");
    part.style.flex = String(item.bytes / total);
    part.dataset.kind = item.kind;
    part.title = item.name + " · " + format(item.bytes);
    $("strip").append(part);
  }

  $("items").replaceChildren();
  if (!report.items.length) placeholder("items", "未在默认位置发现可统计的缓存。");
  for (const item of sorted(report.items, "cleanup")) {
    const row = element("div", "row");
    row.dataset.kind = item.kind;
    const selectable = canClean(item);
    const label = element("label", selectable ? "" : "muted");
    const input = element("input");
    input.type = "checkbox";
    input.dataset.locked = String(!selectable);
    input.disabled = !selectable || busy;
    input.value = item.id;
    input.checked = selected.has(item.id);
    input.onchange = () => {
      if (input.checked) selected.add(item.id);
      else selected.delete(item.id);
      updateSelection();
    };
    const icon = element("span", "icon");
    icon.append(element("i", "i-" + item.kind));
    const meta = element("span", "meta");
    const name = element("span", "name", item.name);
    const detail = item.kind === "docker" ? "本机 Docker 引擎 · 闲置构建层" : shorten(item.path);
    const caption = element("span", mac && item.blocked ? "path warning" : "path", mac && item.blocked || detail);
    meta.append(name, caption);
    label.title = [item.path, item.impact, item.blocked].filter(Boolean).join("\n");
    if (mac) label.append(input);
    label.append(icon, meta);
    row.append(label, updateCell(item));
    const value = mac && item.blocked && !item.bytes ? "未测量" : format(item.bytes);
    row.append(element("span", item.bytes ? "value" : "value empty-size", value));
    if (item.kind === "docker") {
      const info = element("button", "row-action");
      info.title = "查看 OrbStack 清理说明";
      info.setAttribute("aria-label", info.title);
      info.append(element("i", "i-info"));
      info.onclick = () => {
        $("resultTitle").textContent = item.name;
        $("delta").textContent = item.impact;
        $("results").replaceChildren(element("p", "", "本机套接字 " + shorten(item.path)),
          element("p", "", "仅清理构建缓存，镜像和数据卷保留。虚拟磁盘释放空间可能会有延迟。"));
        $("receipt").showModal();
      };
      row.append(info);
    } else {
      row.append(revealButton(item.path));
    }
    $("items").append(row);
  }
  updateSelection();
}

function scanStatus() {
  if (!report) return "";
  const time = new Date(report.scannedAt).toLocaleTimeString("zh-CN", {hour:"2-digit", minute:"2-digit", hour12:false});
  const skipped = report.skipped ? " · 跳过 " + report.skipped + " 个目录" : "";
  return time + " 已扫描" + skipped;
}

async function scan() {
  selected.clear();
  report = undefined;
  pendingScan = new AbortController();
  setBusy(true, "正在检查本机缓存…");
  $("estimate").textContent = "—";
  $("estimateUnit").textContent = "";
  $("strip").replaceChildren();
  $("count").textContent = "";
  placeholder("items", mac ? "正在统计文件并检查占用…" : "正在统计缓存文件…");
  try {
    report = await window.mygo.callWith("Disk.Scan", [], {signal: pendingScan.signal});
    renderReport();
  } catch (error) {
    placeholder("items", "扫描已停止，点击右上角重新扫描。");
    if (!pendingScan.signal.aborted) showError(error);
  } finally {
    pendingScan = undefined;
    setBusy(false, scanStatus());
  }
}

function renderAppUsage() {
  const app = breakdown.app;
  $("appSummary").hidden = false;
  const id = app.bundleID?.toLowerCase();
  $("uninstall").hidden = !mac || !id || id.startsWith("com.apple.") || id === "io.github.zkevindev.diskkite";
  $("appSize").textContent = format(breakdown.bytes);
  const usage = app.lastUsedAt ? "系统记录的最近使用 " + dateTime(app.lastUsedAt) : "暂无使用时间";
  $("where").textContent = mac ? [app.bundleID || $("apps").value, usage].join("  ·  ") :
    "按用户目录关联 · 仅统计已识别位置，可能包含已卸载应用的残留";
  $("where").title = $("apps").value + "\n" + usage;
  $("appLegend").replaceChildren();
  $("appBar").replaceChildren();
  const parts = mac ? [["binary", "程序"], ["data", "数据"], ["shared", "共享"]] :
    [["binary", "用户安装"], ["data", "应用数据"], ["cache", "缓存"]];
  for (const [key, name] of parts) {
    if (!mac && !breakdown.items.some(item => item.category === key)) continue;
    if (app[key]) {
      const part = element("span");
      part.style.flex = String(app[key] / breakdown.bytes);
      part.dataset.part = key;
      $("appBar").append(part);
    }
    const label = element("span", "", name + " " + format(app[key]));
    label.dataset.part = key;
    $("appLegend").append(label);
  }
  $("analysisNote").textContent = mac ? "仅统计已识别的位置。共享容器可能由多个应用使用。" :
    "点击目录查看明细。时间为目录修改时间，不代表应用使用时间。";
}

$("uninstall").onclick = async () => {
  if (busy || !mac || !byApp || !breakdown?.app || folderPath) return;
  pendingScan = new AbortController();
  setBusy(true,"正在核对应用和关联文件…");
  try {
    const review = await window.mygo.callWith("Disk.PreviewUninstall",[$("apps").value],{signal:pendingScan.signal});
    if (pendingScan.signal.aborted) return;
    if (review.bundleID !== breakdown.app.bundleID) throw new Error("应用已变化，请重新扫描。");
    showUninstall(review);
  } catch (error) {
    if (!pendingScan.signal.aborted) showError(error);
  } finally {
    pendingScan = undefined;
    setBusy(false,analysisStatus());
    if (nextMode !== undefined) changeMode(nextMode);
  }
};

function showUninstall(review) {
  const list = $("uninstallList");
  list.replaceChildren();
  $("uninstallTitle").textContent = "卸载「" + review.name + "」";
  $("uninstallID").textContent = review.bundleID;
  $("uninstallNote").textContent = review.note || (review.items.length === 1 ?
    "没有找到可单独移走的关联文件。" : "关联文件可选。保留应用支持目录、应用容器和共享数据。");
  const inputs = [];
  const selectedItems = () => review.items.filter((item,i) => item.id && inputs[i].checked);
  const update = () => {
    const enabled = inputs[0].checked;
    inputs.forEach((input,i) => {
      input.disabled = !review.items[i].id || (i > 0 && !enabled);
      if (input.disabled) input.checked = false;
    });
    const chosen = selectedItems();
    $("uninstallConfirm").disabled = !enabled;
    $("uninstallTotal").textContent = enabled ?
      "已选 " + chosen.length + " 项 · " + format(chosen.reduce((sum,item) => sum + item.bytes,0)) :
      "请先勾选应用本体";
  };
  for (const [i,item] of review.items.entries()) {
    if (i === 1) list.append(element("div","note","关联文件（可选）"));
    const row = element("label","row");
    const input = element("input");
    input.type = "checkbox";
    input.onchange = update;
    inputs.push(input);
    const meta = element("span","meta");
    meta.append(element("span","name",item.name),element("span","path",shorten(item.path)));
    row.title = item.path;
    if (item.blocked || item.impact) meta.append(element("span","warning",item.blocked || item.impact));
    row.append(input,meta,element("span","value",item.blocked ? "保留" : format(item.bytes)));
    list.append(row);
  }
  update();
  $("uninstallConfirm").onclick = () => uninstallSelected(selectedItems().map(item => item.id));
  $("uninstallDialog").showModal();
  list.scrollTop = 0;
}

async function uninstallSelected(ids) {
  if (busy || !ids.length) return;
  $("uninstallDialog").close();
  setBusy(true,"正在复核卸载清单…");
  let result;
  try {
    result = await call("Uninstall",ids);
  } catch (error) {
    setBusy(false,analysisStatus());
    showError(error);
    return;
  }
  if (result.cancelled) {
    setBusy(false,analysisStatus());
    $("uninstallDialog").showModal();
    $("uninstallBack").focus();
    return;
  }
  invalidateReports();
  $("apps").value = "";
  await analyze();
  $("resultTitle").textContent = "已移到废纸篓";
  $("delta").textContent = result.moved.length + " 项 · " + format(result.bytes) + "，清倒废纸篓后才会释放空间。";
  const results = $("results");
  results.replaceChildren();
  for (const path of result.moved) results.append(element("p","",shorten(path)));
  for (const path of result.skipped) results.append(element("p","warning","未能移走，请检查 " + shorten(path)));
  $("receipt").showModal();
}

async function loadApps() {
  const last = $("apps").value;
  const apps = await call("Applications");
  catalog = apps;
  const rank = name => name === "企业微信" ? 0 : name === "WeChat" || name === "微信" ? 1 : 2;
  apps.sort((a, b) => rank(a.name) - rank(b.name) || a.name.localeCompare(b.name, "zh-CN"));
  $("apps").replaceChildren(new Option("全部应用", ""));
  for (const app of apps) {
    const name = app.name === "WeChat" ? "微信 (WeChat)" : app.name;
    const suffix = mac && app.path.startsWith("/Users/") ? " · 个人" : "";
    app.title = name + suffix;
    $("apps").add(new Option(name + suffix, app.path));
  }
  if (apps.some(app => app.path === last)) $("apps").value = last;
}

function renderCatalog() {
  appQuery = $("query").value;
  const query = appQuery.trim().toLowerCase();
  const list = $("directories");
  list.replaceChildren();
  const matches = catalog.filter(app => (app.title + " " + app.path).toLowerCase().includes(query));
  $("analyzed").textContent = matches.length + (mac ? " 个应用" : " 组应用目录");
  if (!matches.length) {
    placeholder("directories", query ? "没有匹配的应用或路径" : "未发现可分析的应用目录，可切换到「按目录」查看。");
    return;
  }
  for (const app of matches) {
    const row = element("button", "row app-entry");
    const meta = element("span", "meta");
    meta.append(element("span", "name", app.title), element("span", "path", shorten(app.path)));
    row.append(element("i", "i-folder"), meta, element("i", "i-right"));
    row.title = app.path;
    row.onclick = () => {
      if (busy) return;
      $("apps").value = app.path;
      resetAnalysis();
    };
    list.append(row);
  }
}

function setReviewRows(rows) {
  matchingRows = rows;
  const shown = new Set(rows.map(item => item.advice?.id));
  for (const id of chosenRows) if (!shown.has(id)) chosenRows.delete(id);
  updateReview();
}

function updateReview() {
  const allWrap = $("analysisAllWrap");
  const allChk = $("analysisAll");
  if (browsingApps()) {
    $("review").hidden = true;
    $("reviewCount").textContent = "";
    if (allWrap) allWrap.hidden = true;
    return;
  }
  $("review").hidden = readOnly();
  if (readOnly()) {
    if (allWrap) allWrap.hidden = true;
    const bytes = matchingRows.reduce((sum, item) => sum + (item.advice?.bytes || 0), 0);
    $("reviewCount").textContent = bytes ? "识别到 " + format(bytes) + " 旧缓存 · 仅供查看" :
      "只读分析 · 不会移动或删除文件";
    return;
  }
  const choices = matchingRows.filter(item => item.advice?.id);
  const picked = choices.filter(item => chosenRows.has(item.advice.id));
  const list = picked.length ? picked : choices;
  const total = list.reduce((sum, item) => sum + item.advice.bytes, 0);
  const count = list.reduce((sum, item) => sum + item.advice.count, 0);
  if (allWrap && allChk) {
    allWrap.hidden = chartVisible() || !choices.length;
    allChk.disabled = busy;
    allChk.checked = choices.length > 0 && picked.length === choices.length;
    allChk.indeterminate = picked.length > 0 && picked.length < choices.length;
  }
  if (chartVisible()) {
    $("chartReview").hidden = !choices.length;
    $("chartReview").disabled = busy || !picked.length;
    $("chartCount").textContent = !choices.length ? "未发现符合清理规则的文件" :
      (picked.length ? "已选 " : "可清理 ") + count + " 个文件 · " + format(total);
    return;
  }
  $("review").disabled = busy || !picked.length;
  $("reviewCount").textContent = !breakdown ? "" : !choices.length ? "当前列表未识别出可删文件" :
    (picked.length ? "已选 " + picked.length + " 项" : "可选 " + choices.length + " 项") +
    " · " + count + " 个文件 · " + format(total);
  if (breakdown?.items.some(item => item.advice.id)) $("analysisNote").textContent = (breakdown.warnings ? "部分结果。 " : "") +
    "点击标签查看理由。仅移动已确认的文件，保留目录。";
}

const verdicts = {candidate: "旧缓存", ready: "可删除", partial: "部分可删", keep: "建议保留", busy: "使用中", unknown: "暂不确定"};

function reviewControls(item, members = [item]) {
  const advice = item.advice;
  const verdict = element("button", "verdict");
  verdict.dataset.level = advice.state;
  verdict.title = advice.reason;
  verdict.append(element("span", "", verdicts[advice.state]));
  if (advice.bytes && item.folder) verdict.append(element("small", "", format(advice.bytes)));
  verdict.onclick = () => {
    if (busy) return;
    $("resultTitle").textContent = verdicts[advice.state] + " · " + item.name;
    $("delta").textContent = advice.reason;
    $("results").replaceChildren();
    if (item.path) $("results").append(element("p", "", shorten(item.path)));
    if (advice.state === "candidate") $("results").append(element("p", "",
      "匹配 " + advice.count + " 个文件 · " + format(advice.bytes)));
    if (advice.count && advice.state !== "candidate") $("results").append(element("p", "", "符合条件 " + advice.count + " 个文件 · " +
      format(advice.bytes) + "。勾选后可在删除清单中逐个核对。"));
    $("receipt").showModal();
  };
  const ids = members.map(member => member.advice.id).filter(Boolean);
  const control = ids.length ? element("input") : element("i", "i-lock locked");
  control.title = advice.reason;
  if (ids.length) {
    control.type = "checkbox";
    control.disabled = busy;
    control.checked = ids.every(id => chosenRows.has(id));
    control.indeterminate = !control.checked && ids.some(id => chosenRows.has(id));
    control.setAttribute("aria-label", "选择 " + item.name + " 中可删除的文件");
    control.onchange = () => {
      for (const id of ids) {
        if (control.checked) chosenRows.add(id);
        else chosenRows.delete(id);
      }
      updateReview();
    };
  }
  return {control, verdict};
}

function updateManifest() {
  const count = chosenFiles.size;
  const total = manifest.reduce((sum, file) => sum + (chosenFiles.has(file.id) ? file.bytes : 0), 0);
  $("manifestAll").checked = count === manifest.length;
  $("manifestAll").indeterminate = count > 0 && count < manifest.length;
  $("trash").disabled = !count;
  $("fileTotal").textContent = "已选 " + count + " / " + manifest.length + " 个 · " + format(total);
}

function previewSelection() {
  return previewRows(Array.from(chosenRows), true);
}

async function previewRows(ids, checked) {
  if (busy || readOnly() || !ids.length) return;
  setBusy(true, "正在生成清单…");
  try {
    manifest = await call("PreviewTrash", ids);
    chosenFiles.clear();
    if (checked) for (const file of manifest) chosenFiles.add(file.id);
    const list = $("manifestFiles");
    list.replaceChildren();
    let cursor = 0;
    function showMore() {
      for (const file of manifest.slice(cursor, cursor + 100)) {
        const label = element("label", "row");
        const check = element("input");
        check.type = "checkbox";
        check.value = file.id;
        check.checked = chosenFiles.has(file.id);
        check.onchange = () => {
          if (check.checked) chosenFiles.add(file.id);
          else chosenFiles.delete(file.id);
          updateManifest();
        };
        const meta = element("span", "meta");
        const slash = file.path.lastIndexOf("/");
        meta.append(element("span", "name", file.path.slice(slash+1)),
          element("span", "path", shorten(file.path.slice(0,slash))),
          element("span", "path", file.kind + " · " + dateTime(file.modifiedAt)));
        label.title = file.path;
        label.append(check, meta, element("span", "value", format(file.bytes)));
        list.append(label);
      }
      cursor += 100;
      if (cursor < manifest.length) {
        const more = element("button", "subtle", "显示更多文件");
        more.onclick = () => { more.remove(); showMore(); };
        list.append(more);
      }
    }
    showMore();
    $("effects").textContent = [manifest.some(f => f.kind === "历史日志") && "旧日志移出后，会减少可供排障的记录。",
      manifest.some(f => f.kind !== "历史日志") && "缓存可能需要重新下载或生成。"].filter(Boolean).join(" ");
    updateManifest();
    $("manifest").showModal();
    list.scrollTop = 0;
    $("cancelReview").focus();
  } catch (error) {
    showError(error);
  } finally {
    setBusy(false, "智能分析");
  }
}

async function trashSelection() {
  if (busy || !chosenFiles.size) return;
  $("manifest").close();
  setBusy(true, "正在核对文件…");
  let receipt, failure;
  try {
    receipt = await call("TrashSelected", Array.from(chosenFiles));
  } catch (error) {
    failure = error;
  }
  if (receipt?.cancelled) {
    setBusy(false, "智能分析");
    $("manifest").showModal();
    $("cancelReview").focus();
    return;
  }
  chosenFiles.clear();
  manifest = [];
  for (const parent of parents) parent.breakdown = undefined;
  analysisCache.clear();
  report = undefined;
  selected.clear();
  if (receipt) {
    $("resultTitle").textContent = receipt.moved ? "已移到废纸篓" : "未移动文件";
    $("delta").textContent = receipt.moved + " 个文件 · " + format(receipt.bytes) + " · " + dateTime(receipt.completedAt, true);
    const results = $("results");
    results.replaceChildren();
    if (receipt.moved) results.append(element("p", "", "文件保存在废纸篓的 " + receipt.folder + " 文件夹中，按原路径排列。清倒废纸篓后才会释放空间。"));
    if (receipt.skipped) results.append(element("p", "warning", "已跳过 " + receipt.skipped + " 个被占用、已变化或无法安全移动的文件。"));
    if (receipt.warning) results.append(element("p", "warning", receipt.warning));
    $("receipt").showModal();
  }
  await analyze();
  if (failure) showError(failure);
}

function enterDirectory(item) {
  if (busy) return;
  const list = $("directories");
  parents.push({folderPath, breakdown, query: $("query").value, mode:spaceMode,
    scroll:list.scrollTop, visible:chartVisible() ? 100 : list.querySelectorAll(".row").length});
  folderPath = item.path;
  return analyze();
}

function renderDirectories(visible = 100) {
  const query = $("query").value.trim().toLowerCase();
  if (!breakdown) return;
  syncSpaceMode();
  if (chartVisible()) return renderSpaceChart(query);
  const filtered = sorted(breakdown.items.filter(item => (!onlyEligible || item.advice.id || item.advice.state === "candidate") &&
    (item.name.toLowerCase().includes(query) || (breakdown.app && item.path.toLowerCase().includes(query)))), "analysis");
  setReviewRows(filtered);
  $("analyzed").textContent = breakdown.app ? filtered.length + " 个关联位置" + (breakdown.warnings ? " · 部分结果" : "") :
    filtered.length + " 项 · 目录共 " + format(breakdown.bytes);
  if (!filtered.length) {
    const none = readOnly() ? "此处未识别到旧缓存，点「仅看缓存」返回全部。" : "此处没有可删除文件，点「仅看可删」返回全部。";
    placeholder("directories", query ? "没有匹配的名称" : onlyEligible ? none : "目录中没有可显示的项目");
    return;
  }
  const list = $("directories");
  list.replaceChildren();
  const max = filtered.reduce((largest, item) => Math.max(largest, item.bytes), 1);
  let cursor = 0;
  function appendBatch(size = 100) {
    const fragment = document.createDocumentFragment();
    for (const item of filtered.slice(cursor, cursor + size)) {
      const row = element("div", "row dir");
      if (item.category) row.dataset.part = item.category;
      const meta = element(item.folder ? "button" : "div", "meta");
      const bar = element("span", "bar");
      const fill = element("span");
      fill.style.width = 100 * item.bytes / max + "%";
      bar.append(fill);
      meta.title = item.path;
      const label = element("span", "name", item.name);
      if (item.folder) {
        label.append(element("i", "i-right"));
        meta.title = "查看目录占用 · " + item.path;
        meta.onclick = () => enterDirectory(item);
      }
      meta.append(label);
      if (breakdown.app) meta.append(element("span", "path", shorten(item.path)));
      meta.append(bar);
      const {control, verdict} = reviewControls(item);
      row.append(control, element("i", item.folder ? "i-folder" : "i-file"), meta, verdict, updateCell(item),
        element("span", "value", format(item.bytes)), revealButton(item.path));
      fragment.append(row);
    }
    cursor += size;
    if (cursor < filtered.length) {
      const more = element("button", "subtle", "显示更多");
      more.onclick = () => { more.remove(); appendBatch(); };
      fragment.append(more);
    }
    list.append(fragment);
  }
  appendBatch(visible);
}

const analysisCache = new Map();
const analysisCacheTTL = 90000;

function readAnalysisCache(key) {
  const entry = analysisCache.get(key);
  if (!entry) return null;
  if (Date.now() - entry.at > analysisCacheTTL) {
    analysisCache.delete(key);
    return null;
  }
  return entry.data;
}

function writeAnalysisCache(key, data) {
  if (!data || data.items?.some(item => item.advice?.id)) return;
  if (analysisCache.size >= 40) {
    const oldest = analysisCache.keys().next().value;
    if (oldest !== undefined) analysisCache.delete(oldest);
  }
  analysisCache.set(key, {at: Date.now(), data});
}

function renderBreadcrumbs(basePath, currentPath) {
  const el = $("where");
  el.replaceChildren();
  el.title = currentPath || "";
  if (!currentPath) return;
  const crumbs = typeof buildBreadcrumbs === "function"
    ? buildBreadcrumbs(basePath, currentPath, separator)
    : [{label: currentPath, path: currentPath}];
  crumbs.forEach((crumb, idx) => {
    if (idx > 0) el.append(element("span", "crumb-sep", "›"));
    const isLast = idx === crumbs.length - 1;
    if (isLast) {
      el.append(element("span", "crumb-cur", crumb.label));
    } else {
      const btn = element("button", "crumb", crumb.label);
      btn.type = "button";
      btn.title = crumb.path;
      btn.onclick = () => {
        if (busy) return;
        const hitIdx = parents.findIndex(p => (p.folderPath || basePath) === crumb.path);
        if (hitIdx >= 0) {
          const target = parents[hitIdx];
          parents.length = hitIdx;
          folderPath = target.folderPath || "";
          analyze(target);
        } else {
          parents.length = 0;
          folderPath = crumb.path === basePath ? "" : crumb.path;
          analyze();
        }
      };
      el.append(btn);
    }
  });
}

async function analyze(previous) {
  const summary = byApp && !folderPath;
  chosenRows.clear();
  matchingRows = [];
  onlyEligible = false;
  renderFilter();
  breakdown = undefined;
  if (previous?.mode) spaceMode = previous.mode;
  syncSpaceMode();
  pendingScan = new AbortController();
  setBusy(true, summary ? "正在统计应用…" : "正在分析目录…");
  $("appSummary").hidden = $("uninstall").hidden = true;
  $("back").hidden = !folderPath && !summary;
  $("analysis").classList.remove("catalog");
  $("query").placeholder = "筛选名称";
  $("query").setAttribute("aria-label", "筛选名称");
  $("showRoot").disabled = true;
  if ($("protectRoot")) $("protectRoot").hidden = true;
  $("where").textContent = "";
  $("query").value = "";
  $("analyzed").textContent = "正在统计…";
  $("analysisNote").textContent = summary && mac ? "macOS 可能请求访问其他应用的数据。拒绝后仅统计可访问的部分。" :
    mac ? "按磁盘分配块统计，APFS 副本可能共享空间。" : "按已分配空间统计，跳过链接和其他卷。点击标签查看判断依据。";
  placeholder("directories", summary ? "正在统计程序、应用数据和共享容器…" : "正在扫描所选目录，文件较多时需要稍等片刻。");
  try {
    if (!roots) {
      roots = await call("Locations");
      roots.forEach((root, index) => $("roots").add(new Option(root.name, index)));
    }
    if (summary && !previous?.breakdown) await loadApps();
    if (browsingApps()) {
      $("back").hidden = true;
      $("analysis").classList.add("catalog");
      $("where").textContent = "选择应用后统计占用";
      $("where").title = "";
      $("analysisNote").textContent = mac ? "仅列出系统和个人应用程序目录中的应用。" :
        "按目录名关联用户数据，可能包含已卸载的应用。";
      $("query").placeholder = "搜索应用或路径";
      $("query").setAttribute("aria-label", "搜索应用或路径");
      $("query").value = appQuery;
      renderCatalog();
      return;
    }
    const basePath = byApp ? "" : analyzingVolume() ? pickedVolume.path : custom() ? pickedRoot.path : roots[$("roots").selectedIndex].path;
    const path = folderPath || (byApp ? $("apps").value : basePath);
    if (byApp && !folderPath) {
      $("where").textContent = path;
      $("where").title = path;
    } else {
      renderBreadcrumbs(basePath, path);
    }
    $("showRoot").onclick = () => call("Reveal", path).catch(showError);
    $("showRoot").disabled = false;
    if ($("protectRoot")) {
      const canProtect = Boolean(path) && (!byApp || Boolean(folderPath));
      $("protectRoot").hidden = !canProtect;
      $("protectRoot").disabled = false;
      $("protectRoot").textContent = tr("保护此目录", "Protect Folder");
      $("protectRoot").onclick = async () => {
        if (busy) return;
        try {
          await call("AddProtectedPath", path);
          $("protectRoot").textContent = tr("已加入保护", "Protected");
          $("protectRoot").disabled = true;
        } catch (err) {
          showError(err);
        }
      };
    }
    const cacheKey = (summary ? "app:" : analyzingVolume() ? "vol:" : custom() ? "custom:" : "loc:") + path;
    const cached = !previous?.force ? readAnalysisCache(cacheKey) : null;
    const options = {signal: pendingScan.signal};
    if (previous?.breakdown && !previous.breakdown.items.some(item => item.advice.id)) {
      breakdown = previous.breakdown;
    } else if (cached) {
      breakdown = cached;
    } else if (summary) {
      breakdown = await window.mygo.callWith("Disk.AnalyzeApp", [path], options);
    } else if (analyzingVolume()) {
      const base = pickedVolume.path;
      const prefix = base.endsWith(separator) ? base : base + separator;
      if (path !== base && !path.startsWith(prefix)) throw new Error("请选择当前卷内的文件夹");
      const relative = path === base ? "" : path.slice(prefix.length);
      breakdown = await window.mygo.callWith("Disk.AnalyzeVolume", [base, relative], options);
    } else {
      const prefix = base => base.endsWith(separator) ? base : base + separator;
      const index = byApp ? roots.findIndex(root => path === root.path || path.startsWith(prefix(root.path))) : $("roots").selectedIndex;
      if (index < 0) throw new Error("该位置不在本机分析范围内");
      const base = custom() ? pickedRoot.path : roots[index].path;
      if (path !== base && !path.startsWith(prefix(base))) throw new Error("请选择当前目录下的文件夹");
      const relative = path === base ? "" : path.slice(prefix(base).length);
      breakdown = custom() ? await window.mygo.callWith("Disk.AnalyzeChosen", [relative], options) :
        await window.mygo.callWith("Disk.Analyze", [index, relative], options);
    }
    writeAnalysisCache(cacheKey, breakdown);
    if (breakdown.app) renderAppUsage();
    if (breakdown.warnings) {
      $("analysisNote").textContent = mac && breakdown.app ?
        "统计可能不完整，部分位置或应用信息无法读取。共享数据可能由多个应用使用。" :
        breakdown.warnings + " 条读取提示，仅统计可访问的内容。";
    }
    $("query").value = previous?.query || "";
    renderDirectories(previous?.visible);
    $("directories").scrollTop = previous?.scroll || 0;
    await call("Volume").then(showVolume).catch(showError);
  } catch (error) {
    $("analyzed").textContent = "统计未完成";
    placeholder("directories", "请选择其他目录或重试。");
    if (!pendingScan.signal.aborted) showError(error);
  } finally {
    pendingScan = undefined;
    setBusy(false, breakdown ? analysisStatus() : "");
    if (nextMode !== undefined) changeMode(nextMode);
  }
}

async function switchView(next) {
  if (busy || view === next) return;
  if (typeof stopHealthTimer === "function") stopHealthTimer();
  if (view === "ports") stopPortClock();
  if (view === "insights") toggleInsightCatalog(false);
  view = next;
  $("excludeButton").hidden = next !== "large";
  resetCopies();
  $("refresh").hidden = next === "settings";
  $("feedback").hidden = true;
  $("checkupView").hidden = next !== "checkup";
  $("portsView").hidden = next !== "ports";
  $("ports").setAttribute("aria-pressed", String(next === "ports"));
  $("healthView").hidden = next !== "health";
  $("settingsView").hidden = next !== "settings";
  $("cleanup").hidden = next !== "cleanup";
  $("analysis").hidden = next !== "analysis";
  $("insightsView").hidden = next !== "insights";
  $("checkup").setAttribute("aria-pressed", String(next === "checkup"));
  $("health").setAttribute("aria-pressed", String(next === "health"));
  $("settingsBtn").setAttribute("aria-pressed", String(next === "settings"));
  $("insights").setAttribute("aria-pressed", String(next === "insights"));
  $("fileView").hidden = !fileViews[next];
  for (const id of Object.keys(fileViews)) $(id).setAttribute("aria-pressed", String(next === id));
  $("analysisMode").hidden = next !== "analysis";
  $("caches").setAttribute("aria-pressed", String(next === "cleanup"));
  $("space").setAttribute("aria-pressed", String(next === "analysis"));
  $("heading").textContent = fileViews[next] || (next === "checkup" ? tr("空间体检", "Space Checkup") : next === "health" ? tr("系统状态", "System Status") : next === "settings" ? tr("设置", "Settings") : next === "cleanup" ? cacheTitle() : tr("空间分析", "Space Analysis"));
  if (next === "ports") {
    $("heading").textContent = tr("端口管理","Ports");
    return loadPorts();
  }
  if (next === "health") {
    return loadHealthView();
  }
  if (next === "settings") {
    $("status").textContent = tr("本机偏好", "Preferences");
    return loadSettingsView();
  }
  if (next === "checkup") {
    if (!checkupReport) await runCheckup();
    else $("status").textContent = "体检完成 · " + dateTime(checkupReport.scannedAt);
    return;
  }
  if (next === "insights") {
    $("heading").textContent = "深度分析";
    return openInsight(insightMode);
  }
  if (fileViews[next]) return enterFiles();
  if (next === "analysis") {
    if (!breakdown) await analyze();
    else $("status").textContent = analysisStatus();
  } else {
    chosenRows.clear();
    if (breakdown) renderDirectories();
    if (!report) await scan();
    else $("status").textContent = scanStatus();
  }
}

const checkupIcons = {safe:"i-check", docker:"i-docker", aimodels:"i-ai", idecaches:"i-ide", toolchains:"i-cpu", appcaches:"i-globe", installers:"i-pkg", archives:"i-folder", xcode:"i-xcode", residuals:"i-warn", bin:"i-trash", hidden:"i-radar"};

function renderRecentCaches(categories) {
  const banner = $("recentCaches");
  const recent = categories.find(c => c.key === "safe")?.recentCaches || [];
  banner.hidden = !recent.length;
  banner.onclick = null;
  if (!recent.length) return;
  const largest = recent[0];
  const total = format(recent.reduce((sum, g) => sum + g.bytes, 0));
  const names = {go:"Go", npm:"npm", pnpm:"pnpm", pip:"pip", uv:"uv", gradle:"Gradle", cargo:"Cargo", bun:"Bun", xcode:"Xcode", brew:"Homebrew", cocoapods:"CocoaPods"};
  const label = g => tr(g.name, names[g.kind] || g.kind) + " " + format(g.bytes);
  $("recentCacheTitle").textContent = tr("近 7 天更新的缓存", "Caches updated in the last 7 days") + " · " + total;
  $("recentCacheDetail").textContent = label(largest) + tr(" · 近期缓存未计入可核对释放", " · Recent caches are excluded from reclaimable space");
  banner.title = recent.map(label).join("\n");
  const tools = mac && ["go", "npm", "brew"].includes(largest.kind);
  $("recentCacheLink").textContent = tools ? tr("查看工具缓存 ›", "View tool caches ›") : tr("查看开发缓存 ›", "View developer caches ›");
  banner.onclick = () => { if (!busy) return switchView(tools ? "cleanup" : "safe"); };
}

let checkupGrade = "";
let pendingGrade = "";
function gradeLabel(level) {
  if (level === "recommended") return tr("推荐清理", "Recommended");
  if (level === "keep") return tr("建议保留", "Keep");
  return tr("需人工确认", "Review manually");
}

function gradeBytes(categories, level) {
  return categories.reduce((total, cat) => total + (cat[level + "Bytes"] || 0), 0);
}

function renderGrades(categories) {
  const strip = $("gradeStrip");
  strip.hidden = false;
  strip.replaceChildren();
  if (!gradeBytes(categories, checkupGrade)) checkupGrade = "";
  for (const level of ["recommended", "review", "keep"]) {
    const size = gradeBytes(categories, level);
    const button = element("button", "grade " + level);
    button.setAttribute("aria-pressed", String(level === checkupGrade));
    button.disabled = !size;
    button.append(element("span", "", gradeLabel(level)), element("strong", "", format(size)));
    button.title = level === "keep"
      ? tr("只读及受保护的占用，不计入可核对释放", "Protected space, excluded from reclaimable totals")
      : tr("按建议筛选下方分类，再次点击取消筛选", "Filter categories below. Click again to reset.");
    button.onclick = () => {
      if (busy) return;
      checkupGrade = checkupGrade === level ? "" : level;
      renderCheckup(checkupReport);
    };
    strip.append(button);
  }
}

function renderCheckup(data) {
  checkupReport = data;
  showVolume(data.volume);
  const preset = activePresetID === "all" ? null : presetsList.find(p => p.id === activePresetID);
  const visibleCats = preset ? data.categories.filter(c => preset.keys.includes(c.key)) : data.categories;
  renderGrades(visibleCats);
  renderRecentCaches(checkupGrade && checkupGrade !== "keep" ? [] : visibleCats);
  const shownActionable = preset
    ? visibleCats.reduce((sum, c) => sum + (c.infoOnly ? 0 : c.actionableBytes), 0)
    : data.actionableBytes;
  const [aNum, aUnit] = format(shownActionable).split(" ");
  $("checkupActionable").textContent = aNum;
  $("checkupActionableUnit").textContent = aUnit;
  const activeCount = visibleCats.filter(c => !c.infoOnly && c.actionableBytes > 0).length;
  $("checkupActionableSub").textContent = preset
    ? tr("方案「" + preset.name + "」命中 " + activeCount + " 类", "Preset matched " + activeCount + " categories")
    : (activeCount ? tr(activeCount + " 类项目有可核对空间", activeCount + " categories with reviewable space") : tr("各类可清理项目已较为整洁", "All reclaimable categories look clean"));
  if ($("reviewPresetBtn")) {
    $("reviewPresetBtn").disabled = busy || shownActionable <= 0 || !!checkupGrade;
  }

  const [hNum, hUnit] = format(data.hiddenBytes).split(" ");
  $("checkupHidden").textContent = hNum;
  $("checkupHiddenUnit").textContent = hUnit;
  $("checkupHiddenSub").textContent = mac
    ? tr("APFS 可清除、本地备份与回收区", "APFS purgeable, local backups & recovery")
    : tr("DiskKite 回收区待清空占用", "DiskKite Recovery Zone pending items");

  const [fNum, fUnit] = format(data.volume.available).split(" ");
  $("checkupFree").textContent = fNum;
  $("checkupFreeUnit").textContent = fUnit;
  const pct = data.volume.total ? Math.round(100 * data.volume.available / data.volume.total) : 0;
  $("checkupFreeSub").textContent = tr("总容量 " + format(data.volume.total) + " · 剩余 " + pct + "%", "Total " + format(data.volume.total) + " · " + pct + "% free");

  const strip = $("checkupStrip");
  strip.replaceChildren();
  const barItems = visibleCats.filter(c => (c.infoOnly ? c.totalBytes : c.actionableBytes) > 0);
  const barSum = barItems.reduce((sum, c) => sum + (c.infoOnly ? c.totalBytes : c.actionableBytes), 0);
  for (const c of barItems) {
    const val = c.infoOnly ? c.totalBytes : c.actionableBytes;
    const loc = localizeCheckupCard(c);
    const seg = element("span");
    seg.dataset.key = c.key;
    seg.style.flex = String(val / barSum);
    seg.title = loc.title + " · " + format(val);
    strip.append(seg);
  }

  const banner = $("ledgerBanner");
  if (data.ledgerRuns > 0) {
    banner.hidden = false;
    $("ledgerBannerText").textContent = tr(
      "累计已通过 DiskKite 安全释放 " + format(data.ledgerBytes) + " · 共 " + data.ledgerRuns + " 次核对清理",
      "Lifetime safely reclaimed with DiskKite: " + format(data.ledgerBytes) + " across " + data.ledgerRuns + " confirmed runs"
    );
  } else {
    banner.hidden = true;
  }

  const grid = $("checkupCards");
  grid.replaceChildren();
  for (const cat of visibleCats) {
    const val = checkupGrade ? cat[checkupGrade + "Bytes"] : cat.infoOnly ? cat.totalBytes : cat.actionableBytes;
    if (checkupGrade && !val) continue;
    const loc = localizeCheckupCard(cat);
    const card = element("button", "checkup-card");
    card.dataset.key = cat.key;
    const top = element("div", "checkup-card-top");
    const icon = element("span", "icon");
    icon.append(element("i", checkupIcons[cat.key] || "i-storage"));
    const titleBox = element("div", "checkup-card-title");
    titleBox.append(element("b", "", loc.title));
    const badge = element("span", "checkup-card-badge" + (cat.infoOnly ? " info" : ""),
      cat.infoOnly ? tr("诊断 / 暂存", "Info") : val > 0 ? tr("可核对", "Review") : tr("整洁", "Clean"));
    if (checkupGrade) {
      badge.className = "grade-tag " + checkupGrade;
      badge.textContent = gradeLabel(checkupGrade);
    }
    top.append(icon, titleBox, badge);

    const sizeEl = element("div", "checkup-card-size" + (val === 0 ? " zero" : ""), val > 0 ? format(val) : tr("暂无可释放项", "Nothing to reclaim"));
    const subEl = element("div", "checkup-card-sub", !checkupGrade ? loc.subtitle :
      checkupGrade === "keep" ? tr("已排除在可核对释放之外", "Excluded from reclaimable space") :
      checkupGrade === "recommended" ? tr("已找到可核对的依据，操作前请确认", "Check the evidence before removal") :
      tr("请确认依赖和备份需求后再处理", "Check for dependencies or backup needs"));
    const foot = element("div", "checkup-card-foot");
    const extra = !cat.infoOnly && cat.totalBytes > cat.actionableBytes ? tr("总占用 ", "Total ") + format(cat.totalBytes) : "";
    foot.append(element("span", "note", extra), element("span", "", loc.actionLabel + " ›"));

    card.append(top, sizeEl, subEl, foot);
    card.onclick = () => jumpFromCheckup(cat);
    grid.append(card);
  }
  $("checkupSummary").textContent = tr("上次体检 ", "Last checkup ") + dateTime(data.scannedAt, true) + (data.warnings ? " · " + data.warnings + tr(" 处跳过", " skipped") : "");
}

async function jumpFromCheckup(cat) {
  if (busy) return;
  if (cat.targetView === "insights") {
    pendingGrade = checkupGrade;
    return goToInsight(cat.targetMode || insightMode, cat.targetSub);
  }
  return switchView(cat.targetView);
}

async function runCheckup() {
  if (busy) return;
  pendingScan = new AbortController();
  setBusy(true, "正在并行执行空间体检…");
  $("gradeStrip").hidden = true;
  $("recentCaches").hidden = true;
  $("checkupCards").replaceChildren(element("div", "placeholder", "正在汇总开发缓存、容器镜像、AI 模型、Xcode、残留与隐形空间…"));
  try {
    const data = await window.mygo.callWith("Disk.SpaceCheckup", [], {signal: pendingScan.signal});
    renderCheckup(data);
    loadVolumes();
  } catch (error) {
    if (!pendingScan?.signal.aborted) {
      $("checkupCards").replaceChildren(element("div", "placeholder", "体检未完成，点击右上角「重新扫描」重试。"));
      showError(error);
    }
  } finally {
    pendingScan = undefined;
    setBusy(false, checkupReport ? "体检完成 · " + dateTime(checkupReport.scannedAt) : "");
  }
}

async function loadVolumes() {
  try {
    const list = await call("Volumes");
    if (!Array.isArray(list) || !list.length) return;
    volumesList = list;
    const select = $("volumeSelect");
    const previous = activeVolumePath || list[0].path;
    select.replaceChildren();
    for (const v of list) {
      select.add(new Option(v.name, v.path));
    }
    const chosen = list.find(v => v.path === previous) || list[0];
    activeVolumePath = chosen.path;
    select.value = chosen.path;
    const multi = list.length > 1;
    $("volumeName").hidden = multi;
    select.hidden = !multi;
    showSelectedVolume(chosen);
  } catch {}
}

function showSelectedVolume(vol) {
  if (!vol) return;
  activeVolumePath = vol.path;
  $("volumeName").textContent = vol.builtin ? tr(vol.name, "Built-in Disk") : vol.name;
  $("usedLabel").textContent = vol.builtin && mac ? tr("数据卷", "Data Volume") : tr("已用空间", "Used Space");
  $("otherLabel").textContent = vol.builtin && mac ? tr("系统及其他", "System & Other") : tr("保留及其他", "Reserved & Other");
  showVolume({total: vol.total, data: vol.data, available: vol.available});
  $("analyzeVolume").hidden = vol.builtin;
}

$("volumeSelect").onchange = () => {
  const vol = volumesList.find(v => v.path === $("volumeSelect").value);
  if (vol) showSelectedVolume(vol);
};

$("analyzeVolume").onclick = async () => {
  const vol = volumesList.find(v => v.path === activeVolumePath);
  if (!vol || busy) return;
  pickedVolume = vol;
  byApp = false;
  $("byFolder").setAttribute("aria-pressed", "true");
  $("byApp").setAttribute("aria-pressed", "false");
  $("roots").hidden = false;
  $("choose").hidden = false;
  $("apps").hidden = true;
  if (!roots) {
    roots = await call("Locations");
    roots.forEach((root, index) => $("roots").add(new Option(root.name, index)));
  }
  $("roots").querySelector('option[value="volume"]')?.remove();
  $("roots").add(new Option(vol.name + " · 外接卷只读", "volume"));
  $("roots").value = "volume";
  parents.length = 0;
  folderPath = "";
  breakdown = undefined;
  if (view !== "analysis") return switchView("analysis");
  return analyze();
};

function openUpdateDialog(info) {
  if (!info) return;
  $("updateDlgTitle").textContent = info.hasUpdate
    ? tr("发现新版本 v" + info.latest, "Update Available: v" + info.latest)
    : tr("当前已是最新版本 v" + info.current, "Up to Date: v" + info.current);
  $("updateDlgMeta").textContent = tr("当前版本 v" + info.current + (info.latest ? " · 最新版本 v" + info.latest : ""), "Current v" + info.current + (info.latest ? " · Latest v" + info.latest : ""));
  $("updateDlgNotes").textContent = info.notes || tr("暂无发行说明。", "No release notes provided.");
  $("updateDlgProgress").textContent = "";
  $("updateDownloadBtn").hidden = !info.hasUpdate || !info.assetUrl;
  $("updateDownloadBtn").disabled = false;
  $("updateOpenWebBtn").onclick = () => call("OpenReleasePage", info.url || "").catch(showError);
  $("updateDialog").showModal();
}

$("updateDownloadBtn").onclick = async () => {
  $("updateDownloadBtn").disabled = true;
  $("updateDlgProgress").textContent = tr("正在下载安装包并对照 SHA256SUMS.txt 校验…", "Downloading archive and verifying SHA-256 checksum…");
  try {
    const res = await call("DownloadVerifiedUpdate");
    $("updateDlgProgress").textContent = tr(
      "校验通过！已保存到 " + shorten(res.savedPath) + "（SHA-256: " + res.sha256.slice(0, 16) + "…），已在" + fileManager + "中定位。",
      "Verified! Saved to " + shorten(res.savedPath) + " (SHA-256: " + res.sha256.slice(0, 16) + "…) and revealed in " + fileManager + "."
    );
  } catch (err) {
    $("updateDlgProgress").textContent = err?.message || String(err);
    $("updateDownloadBtn").disabled = false;
  }
};

async function checkUpdates(manual = false) {
  const badge = $("versionBadge");
  if (manual && updateInfo?.hasUpdate) {
    openUpdateDialog(updateInfo);
    return;
  }
  if (manual) badge.textContent = "检查中…";
  try {
    const info = await call("CheckUpdate");
    updateInfo = info;
    if (info.hasUpdate) {
      badge.textContent = "有新版 v" + info.latest + " ↗";
      badge.classList.add("has-update");
      badge.title = "点击查看新版说明并校验下载 v" + info.latest;
      if (manual) openUpdateDialog(info);
    } else if (manual) {
      badge.textContent = "已是最新";
      setTimeout(() => { badge.textContent = "v" + info.current; }, 2200);
    }
  } catch {
    if (manual) {
      badge.textContent = "检查失败";
      setTimeout(() => { badge.textContent = "v" + (updateInfo?.current || "1.23.0"); }, 2200);
    }
  }
}

$("versionBadge").onclick = () => checkUpdates(true);
$("checkup").onclick = () => switchView("checkup");
$("health").onclick = () => switchView("health");
$("checkupSpace").onclick = () => switchView("analysis");
$("settingsBtn").onclick = () => switchView("settings");

// --- System Health & Safe Maintenance ---
let healthTimer = null;

function stopHealthTimer() {
  if (healthTimer) {
    clearInterval(healthTimer);
    healthTimer = null;
  }
}

function formatUptime(sec) {
  if (!sec) return "—";
  const d = Math.floor(sec / 86400);
  const h = Math.floor((sec % 86400) / 3600);
  const m = Math.floor((sec % 3600) / 60);
  return d > 0 ? d + "d " + h + "h " + m + "m" : h + "h " + m + "m";
}

function renderHealth(r) {
  $("healthCpu").textContent = Math.round(r.cpu.usedPct || 0);
  const cpuText = (r.cpu.model || r.arch) + " · " + r.cpu.cores + tr(" 核", " cores") + " · " + tr("负载 ", "Load ") + (r.cpu.load1 || 0).toFixed(2);
  $("healthCpuSub").textContent = cpuText;
  $("healthCpuSub").title = cpuText;

  $("healthMem").textContent = Math.round(r.memory.usedPct || 0);
  const pressureLabel = r.memory.pressure === "high" ? tr("高压力", "High") : r.memory.pressure === "elevated" ? tr("偏高", "Elevated") : tr("正常", "Normal");
  const memText = r.memory.totalBytes
    ? format(r.memory.usedBytes) + " / " + format(r.memory.totalBytes) + " · " + pressureLabel
    : pressureLabel;
  $("healthMemSub").textContent = memText;
  $("healthMemSub").title = memText;

  if (r.volume && r.volume.total > 0) {
    const [dNum, dUnit] = format(r.volume.available).split(" ");
    $("healthDisk").textContent = dNum;
    $("healthDiskUnit").textContent = dUnit;
    const diskText = tr("总容量 ", "Total ") + format(r.volume.total);
    $("healthDiskSub").textContent = diskText;
    $("healthDiskSub").title = diskText;
  }

  if (r.battery && r.battery.present) {
    $("healthBatt").textContent = String(r.battery.percent);
    $("healthBattUnit").textContent = "%";
    const stateLabel = {
      charged: tr("已充满", "Charged"),
      charging: tr("充电中", "Charging"),
      discharging: tr("电池供电", "Battery")
    }[r.battery.state] || r.battery.state;
    const parts = [];
    if (r.battery.maxCapacity) parts.push(tr("最大容量 ", "Max ") + r.battery.maxCapacity + "%");
    if (r.battery.cycles) parts.push(r.battery.cycles + tr(" 次", " cyc"));
    if (stateLabel) parts.push(stateLabel);
    const battText = parts.join(" · ");
    $("healthBattSub").textContent = battText;
    $("healthBattSub").title = battText;
  } else {
    $("healthBatt").textContent = "AC";
    $("healthBattUnit").textContent = "";
    $("healthBattSub").textContent = tr("无内置电池 / 外接电源", "No internal battery / AC");
  }

  const maintBox = $("healthMaintenance");
  maintBox.replaceChildren();
  if (!r.maintenance || !r.maintenance.length) {
    maintBox.append(element("div", "placeholder", tr("当前平台暂无额外维护动作。", "No maintenance actions on this platform.")));
  } else {
    for (const m of r.maintenance) {
      const card = element("div", "maint-card");
      const top = element("div", "maint-card-top");
      top.append(element("strong", "", m.title), element("span", "status-pill " + (m.canRun ? "ok" : ""), m.canRun ? tr("用户级安全执行", "Safe user action") : tr("需终端管理员", "Terminal sudo")));
      const desc = element("div", "note", m.detail);
      const cmd = element("div", "maint-cmd", m.command);
      const actions = element("div", "maint-actions");
      const copyBtn = element("button", "subtle cmdCopy", tr("复制命令", "Copy Command"));
      copyBtn.onclick = () => {
        navigator.clipboard?.writeText(m.command);
        copyBtn.textContent = tr("已复制", "Copied");
        setTimeout(() => { copyBtn.textContent = tr("复制命令", "Copy Command"); }, 1600);
      };
      actions.append(copyBtn);
      if (m.canRun) {
        const runBtn = element("button", "primary", tr("立即执行", "Run Now"));
        runBtn.onclick = async () => {
          runBtn.disabled = true;
          try {
            const res = await call("RunMaintenance", m.key);
            $("status").textContent = res.message;
          } catch (error) { showError(error); }
          finally { runBtn.disabled = false; }
        };
        actions.append(runBtn);
      }
      card.append(top, desc, cmd, actions);
      maintBox.append(card);
    }
  }

  const agentsBox = $("healthAgents");
  agentsBox.replaceChildren();
  $("healthAgentsSection").hidden = !mac;
  if (mac) {
    if (!r.launchAgents || !r.launchAgents.length) {
      agentsBox.append(element("div", "setting-row", tr("未发现用户级 LaunchAgents。", "No user LaunchAgents found.")));
    } else {
      for (const a of r.launchAgents) {
        const row = element("div", "setting-row");
        const info = element("div", "setting-info");
        info.append(element("strong", "", a.label), element("span", "note", a.program || shorten(a.path)));
        const right = element("div", "setting-actions");
        right.append(element("span", "status-pill " + (a.disabled ? "" : a.runAtLoad ? "ok" : ""), a.disabled ? tr("已禁用", "Disabled") : a.runAtLoad ? tr("登录自启", "RunAtLoad") : tr("按需触发", "On Demand")));
        right.append(revealButton(a.path));
        row.append(info, right);
        agentsBox.append(row);
      }
    }
  }
  $("healthSummary").textContent = r.osVersion + " (" + r.arch + ") · " + tr("已运行 ", "Uptime ") + formatUptime(r.uptimeSeconds) + " · " + dateTime(r.collectedAt, true);
}

async function loadHealthView(silent = false) {
  if (!silent) setBusy(true, tr("读取系统状态…", "Reading system status…"));
  try {
    const r = await call("SystemHealth");
    renderHealth(r);
  } catch (error) {
    if (!silent) showError(error);
  } finally {
    if (!silent) setBusy(false, tr("实时只读监控", "Live read-only"));
  }
  if ($("healthAuto")?.checked && view === "health" && !healthTimer) {
    healthTimer = setInterval(() => { if (view === "health" && !busy) loadHealthView(true); }, 3000);
  }
}
$("healthAuto").onchange = () => {
  stopHealthTimer();
  if ($("healthAuto").checked && view === "health") {
    healthTimer = setInterval(() => { if (view === "health" && !busy) loadHealthView(true); }, 3000);
  }
};

// --- Cleanup History Ledger ---
function renderLedgerDialog(r) {
  $("ledgerSummary").textContent = r.runs
    ? tr("累计安全释放 " + format(r.totalBytes) + " · 共 " + r.runs + " 次操作 / " + r.totalCount + " 项", "Lifetime freed " + format(r.totalBytes) + " across " + r.runs + " runs (" + r.totalCount + " items)")
    : tr("尚无清理记录。所有经确认执行的清理批次都会记录在本机 ~/.diskkite/ledger.jsonl。", "No cleanup records yet. Confirmed cleanups are logged locally to ~/.diskkite/ledger.jsonl.");
  const list = $("ledgerList");
  list.replaceChildren();
  $("clearLedgerDlgBtn").disabled = !r.runs;
  if (!r.entries || !r.entries.length) {
    list.append(element("div", "placeholder", tr("暂无清理流水记录。", "No ledger entries yet.")));
    return;
  }
  for (const e of r.entries) {
    const row = element("div", "row");
    const info = element("div", "identity");
    const nameLine = element("span", "name");
    nameLine.append(element("span", "tagPill", e.module + " · " + e.action), e.summary);
    info.append(nameLine, element("span", "path", dateTime(e.timestamp, true) + " · " + e.count + tr(" 项", " items")));
    row.append(info, element("span", "value", format(e.bytes)));
    list.append(row);
  }
}

async function openLedgerDialog() {
  try {
    renderLedgerDialog(await call("CleanupLedger"));
    $("ledgerDialog").showModal();
  } catch (error) { showError(error); }
}
async function clearLedgerAction() {
  try {
    const cleared = await call("ClearLedger");
    if (cleared) {
      if ($("ledgerDialog").open) renderLedgerDialog(await call("CleanupLedger"));
      if (view === "settings") loadSettingsView();
      if (checkupReport) { checkupReport.ledgerBytes = 0; checkupReport.ledgerRuns = 0; if (view === "checkup") renderCheckup(checkupReport); }
    }
  } catch (error) { showError(error); }
}
$("openLedgerBtn").onclick = openLedgerDialog;
$("setViewLedger").onclick = openLedgerDialog;
$("setClearLedger").onclick = clearLedgerAction;
$("clearLedgerDlgBtn").onclick = clearLedgerAction;

// --- Quick Look Helper (macOS) ---
let hoveredQuickLookPath = "";
function quickLookButton(path) {
  const btn = element("button", "ql-btn");
  btn.append(element("i", "i-eye"));
  btn.title = tr("快速预览（空格键）", "Quick Look (Space)");
  btn.setAttribute("aria-label", tr("快速预览 ", "Quick Look ") + path);
  btn.onclick = e => {
    e.stopPropagation();
    call("QuickLook", path).catch(showError);
  };
  return btn;
}
function attachQuickLook(row, path) {
  if (!mac || !path) return;
  row.dataset.qlPath = path;
  row.addEventListener("mouseenter", () => { hoveredQuickLookPath = path; });
  row.addEventListener("mouseleave", () => { if (hoveredQuickLookPath === path) hoveredQuickLookPath = ""; });
}

function applySettings(s, rerender = false) {
  appSettings = {...appSettings, ...s};
  if (appSettings.theme === "light" || appSettings.theme === "dark") {
    document.documentElement.dataset.theme = appSettings.theme;
  } else {
    delete document.documentElement.dataset.theme;
  }
  // Sync default thresholds into respective views when loaded
  if (typeof devAge !== "undefined") {
    devAge = appSettings.developerDays;
    for (const button of $("devAges").children) {
      button.setAttribute("aria-pressed", String(button.id === "dev" + devAge));
    }
  }
  if (typeof projectDays !== "undefined") {
    projectDays = appSettings.projectDays;
    for (const button of $("projectAges").children) {
      button.setAttribute("aria-pressed", String(Number(button.dataset.days) === projectDays));
    }
  }
  if ($("largeMinimum")) $("largeMinimum").value = String(appSettings.largeMinMiB);
  if (typeof applyLanguage === "function") applyLanguage(appSettings.language || "zh");
  renderSettingsControls();
  if (rerender) {
    if (lastVolume) showVolume(lastVolume);
    if (checkupReport && view === "checkup") renderCheckup(checkupReport);
    if (view === "settings") loadSettingsView();
  }
}

function renderSettingsControls() {
  for (const button of $("setLang").children) {
    button.setAttribute("aria-pressed", String(button.dataset.value === (appSettings.language || "zh")));
  }
  for (const button of $("setTheme").children) {
    button.setAttribute("aria-pressed", String(button.dataset.value === appSettings.theme));
  }
  for (const button of $("setUnit").children) {
    button.setAttribute("aria-pressed", String(button.dataset.value === appSettings.unit));
  }
  for (const button of $("setDevDays").children) {
    button.setAttribute("aria-pressed", String(Number(button.dataset.value) === appSettings.developerDays));
  }
  for (const button of $("setProjDays").children) {
    button.setAttribute("aria-pressed", String(Number(button.dataset.value) === appSettings.projectDays));
  }
  $("setStartView").value = appSettings.startView;
  $("setShowMenuBar").checked = appSettings.showMenuBar !== false;
  $("setCloseToTray").checked = !!appSettings.closeToTray;
  $("setCloseToTray").disabled = !$("setShowMenuBar").checked;
  $("setLargeMin").value = String(appSettings.largeMinMiB);
  $("setAutoUpdate").checked = !!appSettings.autoCheckUpdates;
}

async function saveSettingsPatch(patch) {
  const next = {...appSettings, ...patch};
  try {
    const saved = await call("SaveSettings", next);
    applySettings(saved, true);
    $("settingsSaved").textContent = tr("已保存设置 · ", "Settings saved · ") + dateTime(Date.now(), true);
  } catch (error) {
    showError(error);
    renderSettingsControls();
  }
}

async function loadSettingsView() {
  renderSettingsControls();
  $("setFdaRow").hidden = !mac;
  $("setGuardSection").hidden = !mac;
  $("setRevealConfig").textContent = "在" + fileManager + "中显示";
  try {
    const status = await call("LocalData");
    const protectedList = await call("ProtectedPaths").catch(() => []);
    const ledger = await call("CleanupLedger").catch(() => ({totalBytes: 0, runs: 0}));
    $("setAboutVersion").textContent = "DiskKite v" + status.version;
    $("setExclusionsSummary").textContent = "用于「大文件」和「重复文件」，当前 " + status.exclusionCount + " 条规则";
    $("setProtectedSummary").textContent = "在项目清理、AI 模型、IDE 缓存、工具链、应用缓存、安装包、Xcode 和疑似残留中锁定保护，当前 " + protectedList.length + " 条路径";
    $("setConfigDetail").textContent = shorten(status.configDir) + " · 占用 " + format(status.configBytes) +
      " · 容量历史 " + status.historyCount + " 条 · 趋势基准 " + status.growthCount + " 份";
    $("setClearHistory").disabled = status.historyCount === 0;
    $("setLedgerDetail").textContent = ledger.runs
      ? tr("累计安全释放 " + format(ledger.totalBytes) + " · 共 " + ledger.runs + " 次记录", "Reclaimed " + format(ledger.totalBytes) + " across " + ledger.runs + " runs")
      : "~/.diskkite/ledger.jsonl · " + tr("暂无记录", "No records yet");
    $("setClearLedger").disabled = ledger.runs === 0;
    $("setRecoveryDetail").textContent = shorten(status.recoveryDir) + " · 当前占用 " + format(status.recoveryBytes);
    if (mac) {
      const guard = await call("GuardStatus").catch(() => null);
      if (guard) renderGuardControls(guard);
      const ok = status.fullDiskAccess === "granted";
      $("setFdaBadge").textContent = ok ? "已授权" : "部分受限";
      $("setFdaBadge").className = "status-pill " + (ok ? "ok" : "warn");
      $("setFdaDetail").textContent = ok
        ? "可读取系统废纸篓与应用容器，获得完整统计结果。"
        : "目前无法读取系统废纸篓等受保护目录，授权后可显示完整隐形空间与应用占用。";
    }
  } catch (error) {
    showError(error);
  }
}

function renderGuardControls(guard) {
  $("setGuardEnabled").checked = !!guard.config.enabled;
  for (const btn of $("setGuardInterval").children) {
    btn.setAttribute("aria-pressed", String(btn.dataset.value === guard.config.interval));
  }
  $("setGuardLow").value = String(guard.config.lowFreeGiB || 20);
  $("setGuardSpike").value = String(guard.config.spikeWarnGiB || 10);
  $("setGuardLastRun").textContent = guard.lastRunAt
    ? tr("上次守护快照 ", "Last snapshot ") + dateTime(guard.lastRunAt, true) + (guard.lastAlert ? " · " + guard.lastAlert : tr(" · 状态正常", " · OK"))
    : tr("尚未运行（开启后按周期静默记录空间快照）", "Not yet run");
}

async function saveGuardConfig(patch = {}) {
  const activeInterval = Array.from($("setGuardInterval").children).find(b => b.getAttribute("aria-pressed") === "true")?.dataset.value || "daily";
  const cfg = {
    enabled: $("setGuardEnabled").checked,
    interval: activeInterval,
    lowFreeGiB: Number($("setGuardLow").value) || 20,
    spikeWarnGiB: Number($("setGuardSpike").value) || 10,
    ...patch
  };
  try {
    const st = await call("ConfigureGuard", cfg);
    renderGuardControls(st);
    $("settingsSaved").textContent = st.config.enabled ? tr("已启用 LaunchAgent 后台守护", "LaunchAgent guard enabled") : tr("已停用 LaunchAgent 后台守护", "LaunchAgent guard disabled");
  } catch (error) {
    showError(error);
    loadSettingsView();
  }
}
$("setGuardEnabled").onchange = () => saveGuardConfig();
for (const btn of $("setGuardInterval").children) {
  btn.onclick = () => saveGuardConfig({interval: btn.dataset.value});
}
$("setGuardLow").onchange = () => saveGuardConfig();
$("setGuardSpike").onchange = () => saveGuardConfig();
$("setRunGuardNow").onclick = async () => {
  $("setRunGuardNow").disabled = true;
  try {
    const st = await call("RunGuardCheck", Number($("setGuardLow").value) || 20, Number($("setGuardSpike").value) || 10, true);
    renderGuardControls(st);
    $("settingsSaved").textContent = tr("已完成一次空间守护快照", "Guard snapshot recorded");
  } catch (error) { showError(error); }
  finally { $("setRunGuardNow").disabled = false; }
};

for (const button of $("setLang").children) {
  button.onclick = () => saveSettingsPatch({language: button.dataset.value});
}
for (const button of $("setTheme").children) {
  button.onclick = () => saveSettingsPatch({theme: button.dataset.value});
}
for (const button of $("setUnit").children) {
  button.onclick = () => saveSettingsPatch({unit: button.dataset.value});
}
for (const button of $("setDevDays").children) {
  button.onclick = () => saveSettingsPatch({developerDays: Number(button.dataset.value)});
}
for (const button of $("setProjDays").children) {
  button.onclick = () => saveSettingsPatch({projectDays: Number(button.dataset.value)});
}
$("setStartView").onchange = () => saveSettingsPatch({startView: $("setStartView").value});
$("setShowMenuBar").onchange = () => saveSettingsPatch({showMenuBar: $("setShowMenuBar").checked, closeToTray: $("setShowMenuBar").checked && $("setCloseToTray").checked});
$("setCloseToTray").onchange = () => saveSettingsPatch({closeToTray: $("setCloseToTray").checked});
$("setLargeMin").onchange = () => saveSettingsPatch({largeMinMiB: Number($("setLargeMin").value)});
$("setAutoUpdate").onchange = () => saveSettingsPatch({autoCheckUpdates: $("setAutoUpdate").checked});
$("setEditExclusions").onclick = () => $("excludeButton").click();
$("setOpenPrivacy").onclick = () => call("OpenPrivacySettings").catch(showError);
$("setRevealConfig").onclick = () => call("RevealLocalData").catch(showError);
$("setOpenBin").onclick = () => switchView("bin");
$("setClearHistory").onclick = async () => {
  try {
    const cleared = await call("ClearSpaceHistory");
    if (cleared) await loadSettingsView();
  } catch (error) { showError(error); }
};
$("setCheckUpdate").onclick = async () => {
  $("setUpdateStatus").textContent = "正在查询 GitHub Releases…";
  await checkUpdates(true);
  if (updateInfo?.hasUpdate) {
    $("setUpdateStatus").textContent = "发现新版本 v" + updateInfo.latest + "，点击右上角或左侧版本标签前往下载。";
  } else if (updateInfo) {
    $("setUpdateStatus").textContent = "当前已是最新版本 v" + updateInfo.current + "。";
  } else {
    $("setUpdateStatus").textContent = "检查失败，请确认网络连接后重试。";
  }
};
$("setDocGuide").onclick = () => call("OpenDocs", "guide").catch(showError);
$("setDocIssues").onclick = () => call("OpenDocs", "issues").catch(showError);
$("setReset").onclick = async () => {
  try {
    const reset = await call("ResetSettings");
    applySettings(reset, true);
    $("settingsSaved").textContent = "已恢复默认设置";
  } catch (error) { showError(error); }
};

async function exportCheckup(fmt) {
  if (busy) return;
  setBusy(true, "导出体检报告…");
  try {
    const saved = await call("ExportCheckupReport", fmt);
    if (saved) {
      $("resultTitle").textContent = "已导出空间体检报告";
      $("delta").textContent = fmt === "json" ? "脱敏 JSON 报告（不含文件路径）" : "脱敏 Markdown 报告（不含文件路径）";
      $("results").replaceChildren(element("p", "", saved));
      $("receipt").showModal();
    }
  } catch (error) {
    showError(error);
  } finally {
    setBusy(false, checkupReport ? "体检完成 · " + dateTime(checkupReport.scannedAt) : "");
  }
}
$("exportCheckupMd").onclick = () => exportCheckup("markdown");
$("exportCheckupJson").onclick = () => exportCheckup("json");

let referenceMode = false;
function renderProtectedDialog(paths) {
  const list = $("protectedList");
  list.replaceChildren();
  if (!paths.length) {
    list.append(element("div", "placeholder", referenceMode ? tr("暂无额外目录，仍会检查常用项目目录。","No additional roots. Common project folders are still checked.") : "尚未添加永久保护路径。点击下方「添加目录…」保护重要目录。"));
    return;
  }
  for (const p of paths) {
    const row = element("div", "row");
    const info = element("div", "identity");
    info.append(element("span", "name", p.split(separator).pop() || p), element("span", "path", shorten(p)));
    info.title = p;
    const rm = element("button", "subtle", "移除");
    rm.onclick = async () => {
      try {
        const next = await call(referenceMode ? "RemoveReferenceRoot" : "RemoveProtectedPath", p);
        renderProtectedDialog(next);
        if (view === "settings") loadSettingsView();
      } catch (error) { showError(error); }
    };
    row.append(info, rm);
    list.append(row);
  }
}

$("setManageProtected").onclick = () => openPathsDialog(false);
$("setReferenceRoots").onclick = () => openPathsDialog(true);
async function openPathsDialog(refs) {
  try {
    const paths = await call(refs ? "ReferenceRoots" : "ProtectedPaths");
    referenceMode = refs;
    $("protectedTitle").textContent = refs ? tr("项目引用目录","Project reference folders") : tr("永久保护路径","Protected paths");
    $("protectedDialog").querySelector(".note").textContent = refs ?
      tr("最多添加 12 个代码目录。只读取项目声明和虚拟环境路径，不会执行项目代码。移除目录只会停止额外检查。","Add up to 12 code folders. Only manifests and environment paths are inspected. Removing a folder stops the extra checks.") :
      tr("已保护的目录及其子目录会在清理时自动锁定。","Protected folders and their contents are locked during cleanup.");
    renderProtectedDialog(paths);
    $("protectedDialog").showModal();
  } catch (error) { showError(error); }
};
$("addProtectedBtn").onclick = async () => {
  try {
    const next = await call(referenceMode ? "ChooseReferenceRoot" : "ChooseProtectedPath");
    renderProtectedDialog(next);
    if (view === "settings") loadSettingsView();
  } catch (error) { showError(error); }
};

// Command Palette (⌘K / Ctrl+K) & Global Shortcuts
let paletteItems = [];
let paletteIndex = 0;

function buildPaletteEntries() {
  const en = appSettings.language === "en";
  const list = [
    {title: en ? "Space Checkup" : "空间体检", hint: "Overview", run: () => switchView("checkup")},
    {title: en ? "Ports" : "端口管理", hint:"TCP / UDP / PID", run: () => switchView("ports")},
    {title: en ? "System Status & Maintenance" : "系统状态与安全维护", hint: "CPU / RAM / Battery / LaunchAgents", run: () => switchView("health")},
    {title: en ? "Space Analysis" : "空间分析", hint: "Treemap & File Types", run: () => switchView("analysis")},
    {title: en ? "Large Files" : "大文件", hint: "Filter & Recovery", run: () => switchView("large")},
    {title: en ? "Safe Cleanup (Dev Caches)" : "安全清理 · 开发工具缓存", hint: "Go / npm / pnpm / Bun / uv / Cargo", run: () => switchView("safe")},
    {title: en ? "Tool Caches" : cacheTitle(), hint: "Direct / Read-only", run: () => switchView("cleanup")},
    {title: en ? "Recovery Zone" : "回收区", hint: "Batch Restore", run: () => switchView("bin")},
    {title: en ? "Deep Analysis → Duplicates" : "深度分析 → 重复文件", hint: "SHA-256 & APFS Dedup", run: () => goToInsight("duplicates")},
    {title: en ? "Deep Analysis → Projects" : "深度分析 → 项目清理", hint: "node_modules / .next / target / Pods", run: () => goToInsight("projects")},
    {title: en ? "Deep Analysis → Git Worktrees" : "深度分析 → Git 工作树", hint: "Repo & Workspace", run: () => goToInsight("worktrees")},
    {title: en ? "Deep Analysis → AI Models & Agents" : "深度分析 → AI 模型与本地 Agent", hint: "Ollama / HF / Codex / Claude / Cursor / OpenCode / Worktree Desk", run: () => goToInsight("aimodels")},
    {title: en ? "Deep Analysis → Containers" : "深度分析 → 容器镜像", hint: "OrbStack / Docker / Colima / Podman", run: () => goToInsight("docker")},
    {title: en ? "Deep Analysis → IDE & Test Tools" : "深度分析 → IDE 与测试工具缓存", hint: "JetBrains / Playwright / VS Code / Gradle / Android", run: () => goToInsight("idecaches")},
    {title: en ? "Deep Analysis → Runtime Toolchains" : "深度分析 → 工具链历史版本", hint: "nvm / fnm / pyenv / uv / rustup / Go / Homebrew", run: () => goToInsight("toolchains")},
    {title: en ? "Deep Analysis → Browser, Messenger & iCloud" : "深度分析 → 浏览器、通讯与 iCloud 缓存", hint: "Chrome / Arc / WeChat / Slack / Logs / iCloud", run: () => goToInsight("appcaches")},
    {title: en ? "Deep Analysis → Leftover Installers" : "深度分析 → 遗留安装包", hint: ".dmg / .pkg / .iso / .xip", run: () => goToInsight("installers")},
    {title: en ? "Deep Analysis → Unpacked Archives & VMs" : "深度分析 → 已解压压缩包与虚拟磁盘", hint: ".zip / .tar.gz / .vmdk / .qcow2", run: () => goToInsight("archives")},
    {title: en ? "Deep Analysis → Multi-Snapshot Timeline" : "深度分析 → 多快照时间轴对比", hint: "Compare any 2 snapshots", run: () => goToInsight("history", "timeline")},
    {title: en ? "Deep Analysis → Leftovers" : "深度分析 → 疑似残留", hint: "Uninstalled Apps", run: () => goToInsight("residuals")},
    {title: en ? "Deep Analysis → Space Trends" : "深度分析 → 空间趋势", hint: "Growth & History", run: () => goToInsight("history")},
    {title: en ? "Cleanup History Ledger" : "查看清理历史账单", hint: "Lifetime Reclaimed", run: () => openLedgerDialog()},
    {title: en ? "Settings" : "偏好设置", hint: "⌘,", run: () => switchView("settings")},
    {title: en ? "Export Checkup Report (Markdown)" : "导出空间体检报告 (Markdown)", hint: "Sanitized", run: () => exportCheckup("markdown")},
    {title: en ? "Toggle Light / Dark Theme" : "切换浅色 / 深色主题", hint: "Appearance", run: () => saveSettingsPatch({theme: appSettings.theme === "dark" ? "light" : "dark"})},
    {title: en ? "Toggle Chinese / English" : "切换中英文界面 (zh / en)", hint: "Language", run: () => saveSettingsPatch({language: appSettings.language === "en" ? "zh" : "en"})}
  ];
  if (mac) {
    list.splice(12, 0,
      {title: en ? "Deep Analysis → Xcode" : "深度分析 → Xcode", hint: "DerivedData / Archives / Simulators", run: () => goToInsight("xcode")},
      {title: en ? "Deep Analysis → APFS Hidden Space" : "深度分析 → APFS 隐形空间诊断", hint: "Purgeable / Snapshots / Backups", run: () => goToInsight("history", "hidden")}
    );
  }
  for (const v of volumesList) {
    if (!v.builtin) {
      list.push({title: (en ? "Analyze Volume: " : "分析外接卷：") + v.name, hint: format(v.available) + " 可用", run: () => {
        showSelectedVolume(v);
        $("volumeSelect").value = v.path;
        return $("analyzeVolume").click();
      }});
    }
  }
  return list;
}

function renderPalette() {
  const q = $("paletteInput").value.trim().toLowerCase();
  paletteItems = buildPaletteEntries().filter(item =>
    !q || item.title.toLowerCase().includes(q) || item.hint.toLowerCase().includes(q)
  );
  paletteIndex = Math.min(paletteIndex, Math.max(0, paletteItems.length - 1));
  const box = $("paletteList");
  box.replaceChildren();
  if (!paletteItems.length) {
    box.append(element("div", "placeholder", "无匹配命令"));
    return;
  }
  paletteItems.forEach((item, idx) => {
    const btn = element("button", "palette-item" + (idx === paletteIndex ? " active" : ""));
    btn.append(element("span", "", item.title), element("span", "", item.hint));
    btn.onclick = () => {
      $("paletteDialog").close();
      item.run();
    };
    box.append(btn);
  });
}

function openPalette() {
  if (busy) return;
  const dlg = $("paletteDialog");
  if (dlg.open) { dlg.close(); return; }
  $("paletteInput").value = "";
  paletteIndex = 0;
  renderPalette();
  dlg.showModal();
  $("paletteInput").focus();
}

$("paletteInput").oninput = () => { paletteIndex = 0; renderPalette(); };
$("paletteInput").onkeydown = e => {
  if (e.key === "ArrowDown") {
    e.preventDefault();
    paletteIndex = (paletteIndex + 1) % Math.max(1, paletteItems.length);
    renderPalette();
  } else if (e.key === "ArrowUp") {
    e.preventDefault();
    paletteIndex = (paletteIndex - 1 + Math.max(1, paletteItems.length)) % Math.max(1, paletteItems.length);
    renderPalette();
  } else if (e.key === "Enter" && paletteItems[paletteIndex]) {
    e.preventDefault();
    const run = paletteItems[paletteIndex].run;
    $("paletteDialog").close();
    run();
  }
};
$("paletteDialog").onclick = e => { if (e.target === $("paletteDialog")) $("paletteDialog").close(); };

document.addEventListener("keydown", e => {
  const mod = e.metaKey || e.ctrlKey;
  if (mod && e.key.toLowerCase() === "k") {
    e.preventDefault();
    openPalette();
  } else if (mod && e.key === ",") {
    e.preventDefault();
    if (!busy) switchView("settings");
  } else if (mod && e.key.toLowerCase() === "r") {
    e.preventDefault();
    if (!busy && !$("refresh").hidden) $("refresh").click();
  } else if (e.key === "Escape" && pendingScan && !document.querySelector("dialog[open]")) {
    pendingScan.abort();
  } else if (e.key === " " && mac && hoveredQuickLookPath && !document.querySelector("dialog[open]") && !/INPUT|TEXTAREA|SELECT|BUTTON/.test(document.activeElement?.tagName || "")) {
    e.preventDefault();
    call("QuickLook", hoveredQuickLookPath).catch(showError);
  }
});

async function clean() {
  if (busy || !selected.size) return;
  setBusy(true, "正在核对所选缓存…");
  try {
    const receipt = await call("Clean", Array.from(selected));
    if (receipt.cancelled) return;
    breakdown = undefined;
    parents.length = 0;
    folderPath = "";
    const change = receipt.after.available - receipt.before.available;
    $("resultTitle").textContent = "清理结果";
    $("delta").textContent = receipt.warning || "内置盘可用空间" +
      (change >= 0 ? "增加 " : "减少 ") + format(Math.abs(change));
    $("results").replaceChildren(element("p", "note", "操作完成于 " + dateTime(receipt.completedAt, true)));
    for (const row of receipt.results) {
      $("results").append(element("p", row.incomplete ? "warning" : "", row.name + " · " + row.detail));
    }
    $("receipt").showModal();
    await scan();
  } catch (error) {
    await scan();
    showError(error);
  } finally {
    setBusy(false, scanStatus());
  }
}

$("done").onclick = () => $("receipt").close();
$("review").onclick = previewSelection;
$("cancelReview").onclick = () => $("manifest").close();
$("trash").onclick = trashSelection;
$("manifestAll").onchange = () => {
  chosenFiles.clear();
  if ($("manifestAll").checked) for (const file of manifest) chosenFiles.add(file.id);
  for (const check of $("manifestFiles").querySelectorAll("input")) check.checked = chosenFiles.has(check.value);
  updateManifest();
};
function renderFilter() {
  const button = $("eligibleOnly");
  button.setAttribute("aria-pressed", String(onlyEligible));
  button.title = onlyEligible ? "显示全部项目" : readOnly() ? "仅显示含旧缓存的项目" : "仅显示含可删除文件的项目";
  button.replaceChildren(onlyEligible ? (readOnly() ? "仅看缓存" : "仅看可删") : "智能分析", element("i", "i-chevron"));
}
$("eligibleOnly").onclick = () => {
  onlyEligible = !onlyEligible;
  renderFilter();
  renderDirectories();
};
$("analysisAll").onchange = () => {
  if (busy || readOnly()) return;
  const checked = $("analysisAll").checked;
  const choices = matchingRows.filter(item => item.advice?.id);
  for (const item of choices) {
    if (checked) chosenRows.add(item.advice.id);
    else chosenRows.delete(item.advice.id);
  }
  for (const input of $("directories").querySelectorAll("input[type=checkbox]")) {
    input.checked = checked;
    input.indeterminate = false;
  }
  updateReview();
};
$("clean").onclick = clean;
$("all").onchange = () => {
  const checked = $("all").checked;
  selected.clear();
  for (const input of $("items").querySelectorAll("input:not(:disabled)")) {
    input.checked = checked;
    if (checked) selected.add(input.value);
  }
  updateSelection();
};
$("caches").onclick = () => switchView("cleanup");
$("space").onclick = () => switchView("analysis");
$("refresh").onclick = () => {
  if (view === "checkup") return runCheckup();
  if (view === "ports") return loadPorts();
  if (view === "health") return loadHealthView();
  if (view === "insights") return loadInsight();
  if (fileViews[view]) return loadFiles();
  if (view === "cleanup") return scan();
  analysisCache.clear();
  for (const parent of parents) parent.breakdown = undefined;
  return analyze({force: true});
};
$("stop").onclick = () => pendingScan?.abort();
function resetAnalysis() {
  parents.length = 0;
  folderPath = "";
  analyze();
}
function changeMode(appMode) {
  if (byApp === appMode && nextMode === undefined) return;
  if (busy) {
    nextMode = appMode;
    pendingScan?.abort();
    return;
  }
  nextMode = undefined;
  if (byApp === appMode) return;
  byApp = appMode;
  $("byFolder").setAttribute("aria-pressed", String(!byApp));
  $("byApp").setAttribute("aria-pressed", String(byApp));
  $("roots").hidden = byApp;
  $("choose").hidden = byApp;
  $("apps").hidden = !byApp;
  resetAnalysis();
}
$("byFolder").onclick = () => changeMode(false);
$("byApp").onclick = () => changeMode(true);
$("roots").onchange = resetAnalysis;
$("choose").onclick = async () => {
  if (busy) return;
  setBusy(true, "选择目录…");
  let folder;
  try {
    folder = await call("ChooseFolder");
  } catch (error) {
    showError(error);
  } finally {
    setBusy(false, analysisStatus());
  }
  if (!folder?.path) return;
  pickedRoot = folder;
  $("roots").querySelector('option[value="chosen"]')?.remove();
  $("roots").add(new Option(folder.name, "chosen"));
  $("roots").value = "chosen";
  resetAnalysis();
};
$("apps").onchange = resetAnalysis;
$("back").onclick = () => {
  if (byApp && !folderPath) {
    $("apps").value = "";
    resetAnalysis();
    return;
  }
  const previous = parents.pop();
  folderPath = previous?.folderPath || "";
  analyze(previous);
};
$("query").oninput = () => browsingApps() ? renderCatalog() : renderDirectories();
$("query").onkeydown = event => {
  if (event.key === "Enter" && browsingApps()) document.querySelector(".app-entry")?.click();
};
sortButtons("cleanup");
sortButtons("analysis");
matchMedia("(prefers-color-scheme: dark)").addEventListener("change", () => call("Volume").then(showVolume).catch(showError));
async function start() {
  const platform = await call("Platform");
  osPlatform = platform;
  mac = platform === "darwin";
  if (platform === "windows") separator = "\\";
  fileManager = mac ? "访达" : platform === "windows" ? "文件资源管理器" : "文件管理器";
  const reveal = "在" + fileManager + "中显示当前目录";
  $("showRoot").title = reveal;
  $("showRoot").setAttribute("aria-label", reveal);
  $("xcode").hidden = !mac;
  $("trendHidden").hidden = false;
  if (osPlatform === "linux" && $("cloneCopies")) {
    $("cloneCopies").textContent = tr("CoW 无损去重…", "CoW Deduplicate…");
  }
  call("AppVersion").then(v => { $("versionBadge").textContent = "v" + v; }).catch(() => {});
  try {
    applySettings(await call("Settings"), false);
  } catch {}
  loadVolumes();
  loadPresets();
  if (window.mygo?.on) {
    window.mygo.on("diskkite:navigate", target => { if (target) switchView(target); });
  }
  if (appSettings.autoCheckUpdates) checkUpdates(false);
  if (!mac) {
    document.body.classList.add("portable");
    $("volumeName").textContent = "个人目录所在卷";
    $("usedLabel").textContent = "已用空间";
    $("otherLabel").textContent = "保留及其他";
    $("caches").replaceChildren(element("i", "i-clean"), cacheTitle());
    $("estimateLabel").textContent = "已识别缓存";
    $("allLabel").textContent = "缓存来源";
    $("clean").hidden = $("all").hidden = true;
  }
  const initial = appSettings.startView || "checkup";
  if (initial !== "checkup") return switchView(initial);
  return runCheckup();
}
