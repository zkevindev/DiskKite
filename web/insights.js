let insightMode = "duplicates";
let duplicateRoot = "";
let worktreeRoot = "";
const insightModes = Array.from($("insightCatalog").querySelectorAll("button"), button => button.id);
const viewingHidden = () => insightMode === "history" && $("trendMode").value === "hidden";
const viewingTimeline = () => insightMode === "history" && $("trendMode").value === "timeline";
const filterableModes = new Set(["projects", "worktrees", "aimodels", "docker", "idecaches", "toolchains", "appcaches", "installers", "archives", "xcode", "residuals"]);
const batchLimits = {projects:100, aimodels:100, idecaches:500, toolchains:100, appcaches:100, installers:200, archives:200, xcode:100, docker:200, residuals:100};

function syncSelectAllUI() {
  const wrap = $("insightHeaderAllWrap");
  const headerChk = $("insightHeaderAll");
  const btn = $("insightSelectAll");
  if (!wrap || !headerChk || !btn) return;
  if (!filterableModes.has(insightMode)) {
    wrap.hidden = true;
    btn.hidden = true;
    return;
  }
  const boxes = Array.from($("insightRows").querySelectorAll(".row:not([hidden]) input[type=checkbox]"));
  const total = boxes.length;
  wrap.hidden = !total;
  btn.hidden = !total;
  if (!total) return;
  const checked = boxes.filter(b => b.checked).length;
  const limit = batchLimits[insightMode] || 100;
  const selectable = Math.min(total, limit);
  headerChk.checked = checked > 0 && checked >= selectable;
  headerChk.indeterminate = checked > 0 && checked < selectable;
  if (checked > 0 && checked >= selectable) {
    btn.textContent = tr("取消全选 (" + checked + " 项)", "Clear All (" + checked + ")");
  } else {
    const q = ($("insightSearch")?.value || "").trim();
    btn.textContent = q
      ? tr("全选筛选结果 (" + selectable + " 项)", "Select Filtered (" + selectable + ")")
      : tr("全选可核对项 (" + selectable + " 项)", "Select All (" + selectable + ")");
  }
}

function toggleSelectAllVisible(forceSelect) {
  const boxes = Array.from($("insightRows").querySelectorAll(".row:not([hidden]) input[type=checkbox]"));
  if (!boxes.length) return;
  const limit = batchLimits[insightMode] || 100;
  const selectable = Math.min(boxes.length, limit);
  const currentlyAll = boxes.filter(b => b.checked).length >= selectable;
  const shouldSelect = forceSelect !== undefined ? forceSelect : !currentlyAll;
  let picked = 0;
  for (const b of boxes) {
    const next = shouldSelect && picked < limit;
    if (b.checked !== next) {
      b.checked = next;
      b.dispatchEvent(new Event("change"));
    }
    if (next) picked++;
  }
  syncSelectAllUI();
}

function applyInsightFilterAndSort() {
  const list = $("insightRows");
  if (!list || !filterableModes.has(insightMode)) return;
  const q = ($("insightSearch")?.value || "").trim().toLowerCase();
  const sortBy = $("insightSort")?.value || "bytes";
  const rows = Array.from(list.children).filter(el => el.classList.contains("row"));
  if (!rows.length) return syncSelectAllUI();
  const parseBytes = el => {
    if (el.dataset.sortBytes) return Number(el.dataset.sortBytes);
    const t = el.querySelector(".value")?.textContent?.trim() || "";
    const m = t.match(/^([\d.]+)\s*(B|KiB|MiB|GiB|TiB|KB|MB|GB|TB)$/i);
    if (!m) return 0;
    const mult = {b:1, kib:1024, kb:1e3, mib:1024**2, mb:1e6, gib:1024**3, gb:1e9, tib:1024**4, tb:1e12}[m[2].toLowerCase()] || 1;
    return parseFloat(m[1]) * mult;
  };
  const parseTime = el => {
    if (el.dataset.sortTime) return Number(el.dataset.sortTime);
    const t = el.querySelector("time, .updated")?.textContent?.trim() || "";
    const parsed = Date.parse(t.replace("今天", new Date().toISOString().slice(0, 10)));
    return Number.isNaN(parsed) ? 0 : parsed;
  };
  const parseName = el => (el.dataset.sortName || el.querySelector(".name")?.textContent || el.textContent || "").toLowerCase();
  rows.sort((a, b) => {
    if (sortBy === "time") return parseTime(b) - parseTime(a);
    if (sortBy === "name") return parseName(a).localeCompare(parseName(b));
    return parseBytes(b) - parseBytes(a);
  });
  let shown = 0;
  for (const row of rows) {
    const match = !q || row.textContent.toLowerCase().includes(q) || (row.title || "").toLowerCase().includes(q);
    row.hidden = !match;
    if (match) shown++;
    list.append(row);
  }
  syncSelectAllUI();
}

function tagRowSort(row, bytes, time, name) {
  row.dataset.sortBytes = String(bytes || 0);
  row.dataset.sortTime = String(time || 0);
  row.dataset.sortName = String(name || "");
  return row;
}

function setInsightBusy(active) {
  if (active && !$("insightCatalog").hidden) toggleInsightCatalog(false);
  $("insightToggle").disabled = active;
  for (const button of $("insightModes").children) button.disabled = active;
  for (const id of ["insights", ...insightModes, "chooseRepo", "chooseDuplicates", "selectAllDuplicates", "duplicateMinimum", "recordSpace", "takeTimelineBtn", "timelineFrom", "timelineTo", "chooseProjects", "projectOnly", "xcodeOnly", "dockerOnly", "ideOnly", "toolchainOnly", "aiKindGroup", "appCacheGroup", "insightSearch", "insightSort", "insightSelectAll", "insightHeaderAll"]) {
    if ($(id)) $(id).disabled = active;
  }
  for (const button of $("projectAges").children) button.disabled = active;
  for (const button of $("xcodeAges").children) button.disabled = active;
  $("reviewProjects").disabled = active || !projectChecks.size || projectChecks.size > 100;
  $("reviewAI").disabled = active || !aiChecks.size || aiChecks.size > 100;
  $("reviewIDE").disabled = active || !ideChecks.size || ideChecks.size > 500;
  $("reviewToolchains").disabled = active || !toolchainChecks.size || toolchainChecks.size > 100;
  $("reviewAppCaches").disabled = active || !appCacheTrashChecks.size || appCacheTrashChecks.size > 100;
  $("evictICloud").disabled = active || !appCacheEvictChecks.size || appCacheEvictChecks.size > 100;
  $("reviewInstallers").disabled = active || !installerChecks.size || installerChecks.size > 200;
  $("reviewArchives").disabled = active || !archiveChecks.size || archiveChecks.size > 200;
  $("reviewXcode").disabled = active || !xcodeChecks.size || xcodeChecks.size > 100;
  $("reviewContainers").disabled = active || !containerChecks.size || containerChecks.size > 200;
  $("reviewResiduals").disabled = active || !residualChecks.size || residualChecks.size > 100;
  if (view === "insights" && insightMode === "projects" && !projectRoot) $("refresh").hidden = true;
  for (const id of ["trendMode", "growthAction", "growthReset", "growthClear", "growthFilter"]) $(id).disabled = active;
  if (view === "insights" && trackingGrowth()) $("refresh").hidden = true;
  if (view === "insights" && insightMode === "worktrees" && !worktreeRoot) $("refresh").hidden = true;
  for (const button of document.querySelectorAll(".removeWorktree, .cmdCopy")) button.disabled = active;
  $("excludeButton").disabled = active;
  $("reviewCopies").disabled = active || !copyChecks.size || copyChecks.size > 500;
  $("cloneCopies").disabled = active || !copyChecks.size || copyChecks.size > 500;
  if (view === "insights" && insightMode === "duplicates" && !duplicateRoot) $("refresh").hidden = true;
}

// Use the catalog as the single source of grouping, labels and platform visibility.
function syncInsightNavigation() {
  const group = $(insightMode).parentElement;
  const tabs = $("insightModes");
  tabs.setAttribute("aria-labelledby", group.getAttribute("aria-labelledby"));
  const buttons = Array.from(group.querySelectorAll("button:not([hidden])"), source => {
    const tab = element("button", "", source.textContent);
    tab.setAttribute("aria-pressed", String(source.id === insightMode));
    tab.disabled = busy;
    tab.onclick = () => goToInsight(source.id);
    return tab;
  });
  tabs.replaceChildren(...buttons);
  for (const id of insightModes) $(id).setAttribute("aria-pressed", String(id === insightMode));
}

function toggleInsightCatalog(show) {
  $("insightCatalog").hidden = !show;
  $("insightToggle").setAttribute("aria-expanded", String(show));
  if (show) $(insightMode).focus();
}

function goToInsight(mode, trend) {
  if (busy || !insightModes.includes(mode) || $(mode).hidden) return;
  const alreadyOpen = view === "insights" && insightMode === mode;
  toggleInsightCatalog(false);
  if (alreadyOpen && (!trend || trend === $("trendMode").value)) return;
  if (trend) $("trendMode").value = trend;
  if (view === "insights") return openInsight(mode);
  insightMode = mode;
  return switchView("insights");
}

function openInsight(mode) {
  if (busy) return;
  insightMode = mode;
  $("excludeButton").hidden = mode !== "duplicates";
  $("insightSearch").value = "";
  $("insightSort").value = "bytes";
  $("insightFilterBar").hidden = !filterableModes.has(mode);
  $("insightHeaderAllWrap").hidden = true;
  $("timelineBar").hidden = !viewingTimeline();
  resetCopies();
  resetProjects();
  resetAI();
  resetIDE();
  resetToolchains();
  resetAppCaches();
  resetInstallers();
  resetArchives();
  resetXcode();
  resetContainers();
  resetResiduals();
  syncInsightNavigation();
  $("insightSelectAll").hidden = true;
  $("duplicateMinimum").hidden = $("chooseDuplicates").hidden = mode !== "duplicates";
  $("projectTools").hidden = $("chooseProjects").hidden = $("reviewProjects").hidden = mode !== "projects";
  $("chooseRepo").hidden = mode !== "worktrees";
  $("aiKindGroup").hidden = $("reviewAI").hidden = mode !== "aimodels";
  $("ideTools").hidden = $("reviewIDE").hidden = mode !== "idecaches";
  $("toolchainTools").hidden = $("reviewToolchains").hidden = mode !== "toolchains";
  $("appCacheGroup").hidden = $("reviewAppCaches").hidden = mode !== "appcaches";
  $("evictICloud").hidden = mode !== "appcaches" || !mac;
  $("reviewInstallers").hidden = mode !== "installers";
  $("reviewArchives").hidden = mode !== "archives";
  $("xcodeTools").hidden = $("reviewXcode").hidden = mode !== "xcode";
  $("dockerTools").hidden = $("reviewContainers").hidden = mode !== "docker";
  $("reviewResiduals").hidden = mode !== "residuals";
  $("trendMode").hidden = mode !== "history";
  $("recordSpace").hidden = mode !== "history" || trackingGrowth() || viewingHidden() || viewingTimeline();
  $("takeTimelineBtn").hidden = !viewingTimeline();
  $("growthAction").hidden = !trackingGrowth();
  $("growthBar").hidden = $("growthReset").hidden = $("growthClear").hidden = true;
  $("insightNote").textContent = {
    duplicates: "优先保留无副本后缀、修改较新、路径较短的文件。macOS APFS 卷支持「APFS 无损去重」：保留所有路径，仅共享底层数据块。",
    projects: "按项目与产物的最近修改时间筛选（支持 Node / Next / Nuxt / Turbo / Python / Cargo / Gradle / Pods / SwiftPM / Flutter 等）。整目录移到系统回收站。",
    worktrees: "支持单个仓库或包含多个仓库的工作区。仅核对本地远端跟踪记录，Git 直接移除工作目录，保留分支。",
    aimodels: tr("仅可核对模型和可清缓存。会话历史与工作树受保护。", "Only models and eligible caches can be reviewed. Chat history and worktrees are protected."),
    docker: "通过本机容器引擎套接字读取镜像、停止的容器与构建缓存。运行中容器与数据卷受保护，清理不经过回收站。",
    idecaches: "识别 JetBrains 旧版缓存、Playwright/Puppeteer/Electron、VS Code/Cursor/Windsurf 缓存与孤立工作区、Gradle 与 Android。",
    toolchains: "识别 nvm/fnm/Volta、pyenv/uv/Conda、rustup、rbenv、Go SDK、mise/asdf 与 Homebrew 旧版本。当前激活/默认版本自动锁定保护。",
    appcaches: "识别 Chrome/Arc/Edge/Brave/Firefox 浏览器缓存、微信/Slack/Discord/Telegram 缓存、系统日志/崩溃报告与 iCloud Drive 本地大副本（支持仅释放本地副本）。",
    installers: "扫描下载、桌面与文稿目录中的 .dmg / .pkg / .iso / .xip 等遗留安装包。已挂载镜像自动保护，支持空格键 Quick Look 预览。",
    archives: "扫描下载、桌面与文稿中「已存在同名解压目录」的压缩包，并只读诊断虚拟机与容器大磁盘镜像（.vmdk / .qcow2 / .vhdx / .pvm / .utm）。",
    xcode: "识别 DerivedData、归档、设备调试符号与模拟器缓存。移到废纸篓后可恢复，请先退出 Xcode 与模拟器。",
    residuals: "仅列出未匹配到安装记录且至少 30 天未修改的缓存/日志目录。勾选核对后移到系统回收站，清倒前可恢复。",
    history: viewingHidden()
      ? "只读诊断 APFS 可清除空间、本地快照、iOS 备份与废纸篓占用，不修改系统快照或备份。"
      : viewingTimeline()
      ? "可随时记录或由定时守护自动留档目录快照，任选两次快照对比期间增长最多的目录。"
      : "仅在点击「记录当前容量」时保存时间、总容量和可用空间。最近 90 条记录保存在本机 ~/.diskkite/space.json。"
  }[mode];
  if (mode === "worktrees" && !worktreeRoot) {
    setBusy(false);
    $("feedback").hidden = true;
    $("insightScope").textContent = "支持单个仓库或整个代码工作区（自动汇总含附加工作树的仓库），需已安装 Git";
    $("insightSummary").textContent = "工作树占用";
    $("insightDetail").textContent = "";
    placeholder("insightRows", "选择一个 Git 仓库或工作区目录，查看关联工作树、分支和保留原因。");
    return;
  }
  if (mode === "projects" && !projectRoot) {
    setBusy(false);
    $("feedback").hidden = true;
    $("insightScope").textContent = "仅扫描所选目录，不执行项目脚本";
    $("insightSummary").textContent = "项目依赖与构建产物";
    $("insightDetail").textContent = "";
    placeholder("insightRows", "选择项目或工作目录，检查 node_modules、.venv、target 和 build。");
    return;
  }
  if (mode === "duplicates") {
    setBusy(false);
    $("feedback").hidden = true;
    $("insightScope").textContent = duplicateRoot || "仅在所选目录内读取候选文件内容";
    $("insightSummary").textContent = "按重复副本总大小排序";
    $("insightDetail").textContent = "";
    placeholder("insightRows", duplicateRoot ? "点击「重新扫描」检查上面的目录。" : "选择一个目录，查找内容相同的文件。");
    return;
  }
  return loadInsight();
}

function insightRow(item, label) {
  const row = element("div", "row");
  const text = element("div", "identity");
  text.append(element("span", "name", label), element("span", "path", shorten(item.path)));
  text.title = item.path;
  row.append(text, updateCell(item));
  if (item.bytes !== undefined) row.append(element("span", "value", format(item.bytes)));
  if (mac && item.path) {
    attachQuickLook(row, item.path);
    row.append(quickLookButton(item.path));
  }
  row.append(revealButton(item.path));
  return row;
}

let duplicateReport = null;
let duplicateGroupHooks = [];

function totalSelectableCopies() {
  if (!duplicateReport || duplicateReport.readOnly) return 0;
  let total = 0;
  for (const h of duplicateGroupHooks) {
    const k = h.getKeeper();
    if (!k?.id) continue;
    for (const c of h.group.copies) {
      if (c.id && c !== k) total++;
    }
  }
  return Math.min(total, 500);
}

function syncSelectAllDuplicatesUI() {
  const btn = $("selectAllDuplicates");
  if (!btn) return;
  if (insightMode !== "duplicates" || !duplicateReport || duplicateReport.readOnly) {
    btn.hidden = true;
    return;
  }
  const selectable = totalSelectableCopies();
  btn.hidden = !selectable;
  if (!selectable) return;
  if (copyChecks.size >= selectable) {
    btn.textContent = tr("取消全选 (" + copyChecks.size + " 份)", "Clear All (" + copyChecks.size + ")");
  } else {
    btn.textContent = tr("全选全部组副本 (" + selectable + " 份)", "Select All Copies (" + selectable + ")");
  }
}

function showDuplicates(result) {
  duplicateReport = result;
  duplicateGroupHooks = [];
  $("insightSummary").textContent = result.count + " 组 · 副本逻辑大小 " + format(result.extraBytes);
  $("insightDetail").textContent = result.count > result.groups.length ? "仅显示前 " + result.groups.length + " 组" : "文件最近修改";
  if (!result.count) {
    syncSelectAllDuplicatesUI();
    return placeholder("insightRows", "当前大小范围内未发现重复文件。");
  }
  $("reviewCopies").hidden = result.readOnly;
  $("cloneCopies").hidden = result.readOnly || !mac;
  $("insightNote").textContent = result.readOnly ?
    "仅个人目录下的下载、桌面、文档和媒体目录中符合条件的普通文件可移动。受保护路径和未完整列出的组只读。" :
    "优先保留无副本后缀、修改较新、路径较短的文件。可点击顶部「全选全部组副本」一键勾选所有推荐副本，支持 APFS 无损去重或移到回收区。";
  const list = $("insightRows");
  for (const group of result.groups) {
    const box = element("details");
    const summary = element("summary", "", group.count + " 份 × " + format(group.size) +
      "　·　副本 " + format((group.count - 1) * group.size));
    const name = group.copies[0].path.split(separator).pop();
    summary.append(element("span", "sampleName", name));
    const selectedCount = element("span", "checkedCopies");
    summary.append(selectedCount);
    summary.title = name;
    box.append(summary);
    let currentKeeper = group.copies.find(item => item.recommended);
    let populatedRefresh = null;
    const hook = {
      group,
      getKeeper: () => currentKeeper,
      setKeeper: next => { currentKeeper = next; },
      refresh: () => {
        if (populatedRefresh) return populatedRefresh();
        let cnt = 0;
        for (const c of group.copies) if (c.id && copyChecks.has(c.id)) cnt++;
        selectedCount.textContent = cnt ? "已选 " + cnt : "";
      }
    };
    duplicateGroupHooks.push(hook);
    function populate() {
      populatedRefresh = populateCopies(box, group, selectedCount, hook);
      if (group.count > group.copies.length) box.append(element("div", "note", "仅列出前 " + group.copies.length + " 个路径"));
    }
    if (!list.childElementCount) {
      box.open = true;
      populate();
    } else {
      box.addEventListener("toggle", populate, {once:true});
    }
    list.append(box);
  }
  syncSelectAllDuplicatesUI();
}

const residualChecks = new Map();

function resetResiduals() {
  residualChecks.clear();
  $("reviewResiduals").disabled = true;
}

function updateResidualCount() {
  const count = residualChecks.size;
  const bytes = Array.from(residualChecks.values()).reduce((total, item) => total + item.bytes, 0);
  $("copyCount").textContent = count > 100 ? "每次最多移入 100 个目录，请减少勾选" :
    count ? "已选 " + count + " 个疑似残留 · " + format(bytes) : "";
  $("reviewResiduals").disabled = busy || !count || count > 100;
  syncSelectAllUI();
}

function showResiduals(result) {
  residualChecks.clear();
  updateResidualCount();
  const ready = result.items.filter(item => item.id).length;
  $("insightSummary").textContent = "疑似残留 " + result.count + " 项 · " + format(result.bytes);
  $("insightDetail").textContent = ready ? "可核对 " + ready + " 项 · 移到系统回收站" : "最近修改　 /　 占用空间";
  if (!result.count) return placeholder("insightRows", "已核实的目录中未发现超过 30 天未修改的疑似残留。");
  for (const item of result.items) {
    const row = element("div", "row projectRow");
    if (item.id) {
      const check = element("input");
      check.type = "checkbox";
      check.setAttribute("aria-label", "选择 " + item.path);
      check.onchange = () => {
        if (check.checked) residualChecks.set(item.id, item);
        else residualChecks.delete(item.id);
        updateResidualCount();
      };
      row.append(check);
    } else {
      row.append(element("i", "i-lock"));
    }
    const text = element("div", "identity");
    const nameLine = element("span", "name");
    nameLine.append(element("span", "tagPill", item.kind), item.path.split(separator).pop());
    text.append(nameLine, element("span", "path", shorten(item.path)));
    text.title = item.path;
    row.append(text, updateCell(item), element("span", "value", format(item.bytes)), revealButton(item.path));
    $("insightRows").append(row);
  }
}

$("reviewResiduals").onclick = () => {
  if (busy || !residualChecks.size || residualChecks.size > 100) return;
  openReviewModal({
    title: "核对 " + residualChecks.size + " 个疑似残留目录",
    intro: "请再次确认对应应用已卸载且目录内不含个人数据。确认后会重新核验已安装应用列表与文件占用。",
    foot: "将整目录移到系统回收站。清倒回收站前可按原路径恢复。",
    button: "移到系统回收站…",
    lines: Array.from(residualChecks.values(), item => "[" + item.kind + "] " + item.path + "　" + format(item.bytes)),
    onConfirm: async () => {
      setBusy(true, "重新核对残留目录…");
      let result;
      try {
        result = await call("TrashResiduals", Array.from(residualChecks.keys()));
      } catch (error) {
        setBusy(false);
        await loadInsight();
        showError(error);
        return;
      }
      setBusy(false);
      if (result.cancelled) return;
      invalidateReports();
      await loadInsight();
      showTrashReceipt("疑似残留清理结果", result, "已移到系统回收站");
    }
  });
};

function spaceDelta(delta) {
  return (delta > 0 ? "+" : delta < 0 ? "−" : "") + format(Math.abs(delta));
}

function trendChart(points) {
  const values = points.map(p => p.available);
  const low = Math.min(...values), high = Math.max(...values);
  const chart = element("div", "trend");
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("viewBox", "0 0 500 90");
  svg.setAttribute("preserveAspectRatio", "none");
  svg.setAttribute("aria-hidden", "true");
  const line = document.createElementNS(svg.namespaceURI, "polyline");
  line.setAttribute("fill", "none");
  line.setAttribute("stroke", "currentColor");
  line.setAttribute("stroke-width", "2");
  line.setAttribute("vector-effect", "non-scaling-stroke");
  line.setAttribute("points", values.map((n, i) => {
    const y = high === low ? 45 : 84 - 78 * (n - low) / (high - low);
    return (500 * i / (values.length - 1)) + "," + y;
  }).join(" "));
  svg.append(line);
  chart.append(element("span", "note", format(high)), element("span", "note", format(low)), svg);
  return chart;
}

function showHistory(points) {
  const list = $("insightRows");
  const n = points.length;
  $("insightSummary").textContent = n + " 条记录" + (n > 1 ? " · 可用空间累计变化 " +
    spaceDelta(points[n-1].available - points[0].available) : "");
  $("insightDetail").textContent = "可用空间　 /　 较上次";
  if (!n) return placeholder("insightRows", "记录一次当前容量，方便在清理前后对比可用空间。");
  if (n > 1) list.append(trendChart(points));
  for (let i = n - 1; i >= 0; i--) {
    const p = points[i];
    const row = element("div", "row");
    const text = element("div", "identity");
    text.append(element("span", "name", dateTime(p.at, true)), element("span", "path", "总容量 " + format(p.total)));
    const delta = i ? p.available - points[i-1].available : 0;
    row.append(text, element("strong", "", format(p.available)),
      element("span", "delta " + (delta > 0 ? "gain" : delta < 0 ? "loss" : ""), i ? spaceDelta(delta) : "基准"));
    list.append(row);
  }
}

function showHiddenSpace(report) {
  const list = $("insightRows");
  list.replaceChildren();
  const hiddenTotal = report.purgeableBytes + report.backupsBytes + report.recoveryBytes + (report.trashBytes > 0 ? report.trashBytes : 0);
  $("insightSummary").textContent = "APFS 可清除 " + format(report.purgeableBytes) + " · 本地快照 " + report.snapshots.length + " 个";
  $("insightDetail").textContent = "已识别隐形及待清空合计 " + format(hiddenTotal);
  const addSummary = (title, desc, value, action) => {
    const row = element("div", "row");
    const text = element("div", "identity");
    text.append(element("span", "name", title), element("span", "path", desc));
    row.append(text, element("span", "value", value));
    if (action) row.append(action);
    list.append(row);
  };
  list.append(element("div", "hiddenGroup", "APFS 卷与待释放空间"));
  addSummary(
    "APFS 可清除空间（Purgeable）",
    "立即剩余 " + format(report.availableBytes) + "，系统重要用途可用 " + format(report.importantAvailableBytes) + "。系统会在空间紧张时自动回收。",
    format(report.purgeableBytes)
  );
  addSummary(
    "系统废纸篓（~/.Trash）",
    report.trashBytes < 0 ? "受 macOS 隐私权限限制未能读取，请在访达中查看并清倒废纸篓。" : "移入废纸篓的文件仍占空间，清倒后才会释放。",
    report.trashBytes < 0 ? "需权限" : format(report.trashBytes)
  );
  addSummary(
    "DiskKite 回收区",
    "可在左侧「回收区」恢复或移至系统废纸篓。",
    format(report.recoveryBytes)
  );

  list.append(element("div", "hiddenGroup", "Time Machine 本地快照 (" + report.snapshots.length + ")"));
  if (!report.snapshots.length) {
    addSummary("暂无本地快照", "当前数据卷未发现阻塞空间回收的 Time Machine 本地快照。", "0 个");
  } else {
    for (const snap of report.snapshots) {
      const row = element("div", "row");
      const text = element("div", "identity");
      text.append(element("span", "name", snap.date), element("span", "path", snap.name));
      const copy = element("button", "cmdCopy", "复制清理命令");
      copy.title = snap.command;
      copy.onclick = async () => {
        try {
          await navigator.clipboard.writeText(snap.command);
          copy.textContent = "已复制";
          setTimeout(() => { copy.textContent = "复制清理命令"; }, 1800);
        } catch {
          showError("可在终端执行：" + snap.command);
        }
      };
      row.append(text, copy);
      list.append(row);
    }
  }

  list.append(element("div", "hiddenGroup", "iOS / iPadOS 本地备份 (" + report.backups.length + " · " + format(report.backupsBytes) + ")"));
  if (!report.backups.length) {
    addSummary("未发现本地设备备份", "位置 ~/Library/Application Support/MobileSync/Backup", "0 B");
  } else {
    for (const b of report.backups) {
      const label = b.name + " · " + b.device + (b.version ? " (iOS " + b.version + ")" : "");
      const row = insightRow(b, label);
      list.append(row);
    }
  }
}

async function loadInsight(save = false) {
  if (busy) return;
  resetCopies();
  resetProjects();
  resetAI();
  resetIDE();
  resetToolchains();
  resetAppCaches();
  resetInstallers();
  resetArchives();
  resetXcode();
  resetContainers();
  resetResiduals();
  if (trackingGrowth()) return growthTask("load");
  const worktrees = insightMode === "worktrees";
  if (worktrees && !worktreeRoot) return openInsight(insightMode);
  const projects = insightMode === "projects";
  if (projects && !projectRoot) return openInsight(insightMode);
  const duplicates = insightMode === "duplicates";
  const history = insightMode === "history";
  const hidden = viewingHidden();
  const timeline = viewingTimeline();
  const aimodels = insightMode === "aimodels";
  const docker = insightMode === "docker";
  const idecaches = insightMode === "idecaches";
  const toolchains = insightMode === "toolchains";
  const appcaches = insightMode === "appcaches";
  const installers = insightMode === "installers";
  const archives = insightMode === "archives";
  const xcode = insightMode === "xcode";
  if (duplicates && !duplicateRoot) return openInsight(insightMode);
  const source = mac ? "应用缓存和日志" : separator === "\\" ? "Windows 应用包数据" : "Flatpak 数据";
  $("insightScope").textContent = worktrees ? worktreeRoot :
    projects ? projectRoot :
    duplicates ? duplicateRoot :
    aimodels ? "" :
    docker ? "通过本机 Unix 套接字检测 OrbStack、Docker Desktop、Colima、Rancher Desktop 与 Podman" :
    idecaches ? "扫描 JetBrains、Playwright / Puppeteer / Electron、VS Code / Cursor / Windsurf 编辑器与 Gradle / Android" :
    toolchains ? "自动扫描 nvm / fnm / Volta、pyenv / uv / Conda、rustup、rbenv、Go SDK、mise / asdf 与 Homebrew Cellar" :
    appcaches ? "扫描主流浏览器、微信/Slack/Discord/Telegram 缓存、系统日志/崩溃报告与 iCloud 本地大副本" :
    installers ? "扫描 ~/Downloads、~/Desktop、~/Documents（两层内）中的 .dmg / .pkg / .iso / .xip 安装包" :
    archives ? "扫描 ~/Downloads、~/Desktop、~/Documents 中同级已解压的压缩包，并只读识别大型虚拟机磁盘镜像" :
    xcode ? "~/Library/Developer/Xcode 与 CoreSimulator（跳过已在安全清理中管理的 ModuleCache）" :
    hidden ? $("volumeName").textContent + " · 排查删除文件后可用空间未立即增加的原因" :
    timeline ? "任选两次历史目录快照，精确对比期间空间暴涨来源（支持由定时守护自动留档）" :
    history ? $("volumeName").textContent + " · 折线按记录顺序从左到右，明细按最新优先" :
    source + " · 未匹配到已安装应用，且至少 30 天未修改";
  $("insightSummary").textContent = "正在读取…";
  $("insightDetail").textContent = "";
  const list = $("insightRows");
  list.replaceChildren();
  syncSelectAllUI();
  list.scrollTop = 0;
  if (!history || hidden || timeline) pendingScan = new AbortController();
  const busyLabel = hidden ? "诊断隐形空间…" :
    timeline ? "读取时间轴快照…" :
    history ? "读取容量…" :
    worktrees ? "核对工作树…" :
    projects ? "正在检查项目…" :
    aimodels ? "扫描本地 AI 模型与 Agent…" :
    docker ? "连接本机容器引擎…" :
    idecaches ? "扫描 IDE 与测试工具缓存…" :
    toolchains ? "扫描工具链历史版本…" :
    appcaches ? "扫描浏览器、通讯与云盘缓存…" :
    installers ? "扫描遗留安装包…" :
    archives ? "扫描已解压压缩包与虚拟磁盘…" :
    xcode ? "扫描 Xcode 占用…" :
    duplicates ? "正在查重…" : "核对应用…";
  setBusy(true, busyLabel);
  try {
    if (hidden) {
      const result = await window.mygo.callWith("Disk.HiddenSpace", [], {signal: pendingScan.signal});
      showHiddenSpace(result);
      if (result.warnings) showError("有 " + result.warnings + " 项系统信息未能完整读取。");
    } else if (timeline) {
      await loadTimelineView();
    } else if (history) {
      showHistory(await call(save ? "RecordSpace" : "SpaceHistory"));
      await call("Volume").then(showVolume).catch(showError);
    } else {
      const method = worktrees ? "Disk.Worktrees" :
        projects ? "Disk.ProjectFolders" :
        aimodels ? "Disk.AIModels" :
        docker ? "Disk.Containers" :
        idecaches ? "Disk.IDECaches" :
        toolchains ? "Disk.Toolchains" :
        appcaches ? "Disk.AppCaches" :
        installers ? "Disk.Installers" :
        archives ? "Disk.ArchivesAndVMs" :
        xcode ? "Disk.XcodeStorage" :
        duplicates ? "Disk.DuplicateFiles" : "Disk.ReviewResiduals";
      const args = projects ? [projectDays] :
        xcode ? [xcodeDays] :
        duplicates ? [Number($("duplicateMinimum").value)] : [];
      const result = await window.mygo.callWith(method, args, {signal: pendingScan.signal});
      if (worktrees) showWorktrees(result);
      else if (projects) showProjects(result);
      else if (aimodels) showAIModels(result);
      else if (docker) showContainers(result);
      else if (idecaches) showIDECaches(result);
      else if (toolchains) showToolchains(result);
      else if (appcaches) showAppCaches(result);
      else if (installers) showInstallers(result);
      else if (archives) showArchives(result);
      else if (xcode) showXcode(result);
      else if (duplicates) showDuplicates(result);
      else showResiduals(result);
      applyInsightFilterAndSort();
      if (result.warnings) showError("有 " + result.warnings + " 项无法核实，结果可能不完整。");
    }
  } catch (error) {
    const stopped = pendingScan?.signal.aborted;
    $("insightSummary").textContent = stopped ? "已停止" : "读取未完成";
    placeholder("insightRows", "点击「重新扫描」重试。");
    if (!stopped) showError(error);
  } finally {
    pendingScan = undefined;
    const doneLabel = hidden ? "只读诊断" : history ? "本机记录" : "";
    setBusy(false, doneLabel);
  }
}

$("insights").onclick = () => switchView("insights");
$("insightToggle").onclick = () => toggleInsightCatalog($("insightCatalog").hidden);
for (const id of insightModes) $(id).onclick = () => {
  $("insightToggle").focus();
  goToInsight(id);
};
$("insightPicker").onkeydown = event => {
  if ($("insightCatalog").hidden) return;
  if (event.key === "Escape") {
    event.preventDefault();
    toggleInsightCatalog(false);
    $("insightToggle").focus();
  } else if (event.key === "ArrowDown" || event.key === "ArrowUp") {
    event.preventDefault();
    const items = insightModes.filter(id => !$(id).hidden);
    const index = items.indexOf(document.activeElement.id);
    $(items[(index + (event.key === "ArrowDown" ? 1 : -1) + items.length) % items.length]).focus();
  }
};
function dismissInsightCatalog(event) {
  if (!$("insightCatalog").hidden && !$("insightPicker").contains(event.target)) toggleInsightCatalog(false);
}
document.addEventListener("pointerdown", dismissInsightCatalog);
document.addEventListener("focusin", dismissInsightCatalog);
$("chooseDuplicates").onclick = async () => {
  setBusy(true);
  try {
    const folder = await call("ChooseDuplicateFolder");
    if (!folder.path) return;
    duplicateRoot = folder.path;
  } catch (error) {
    showError(error);
    return;
  } finally {
    setBusy(false);
  }
  return loadInsight();
};
$("duplicateMinimum").onchange = () => loadInsight();
$("recordSpace").onclick = () => loadInsight(true);

const copyChecks = new Map();

function resetCopies() {
  copyChecks.clear();
  duplicateReport = null;
  duplicateGroupHooks = [];
  if ($("selectAllDuplicates")) $("selectAllDuplicates").hidden = true;
  $("reviewCopies").hidden = true;
  $("reviewCopies").disabled = true;
  $("cloneCopies").hidden = true;
  $("cloneCopies").disabled = true;
  $("copyCount").textContent = "";
  $("copyPaths").replaceChildren();
}

function updateCopyCount() {
  let total = 0;
  for (const entry of copyChecks.values()) total += entry.size;
  $("copyCount").textContent = copyChecks.size > 500 ? "一次最多处理 500 份，请减少勾选" :
    copyChecks.size ? "已选 " + copyChecks.size + " 份 · 逻辑大小 " + format(total) : "";
  $("reviewCopies").disabled = busy || !copyChecks.size || copyChecks.size > 500;
  $("cloneCopies").disabled = busy || !copyChecks.size || copyChecks.size > 500;
  syncSelectAllDuplicatesUI();
}

$("selectAllDuplicates").onclick = () => {
  if (busy || !duplicateReport || duplicateReport.readOnly) return;
  const selectable = totalSelectableCopies();
  if (!selectable) return;
  const shouldSelect = copyChecks.size < selectable;
  copyChecks.clear();
  if (shouldSelect) {
    let picked = 0;
    for (const h of duplicateGroupHooks) {
      const keeper = h.getKeeper();
      if (!keeper?.id) continue;
      for (const item of h.group.copies) {
        if (picked >= 500) break;
        if (item.id && item !== keeper) {
          copyChecks.set(item.id, {item, keeper, size: h.group.size});
          picked++;
        }
      }
      if (picked >= 500) break;
    }
  }
  for (const h of duplicateGroupHooks) h.refresh();
  updateCopyCount();
};

function populateCopies(box, group, selectedCount, hook) {
  let keeper = hook ? hook.getKeeper() : group.copies.find(item => item.recommended);
  const controls = [];
  const toggle = element("button", "groupToggle");
  if (!selectedCount) {
    selectedCount = element("span", "checkedCopies");
    box.querySelector("summary").append(selectedCount);
  }
  if (keeper?.id) box.append(toggle);
  const refresh = () => {
    let count = 0;
    for (const {item, check, keep} of controls) {
      check.disabled = item === keeper;
      check.checked = copyChecks.has(item.id);
      if (check.checked) count++;
      keep.textContent = item === keeper ? (item.recommended ? "建议保留" : "已保留") : "改为保留";
      keep.disabled = item === keeper;
      keep.setAttribute("aria-pressed", String(item === keeper));
      keep.title = item.recommended ? "按名称、修改时间和路径推荐保留" : "保留此文件并清空本组勾选";
    }
    toggle.textContent = count === controls.length - 1 ? "取消勾选本组" : "勾选本组副本";
    selectedCount.textContent = count ? "已选 " + count : "";
    updateCopyCount();
  };
  function select(item, checked) {
    if (checked && item !== keeper) copyChecks.set(item.id, {item, keeper, size:group.size});
    else copyChecks.delete(item.id);
  }
  toggle.onclick = () => {
    if (busy) return;
    const all = controls.every(({item}) => item === keeper || copyChecks.has(item.id));
    for (const {item} of controls) select(item, !all);
    refresh();
  };
  for (const item of group.copies) {
    const row = insightRow(item, item.path.split(separator).pop());
    if (item.id) {
      const check = element("input");
      check.type = "checkbox";
      check.setAttribute("aria-label", "移到回收区 " + item.path);
      check.onchange = () => {
        if (!busy) select(item, check.checked);
        refresh();
      };
      const keep = element("button", "keepCopy");
      keep.onclick = () => {
        if (busy) return;
        for (const copy of group.copies) copyChecks.delete(copy.id);
        keeper = item;
        if (hook) hook.setKeeper(item);
        refresh();
      };
      row.prepend(check);
      row.insertBefore(keep, row.querySelector(".updated"));
      controls.push({item, check, keep});
    } else {
      const tag = element("span", "note", item.recommended ? "建议保留 · 只读" : "只读");
      tag.title = "仅支持个人目录下的下载、桌面、文档和媒体目录。隐藏路径、Git 项目、应用包、链接和未完整展示的组受保护。";
      row.insertBefore(tag, row.querySelector(".updated"));
    }
    box.append(row);
  }
  refresh();
  return refresh;
}

$("reviewCopies").onclick = () => {
  if (busy || !copyChecks.size || copyChecks.size > 500) return;
  $("copyReviewTitle").textContent = "核对 " + copyChecks.size + " 份副本";
  const paths = $("copyPaths");
  paths.replaceChildren();
  const groups = new Map();
  for (const {item, keeper} of copyChecks.values()) {
    if (!groups.has(keeper)) groups.set(keeper, []);
    groups.get(keeper).push(item);
  }
  for (const [keeper, items] of groups) {
    paths.append(element("div", "retained", "保留　" + keeper.path));
    for (const item of items) paths.append(element("div", "", "移入　" + item.path));
  }
  $("copyReview").showModal();
  paths.scrollTop = 0;
};

$("moveCopies").onclick = async () => {
  if (busy || !copyChecks.size) return;
  $("copyReview").close();
  const picks = Array.from(copyChecks.values(), ({item, keeper}) => ({id:item.id, keep:keeper.id}));
  setBusy(true, "重新核对文件…");
  try {
    const result = await call("StoreDuplicates", picks);
    if (result.cancelled) return;
    invalidateReports();
    setBusy(false);
    openInsight("duplicates");
    showFileReceipt("store", result);
  } catch (error) {
    setBusy(false);
    openInsight("duplicates");
    showError(error);
  } finally {
    setBusy(false);
  }
};

$("cloneCopies").onclick = async () => {
  if (busy || !copyChecks.size || copyChecks.size > 500) return;
  const picks = Array.from(copyChecks.values(), ({item, keeper}) => ({id:item.id, keep:keeper.id}));
  setBusy(true, "核验哈希并执行 APFS 无损去重…");
  try {
    const result = await call("CloneDuplicates", picks);
    if (result.cancelled) return;
    invalidateReports();
    setBusy(false);
    await loadInsight();
    $("resultTitle").textContent = tr("APFS 无损去重结果", "APFS Lossless Dedup Result");
    $("delta").textContent = tr("已无损共享数据块 " + result.cloned.length + " 份 · 释放 " + format(result.bytes) + (result.skipped.length ? " · 跳过 " + result.skipped.length + " 份" : ""),
      "Deduplicated " + result.cloned.length + " copies · Freed " + format(result.bytes));
    const box = $("results");
    box.replaceChildren();
    if (result.warning) box.append(element("p", "warning", result.warning));
    for (const p of result.cloned.slice(0, 12)) box.append(element("p", "", "已无损共享　" + shorten(p)));
    $("receipt").showModal();
  } catch (error) {
    setBusy(false);
    showError(error);
  } finally {
    setBusy(false);
  }
};

function displayRules(rules) {
  $("excludeButton").textContent = "排除规则" + (rules.length ? " · " + rules.length : "");
}
$("excludeButton").onclick = async () => {
  if (busy) return;
  try {
    const rules = await call("Exclusions");
    $("excludeText").value = rules.join("\n");
    $("excludeError").textContent = "";
    $("excludeDialog").showModal();
  } catch (error) { showError(error); }
};
$("saveExclusions").onclick = async () => {
  $("saveExclusions").disabled = true;
  try {
    const rules = await call("SaveExclusions", $("excludeText").value.split(/\r?\n/));
    displayRules(rules);
    $("excludeDialog").close();
    if (view === "large") await loadFiles();
    else if (view === "insights") await loadInsight();
    else if (view === "settings") await loadSettingsView();
  } catch (error) {
    $("excludeError").textContent = error?.message || String(error);
  } finally {
    $("saveExclusions").disabled = false;
  }
};

// Shared review modal state for projects / aimodels / xcode / docker.
let reviewAction = null;

function openReviewModal({title, intro, foot, button, lines, onConfirm}) {
  $("projectTitle").textContent = title;
  $("projectReviewIntro").textContent = intro;
  $("projectReviewFoot").textContent = foot;
  $("trashProjects").textContent = button;
  const paths = $("projectPaths");
  paths.replaceChildren();
  for (const line of lines) paths.append(element("div", "", line));
  reviewAction = onConfirm;
  $("projectReview").showModal();
  paths.scrollTop = 0;
}

$("trashProjects").onclick = async () => {
  if (busy || !reviewAction) return;
  const run = reviewAction;
  reviewAction = null;
  $("projectReview").close();
  await run();
};

function showTrashReceipt(title, result, movedLabel) {
  $("resultTitle").textContent = title;
  $("delta").textContent = movedLabel + " " + result.moved.length + " 项 · " + format(result.bytes) +
    "　跳过 " + result.skipped.length + " 项";
  const details = $("results");
  details.replaceChildren();
  if (result.moved.length) details.append(element("p", "", "可从系统回收站恢复。清空前仍占用空间。"));
  for (const path of result.moved) details.append(element("p", "", "已移入　" + path));
  if (result.skipped.length) details.append(element("p", "warning", "项目有变动、可能在使用或系统无法移入，请检查后重试。"));
  for (const path of result.skipped) details.append(element("p", "", "已跳过　" + path));
  $("receipt").showModal();
}

let projectRoot = "";
let projectDays = 30;
let projectReport;
const projectChecks = new Map();

function resetProjects() {
  projectReport = undefined;
  projectChecks.clear();
  $("projectPaths").replaceChildren();
  $("reviewProjects").disabled = true;
}

$("chooseProjects").onclick = async () => {
  setBusy(true);
  try {
    const folder = await call("ChooseProjectFolder");
    if (!folder.path) return;
    projectRoot = folder.path;
    $("projectOnly").checked = false;
  } catch (error) {
    showError(error);
    return;
  } finally {
    setBusy(false);
  }
  return loadInsight();
};

for (const button of $("projectAges").children) {
  button.onclick = () => {
    if (busy || projectDays === Number(button.dataset.days)) return;
    projectDays = Number(button.dataset.days);
    for (const b of $("projectAges").children) b.setAttribute("aria-pressed", String(b === button));
    if (projectRoot) return loadInsight();
  };
}

function updateProjectCount() {
  const count = projectChecks.size;
  const bytes = Array.from(projectChecks.values()).reduce((total, item) => total + item.bytes, 0);
  $("copyCount").textContent = count > 100 ? "每次最多移动 100 个目录，请减少勾选" :
    count ? "已选 " + count + " 个目录 · " + format(bytes) : "";
  $("reviewProjects").disabled = busy || !count || count > 100;
  syncSelectAllUI();
}

function showProjects(report) {
  projectReport = report;
  projectChecks.clear();
  updateProjectCount();
  const list = $("insightRows");
  list.replaceChildren();
  list.scrollTop = 0;
  const ready = report.items.filter(item => item.id);
  const visible = $("projectOnly").checked ? ready : report.items;
  $("insightSummary").textContent = "共 " + report.items.length + " 个目录 · " + format(report.bytes);
  $("insightDetail").textContent = "可核对 " + ready.length + " 个 · " + format(report.eligibleBytes);
  if (!visible.length) {
    placeholder("insightRows", report.items.length ? "没有符合当前条件的目录，可取消「仅看可核对」查看原因。" : "没有找到常见依赖或构建目录。");
  }
  for (const item of visible) {
    const row = element("div", "row projectRow");
    const name = item.project.split(separator).pop() + " / " + item.path.split(separator).pop();
    if (item.id) {
      const check = element("input");
      check.type = "checkbox";
      check.setAttribute("aria-label", "选择 " + item.path);
      check.onchange = () => {
        if (check.checked) projectChecks.set(item.id, item);
        else projectChecks.delete(item.id);
        updateProjectCount();
      };
      row.append(check);
    } else {
      row.append(element("i", "i-lock"));
    }
    const text = element("div", "identity");
    text.append(element("span", "name", name), element("span", "path", shorten(item.path)));
    text.title = item.path;
    const meta = element("div", "projectMeta");
    const reason = item.kind === "未确认" ? item.reason : item.kind + " · " + item.reason;
    meta.append(element("span", item.id ? "ready" : "", reason),
      element("time", "", "最近修改 " + dateTime(Math.max(item.modifiedAt, item.projectAt))));
    meta.title = "项目修改 " + dateTime(item.projectAt, true) + "\n产物修改 " + dateTime(item.modifiedAt, true);
    row.append(text, meta, element("span", "value", format(item.bytes)), revealButton(item.path));
    list.append(row);
  }
}
$("projectOnly").onchange = () => { if (projectReport) { showProjects(projectReport); applyInsightFilterAndSort(); } };

$("reviewProjects").onclick = () => {
  if (busy || !projectChecks.size || projectChecks.size > 100) return;
  openReviewModal({
    title: "核对 " + projectChecks.size + " 个完整目录",
    intro: "将移动整个目录，包括手动添加的文件。请先确认能重新安装依赖或构建，并退出相关工具。",
    foot: "请从系统回收站恢复。清空系统回收站后才会释放空间。",
    button: "移到系统回收站…",
    lines: Array.from(projectChecks.values(), item => item.path + "　" + format(item.bytes)),
    onConfirm: async () => {
      setBusy(true, "重新核对项目…");
      let result;
      try {
        result = await call("TrashProjects", Array.from(projectChecks.keys()));
      } catch (error) {
        setBusy(false);
        await loadInsight();
        showError(error);
        return;
      }
      setBusy(false);
      if (result.cancelled) return;
      invalidateReports();
      await loadInsight();
      showTrashReceipt("项目清理结果", result, "已移到系统回收站");
    }
  });
};

// --- AI Models & Local Agents ---
let aiReport;
const aiChecks = new Map();

function resetAI() {
  aiReport = undefined;
  aiChecks.clear();
  $("reviewAI").disabled = true;
}

function updateAICount() {
  const count = aiChecks.size;
  const bytes = Array.from(aiChecks.values()).reduce((total, item) => total + item.exclusiveBytes, 0);
  $("copyCount").textContent = count > 100 ? "每次最多移入 100 项，请减少勾选" :
    count ? "已选 " + count + " 项 · 预计释放 " + format(bytes) : "";
  $("reviewAI").disabled = busy || !count || count > 100;
  syncSelectAllUI();
}

function showAIModels(report) {
  aiReport = report;
  aiChecks.clear();
  updateAICount();
  const list = $("insightRows");
  list.replaceChildren();
  const kind = $("aiKindGroup")?.value || "all";
  const rows = kind === "all" ? report.items : report.items.filter(item => (item.kind || "model") === kind);
  const ready = report.items.filter(item => item.id);
  $("insightSummary").textContent = "共 " + report.items.length + " 项（模型与本地 Agent）· " + format(report.bytes);
  $("insightDetail").textContent = "可核对 " + ready.length + " 项 · " + format(report.eligibleBytes);
  if (!rows.length) {
    return placeholder("insightRows", report.items.length
      ? "当前分类下暂无项目，可切换为「全部分类」查看。"
      : "未在默认位置发现本地 AI 模型或本地 Agent 缓存目录。");
  }
  const kindTag = {model: "模型", "agent-cache": "缓存", "agent-data": "只读数据"};
  for (const item of rows) {
    const row = tagRowSort(element("div", "row projectRow"), item.exclusiveBytes || item.bytes, item.modifiedAt, item.provider + " " + item.name);
    if (item.id) {
      const check = element("input");
      check.type = "checkbox";
      check.setAttribute("aria-label", "选择 " + item.name);
      check.onchange = () => {
        if (check.checked) aiChecks.set(item.id, item);
        else aiChecks.delete(item.id);
        updateAICount();
      };
      row.append(check);
    } else {
      row.append(element("i", "i-lock"));
    }
    const text = element("div", "identity");
    const nameLine = element("span", "name");
    const kLabel = kindTag[item.kind || "model"];
    nameLine.append(element("span", "tagPill", kLabel ? item.provider + " · " + kLabel : item.provider), item.name);
    const shortPath = shorten(item.path);
    const subPath = item.detail && !item.detail.startsWith(shortPath) ? item.detail + " · " + shortPath : (item.detail || shortPath);
    text.append(nameLine, element("span", "path", subPath));
    text.title = item.path + (item.detail ? "\n" + item.detail : "") + (item.sharedBlobs ? "\n总大小 " + format(item.bytes) + "，独占 " + format(item.exclusiveBytes) : "");
    const meta = element("div", "projectMeta");
    meta.append(element("span", item.id ? "ready" : "", localizeReason(item.reason)), element("time", "", dateTime(item.modifiedAt)));
    const sizeLabel = item.sharedBlobs ? format(item.exclusiveBytes) : format(item.bytes);
    const val = element("span", "value", sizeLabel);
    if (item.sharedBlobs) val.title = "独占大小 " + format(item.exclusiveBytes) + " / 含共用总计 " + format(item.bytes);
    row.append(text, meta, val, revealButton(item.path));
    list.append(row);
  }
}
$("aiKindGroup").onchange = () => { if (aiReport) { showAIModels(aiReport); applyInsightFilterAndSort(); } };

$("reviewAI").onclick = () => {
  if (busy || !aiChecks.size || aiChecks.size > 100) return;
  openReviewModal({
    title: "核对 " + aiChecks.size + " 项本地 AI 模型与 Agent 缓存",
    intro: "将移到系统回收站。Ollama 共用权重块及只读会话历史、工作树自动受保护。请先退出正在运行的模型或 Agent 进程。",
    foot: "可从系统回收站恢复。清空系统回收站后才会释放空间。",
    button: "移到系统回收站…",
    lines: Array.from(aiChecks.values(), item => "[" + item.provider + "] " + item.name + "　" + format(item.exclusiveBytes) + "\n" + item.path),
    onConfirm: async () => {
      setBusy(true, "重新核对模型与 Agent 缓存…");
      let result;
      try {
        result = await call("TrashAIModels", Array.from(aiChecks.keys()));
      } catch (error) {
        setBusy(false);
        await loadInsight();
        showError(error);
        return;
      }
      setBusy(false);
      if (result.cancelled) return;
      invalidateReports();
      await loadInsight();
      showTrashReceipt("AI 模型与 Agent 清理结果", result, "已移到系统回收站");
    }
  });
};

// --- IDE, Test Browsers & Android Caches ---
let ideReport;
const ideChecks = new Map();

function resetIDE() {
  ideReport = undefined;
  ideChecks.clear();
  $("reviewIDE").disabled = true;
}

function updateIDECount() {
  const count = ideChecks.size;
  const bytes = Array.from(ideChecks.values()).reduce((total, item) => total + item.bytes, 0);
  $("copyCount").textContent = count > 500 ? "每次最多移入 500 个目录，请减少勾选" :
    count ? "已选 " + count + " 项缓存 · " + format(bytes) : "";
  $("reviewIDE").disabled = busy || !count || count > 500;
  syncSelectAllUI();
}

function showIDECaches(report) {
  ideReport = report;
  ideChecks.clear();
  updateIDECount();
  const list = $("insightRows");
  list.replaceChildren();
  const ready = report.items.filter(item => item.id);
  const visible = $("ideOnly").checked ? ready : report.items;
  $("insightSummary").textContent = "共 " + report.items.length + " 项 · " + format(report.bytes);
  $("insightDetail").textContent = "可核对 " + ready.length + " 项 · " + format(report.eligibleBytes);
  if (!visible.length) {
    return placeholder("insightRows", report.items.length ? "当前筛选下无符合条件的缓存。" : "未在默认位置发现 JetBrains、Playwright、编辑器缓存或 Gradle Wrapper。");
  }
  for (const item of visible) {
    const row = element("div", "row projectRow");
    if (item.id) {
      const check = element("input");
      check.type = "checkbox";
      check.setAttribute("aria-label", "选择 " + item.path);
      check.onchange = () => {
        if (check.checked) ideChecks.set(item.id, item);
        else ideChecks.delete(item.id);
        updateIDECount();
      };
      row.append(check);
    } else {
      row.append(element("i", "i-lock"));
    }
    const text = element("div", "identity");
    const nameLine = element("span", "name");
    nameLine.append(element("span", "tagPill", item.category), item.name);
    text.append(nameLine, element("span", "path", item.detail ? item.detail : shorten(item.path)));
    text.title = item.path + (item.detail ? "\n" + item.detail : "");
    const meta = element("div", "projectMeta");
    meta.append(element("span", item.id ? "ready" : "", item.reason), element("time", "", dateTime(item.modifiedAt)));
    row.append(text, meta, element("span", "value", format(item.bytes)), revealButton(item.path));
    list.append(row);
  }
}
$("ideOnly").onchange = () => { if (ideReport) { showIDECaches(ideReport); applyInsightFilterAndSort(); } };

$("reviewIDE").onclick = () => {
  if (busy || !ideChecks.size || ideChecks.size > 500) return;
  openReviewModal({
    title: "核对 " + ideChecks.size + " 个 IDE 与工具缓存目录",
    intro: "将整目录移到系统回收站。请先退出相关 IDE、编辑器或测试进程，后续使用时会自动重建或重新下载。",
    foot: "可在系统回收站中恢复。清空回收站后释放空间。",
    button: "移到系统回收站…",
    lines: Array.from(ideChecks.values(), item => "[" + item.category + "] " + item.name + "　" + format(item.bytes) + "\n" + item.path),
    onConfirm: async () => {
      setBusy(true, "重新核对缓存目录…");
      let result;
      try {
        result = await call("TrashIDECaches", Array.from(ideChecks.keys()));
      } catch (error) {
        setBusy(false);
        await loadInsight();
        showError(error);
        return;
      }
      setBusy(false);
      if (result.cancelled) return;
      invalidateReports();
      await loadInsight();
      showTrashReceipt("IDE 与测试工具缓存清理结果", result, "已移到系统回收站");
    }
  });
};

// --- Xcode Development Storage (macOS) ---
let xcodeDays = 30;
let xcodeReport;
const xcodeChecks = new Map();

function resetXcode() {
  xcodeReport = undefined;
  xcodeChecks.clear();
  $("reviewXcode").disabled = true;
}

for (const button of $("xcodeAges").children) {
  button.onclick = () => {
    if (busy || xcodeDays === Number(button.dataset.days)) return;
    xcodeDays = Number(button.dataset.days);
    for (const b of $("xcodeAges").children) b.setAttribute("aria-pressed", String(b === button));
    return loadInsight();
  };
}

function updateXcodeCount() {
  const count = xcodeChecks.size;
  const bytes = Array.from(xcodeChecks.values()).reduce((total, item) => total + item.bytes, 0);
  $("copyCount").textContent = count > 100 ? "每次最多移入 100 个目录，请减少勾选" :
    count ? "已选 " + count + " 个目录 · " + format(bytes) : "";
  $("reviewXcode").disabled = busy || !count || count > 100;
  syncSelectAllUI();
}

function showXcode(report) {
  xcodeReport = report;
  xcodeChecks.clear();
  updateXcodeCount();
  const list = $("insightRows");
  list.replaceChildren();
  const ready = report.items.filter(item => item.id);
  const visible = $("xcodeOnly").checked ? ready : report.items;
  $("insightSummary").textContent = "共 " + report.items.length + " 项 · " + format(report.bytes);
  $("insightDetail").textContent = "可核对 " + ready.length + " 项 · " + format(report.eligibleBytes);
  if (!visible.length) {
    return placeholder("insightRows", report.items.length ? "当前筛选下无符合条件的 Xcode 目录，可切换为「全部」查看。" : "未在默认位置发现 Xcode 衍生数据、归档、设备符号或模拟器缓存。");
  }
  for (const item of visible) {
    const row = element("div", "row projectRow");
    if (item.id) {
      const check = element("input");
      check.type = "checkbox";
      check.setAttribute("aria-label", "选择 " + item.path);
      check.onchange = () => {
        if (check.checked) xcodeChecks.set(item.id, item);
        else xcodeChecks.delete(item.id);
        updateXcodeCount();
      };
      row.append(check);
    } else {
      row.append(element("i", "i-lock"));
    }
    const text = element("div", "identity");
    const nameLine = element("span", "name");
    nameLine.append(element("span", "tagPill", item.category), item.name);
    text.append(nameLine, element("span", "path", item.detail ? shorten(item.detail) : shorten(item.path)));
    text.title = item.path + (item.detail ? "\n" + item.detail : "");
    const meta = element("div", "projectMeta");
    meta.append(element("span", item.id ? "ready" : "", item.reason), element("time", "", dateTime(item.modifiedAt)));
    row.append(text, meta, element("span", "value", format(item.bytes)), revealButton(item.path));
    list.append(row);
  }
}
$("xcodeOnly").onchange = () => { if (xcodeReport) { showXcode(xcodeReport); applyInsightFilterAndSort(); } };

$("reviewXcode").onclick = () => {
  if (busy || !xcodeChecks.size || xcodeChecks.size > 100) return;
  openReviewModal({
    title: "核对 " + xcodeChecks.size + " 个 Xcode 开发目录",
    intro: "将整目录移到废纸篓。请先退出 Xcode 和模拟器，下次构建或调试设备时会自动重建缓存。",
    foot: "可在废纸篓中恢复。清倒废纸篓后释放空间。",
    button: "移到废纸篓…",
    lines: Array.from(xcodeChecks.values(), item => "[" + item.category + "] " + item.name + "　" + format(item.bytes) + "\n" + item.path),
    onConfirm: async () => {
      setBusy(true, "重新核对 Xcode 目录…");
      let result;
      try {
        result = await call("TrashXcode", Array.from(xcodeChecks.keys()));
      } catch (error) {
        setBusy(false);
        await loadInsight();
        showError(error);
        return;
      }
      setBusy(false);
      if (result.cancelled) return;
      invalidateReports();
      await loadInsight();
      showTrashReceipt("Xcode 清理结果", result, "已移到废纸篓");
    }
  });
};

// --- Docker / Container Engines ---
let containerReport;
const containerChecks = new Map();

function resetContainers() {
  containerReport = undefined;
  containerChecks.clear();
  $("reviewContainers").disabled = true;
}

function updateContainerCount() {
  const count = containerChecks.size;
  const bytes = Array.from(containerChecks.values()).reduce((total, item) => total + item.bytes, 0);
  $("copyCount").textContent = count > 200 ? "每次最多清理 200 项，请减少勾选" :
    count ? "已选 " + count + " 项 · 预计回收 " + format(bytes) : "";
  $("reviewContainers").disabled = busy || !count || count > 200;
  syncSelectAllUI();
}

function showContainers(report) {
  containerReport = report;
  containerChecks.clear();
  updateContainerCount();
  const list = $("insightRows");
  list.replaceChildren();
  const ready = report.items.filter(item => item.id);
  const visible = $("dockerOnly").checked ? ready : report.items;
  const engNames = (report.engines || []).map(e => e.name).join("、");
  $("insightSummary").textContent = report.engines?.length
    ? "已连接 " + engNames + " · 共 " + report.items.length + " 项"
    : "未检测到运行中的本机容器引擎";
  $("insightDetail").textContent = "可清理 " + ready.length + " 项 · " + format(report.eligibleBytes);
  if (!report.engines?.length) {
    return placeholder("insightRows", "未发现运行中的 OrbStack、Docker Desktop、Colima、Rancher Desktop 或 Podman 本地套接字。启动容器引擎后点击「重新扫描」。");
  }
  if (!visible.length) {
    return placeholder("insightRows", report.items.length ? "没有符合当前筛选的可清理项。" : "当前容器引擎暂无镜像、容器或闲置构建缓存。");
  }
  const kindLabel = {"build-cache": "构建缓存", container: "容器", image: "镜像"};
  for (const item of visible) {
    const row = element("div", "row projectRow");
    if (item.id) {
      const check = element("input");
      check.type = "checkbox";
      check.setAttribute("aria-label", "选择 " + item.name);
      check.onchange = () => {
        if (check.checked) containerChecks.set(item.id, item);
        else containerChecks.delete(item.id);
        updateContainerCount();
      };
      row.append(check);
    } else {
      row.append(element("i", "i-lock"));
    }
    const text = element("div", "identity");
    const nameLine = element("span", "name");
    nameLine.append(element("span", "tagPill", item.engine + " · " + (kindLabel[item.kind] || item.kind)), item.name);
    text.append(nameLine, element("span", "path", item.detail));
    text.title = item.name + "\n" + item.detail;
    const meta = element("div", "projectMeta");
    meta.append(element("span", item.id ? "ready" : "", item.reason), element("time", "", dateTime(item.modifiedAt)));
    row.append(text, meta, element("span", "value", format(item.bytes)));
    list.append(row);
  }
}
$("dockerOnly").onchange = () => { if (containerReport) { showContainers(containerReport); applyInsightFilterAndSort(); } };

$("reviewContainers").onclick = () => {
  if (busy || !containerChecks.size || containerChecks.size > 200) return;
  openReviewModal({
    title: "核对 " + containerChecks.size + " 项容器资源",
    intro: "将由本机容器引擎直接移除，不经过回收站。运行中的容器与挂载数据卷保持不变。",
    foot: "操作前会再次核对容器与镜像引用状态。虚拟磁盘空间回收可能有延迟。",
    button: "确认由引擎清理…",
    lines: Array.from(containerChecks.values(), item => "[" + item.engine + "] " + item.name + "　" + format(item.bytes)),
    onConfirm: async () => {
      setBusy(true, "由容器引擎清理中…");
      let result;
      try {
        result = await call("CleanContainers", Array.from(containerChecks.keys()));
      } catch (error) {
        setBusy(false);
        await loadInsight();
        showError(error);
        return;
      }
      setBusy(false);
      if (result.cancelled) return;
      invalidateReports();
      await loadInsight();
      $("resultTitle").textContent = "容器清理结果";
      $("delta").textContent = "预计回收 " + format(result.reclaimed);
      const details = $("results");
      details.replaceChildren();
      for (const r of result.results) {
        details.append(element("p", r.incomplete ? "warning" : "", r.name + " · " + r.detail));
      }
      $("receipt").showModal();
    }
  });
};

// --- Git Worktrees (Single Repo & Multi-Repo Workspace) ---
$("chooseRepo").onclick = async () => {
  setBusy(true);
  try {
    const folder = await call("ChooseWorktreeRepo");
    if (!folder.path) return;
    worktreeRoot = folder.path;
  } catch (error) {
    showError(error);
    return;
  } finally {
    setBusy(false);
  }
  return loadInsight();
};

function showWorktrees(report) {
  const count = report.items.filter(item => item.id).length;
  const prunable = report.items.filter(item => item.pruneId).length;
  $("insightSummary").textContent = report.workspace
    ? "已检查 " + report.reposScanned + " 个仓库 · " + report.items.length + " 个工作树"
    : report.items.length + " 个工作树 · 不含 Git 元数据";
  $("insightDetail").textContent = "可核对 " + count + " 个 · " + format(report.eligibleBytes) + (prunable ? " · 失效登记 " + prunable + " 条" : "");
  if (!report.items.length) {
    return placeholder("insightRows", report.workspace
      ? "已扫描 " + report.reposScanned + " 个仓库，均未发现附加的 Git 工作树。"
      : "未发现关联工作树。");
  }
  for (const item of report.items) {
    const row = element("div", "row worktreeRow");
    const text = element("div", "identity");
    const baseName = item.main ? "主工作树" : item.path.split(separator).pop();
    const nameLine = element("span", "name");
    if (report.workspace && item.repo) nameLine.append(element("span", "tagPill", item.repo));
    nameLine.append(baseName + "　" + (item.branch || "未知分支"));
    const subText = item.detail ? shorten(item.path) + " · 含 " + item.detail : shorten(item.path);
    text.append(nameLine, element("span", "path", subText));
    text.title = item.path + "\n" + item.branch + "  " + item.head + (item.detail ? "\n发现：" + item.detail : "");
    const meta = element("div", "projectMeta");
    if (item.id) {
      const button = element("button", "removeWorktree", "核对移除…");
      button.title = "工作树干净，本地远端跟踪分支包含当前提交。点击核对完整路径。";
      button.onclick = () => removeWorktree(item);
      meta.append(button);
    } else if (item.pruneId) {
      const button = element("button", "removeWorktree", "清理登记…");
      button.title = "原工作目录已不存在，仅移除 .git/worktrees 中的失效登记。";
      button.onclick = () => pruneWorktree(item);
      meta.append(button);
    } else {
      const reason = element("span", "", item.reason);
      reason.title = item.reason + (item.detail ? "：" + item.detail : "");
      meta.append(reason);
    }
    if (item.modifiedAt) meta.append(element("time", "", dateTime(item.modifiedAt)));
    meta.title = "最近修改时间（不含 Git 元数据）";
    row.append(text, meta, element("span", "value", item.missing ? "—" : format(item.bytes)),
      item.missing ? element("span", "row-action") : revealButton(item.path));
    $("insightRows").append(row);
  }
}

async function removeWorktree(item) {
  if (busy || !item.id) return;
  setBusy(true, "复核工作树…");
  let moved, failure;
  try {
    moved = await call("RemoveWorktree", item.id);
  } catch (error) {
    failure = error;
  } finally {
    setBusy(false);
  }
  if (!moved && !failure) return;
  invalidateReports();
  await loadInsight();
  if (failure) return showError(failure);
  $("resultTitle").textContent = "已移除 Git 工作树";
  $("delta").textContent = item.branch + " · 原占用 " + format(item.bytes);
  $("results").replaceChildren(element("p", "", item.path), element("p", "", "工作目录已由 Git 直接移除。分支与远端仓库保持不变。"));
  $("receipt").showModal();
}

async function pruneWorktree(item) {
  if (busy || !item.pruneId) return;
  setBusy(true, "核对失效登记…");
  let pruned, failure;
  try {
    pruned = await call("PruneWorktree", item.pruneId);
  } catch (error) {
    failure = error;
  } finally {
    setBusy(false);
  }
  if (!pruned && !failure) return;
  await loadInsight();
  if (failure) return showError(failure);
  $("resultTitle").textContent = "已清理失效工作树登记";
  $("delta").textContent = item.branch;
  $("results").replaceChildren(element("p", "", item.path), element("p", "", "已移除 .git/worktrees 中的失效登记目录，分支与其余工作树保持不变。"));
  $("receipt").showModal();
}

// --- Toolchains (nvm / fnm / pyenv / uv / rustup / Go / Homebrew) ---
let toolchainReport = null;
const toolchainChecks = new Map();

function resetToolchains() {
  toolchainChecks.clear();
  $("reviewToolchains").disabled = true;
}

function updateToolchainCount() {
  const count = toolchainChecks.size;
  const bytes = Array.from(toolchainChecks.values()).reduce((sum, item) => sum + item.bytes, 0);
  $("copyCount").textContent = count > 100 ? "每次最多移入 100 个版本，请减少勾选" :
    count ? "已选 " + count + " 个历史版本 · " + format(bytes) : "";
  $("reviewToolchains").disabled = busy || !count || count > 100;
  syncSelectAllUI();
}

function showToolchains(report) {
  toolchainReport = report;
  toolchainChecks.clear();
  updateToolchainCount();
  const only = $("toolchainOnly").checked;
  const rows = only ? report.items.filter(item => item.id) : report.items;
  const ready = report.items.filter(item => item.id).length;
  $("insightSummary").textContent = report.items.length + " 个版本 · 共 " + format(report.bytes);
  $("insightDetail").textContent = "可核对历史版本 " + ready + " 个 · " + format(report.eligibleBytes);
  const list = $("insightRows");
  list.replaceChildren();
  if (!rows.length) {
    return placeholder("insightRows", report.items.length ? "勾选状态下暂无可移入回收站的历史版本。" : "未在默认位置发现多版本工具链（nvm / fnm / pyenv / uv / rustup / Go / Homebrew）。");
  }
  for (const item of rows) {
    const row = element("div", "row projectRow");
    if (item.id) {
      const check = element("input");
      check.type = "checkbox";
      check.setAttribute("aria-label", "选择 " + item.manager + " " + item.version);
      check.onchange = () => {
        if (check.checked) toolchainChecks.set(item.id, item);
        else toolchainChecks.delete(item.id);
        updateToolchainCount();
      };
      row.append(check);
    } else {
      row.append(element("i", "i-lock"));
    }
    const text = element("div", "identity");
    const nameLine = element("span", "name");
    nameLine.append(element("span", "tagPill", item.manager + " · " + item.runtime), item.version);
    text.append(nameLine, element("span", "path", shorten(item.path)));
    text.title = item.path + (item.command ? "\n建议命令：" + item.command : "");
    const meta = element("div", "projectMeta");
    meta.append(element("span", item.id ? "ready" : "", localizeReason(item.reason)), element("time", "", dateTime(item.modifiedAt)));
    row.append(text, meta, element("span", "value", format(item.bytes)));
    if (item.command && !item.id) {
      const copyBtn = element("button", "subtle cmdCopy", "复制命令");
      copyBtn.onclick = () => {
        navigator.clipboard?.writeText(item.command);
        copyBtn.textContent = "已复制";
        setTimeout(() => { copyBtn.textContent = "复制命令"; }, 1600);
      };
      row.append(copyBtn);
    }
    row.append(revealButton(item.path));
    list.append(row);
  }
}
$("toolchainOnly").onchange = () => { if (toolchainReport) { showToolchains(toolchainReport); applyInsightFilterAndSort(); } };

$("reviewToolchains").onclick = () => {
  if (busy || !toolchainChecks.size || toolchainChecks.size > 100) return;
  openReviewModal({
    title: "核对 " + toolchainChecks.size + " 个历史工具链版本",
    intro: "当前激活或默认版本已自动保护。确认后会再次核对路径、保护白名单与文件占用。",
    foot: "移到系统回收站，清倒前可恢复。",
    button: "移到系统回收站…",
    lines: Array.from(toolchainChecks.values(), item => "[" + item.manager + "] " + item.runtime + " " + item.version + "　" + format(item.bytes) + " · " + item.path),
    onConfirm: async () => {
      setBusy(true, "核对并移入系统回收站…");
      let result;
      try {
        result = await call("TrashToolchains", Array.from(toolchainChecks.keys()));
      } catch (error) {
        setBusy(false);
        await loadInsight();
        showError(error);
        return;
      }
      setBusy(false);
      if (result.cancelled) return;
      invalidateReports();
      await loadInsight();
      showTrashReceipt("工具链清理结果", result, "已移到系统回收站");
    }
  });
};

// --- Browser, Messenger, Logs & iCloud Local Caches ---
let appCacheReport = null;
const appCacheTrashChecks = new Map();
const appCacheEvictChecks = new Map();

function resetAppCaches() {
  appCacheTrashChecks.clear();
  appCacheEvictChecks.clear();
  $("reviewAppCaches").disabled = true;
  $("evictICloud").disabled = true;
}

function updateAppCacheCount() {
  const tc = appCacheTrashChecks.size;
  const ec = appCacheEvictChecks.size;
  const tBytes = Array.from(appCacheTrashChecks.values()).reduce((sum, item) => sum + item.bytes, 0);
  const eBytes = Array.from(appCacheEvictChecks.values()).reduce((sum, item) => sum + item.bytes, 0);
  const parts = [];
  if (tc) parts.push("回收站 " + tc + " 项 (" + format(tBytes) + ")");
  if (ec) parts.push("释放本地副本 " + ec + " 项 (" + format(eBytes) + ")");
  $("copyCount").textContent = parts.join(" · ");
  $("reviewAppCaches").disabled = busy || !tc || tc > 100;
  $("evictICloud").disabled = busy || !ec || ec > 100;
  syncSelectAllUI();
}

function showAppCaches(report) {
  appCacheReport = report;
  appCacheTrashChecks.clear();
  appCacheEvictChecks.clear();
  updateAppCacheCount();
  const group = $("appCacheGroup").value;
  const rows = group === "all" ? report.items : report.items.filter(item => item.group === group);
  const ready = report.items.filter(item => item.id).length;
  $("insightSummary").textContent = report.items.length + " 项 · 共 " + format(report.bytes);
  $("insightDetail").textContent = "可核对释放 " + ready + " 项 · " + format(report.eligibleBytes);
  const list = $("insightRows");
  list.replaceChildren();
  if (!rows.length) {
    return placeholder("insightRows", report.items.length ? "当前分类下暂无项目。" : "暂未发现显著的浏览器、通讯缓存、应用日志或 iCloud 本地大副本。");
  }
  const groupLabels = {browser: "浏览器", messenger: "通讯", logs: "日志", icloud: "iCloud"};
  for (const item of rows) {
    const row = element("div", "row projectRow");
    if (item.id) {
      const check = element("input");
      check.type = "checkbox";
      check.setAttribute("aria-label", "选择 " + item.name);
      check.onchange = () => {
        const targetMap = item.action === "evict" ? appCacheEvictChecks : appCacheTrashChecks;
        if (check.checked) targetMap.set(item.id, item);
        else targetMap.delete(item.id);
        updateAppCacheCount();
      };
      row.append(check);
    } else {
      row.append(element("i", "i-lock"));
    }
    const text = element("div", "identity");
    const nameLine = element("span", "name");
    nameLine.append(element("span", "tagPill", (groupLabels[item.group] || item.group) + " · " + item.app), item.name);
    text.append(nameLine, element("span", "path", item.detail ? item.detail + " · " + shorten(item.path) : shorten(item.path)));
    text.title = item.path + (item.detail ? "\n" + item.detail : "");
    const meta = element("div", "projectMeta");
    meta.append(element("span", item.id ? "ready" : "", localizeReason(item.reason)), element("time", "", dateTime(item.modifiedAt)));
    row.append(text, meta, element("span", "value", format(item.bytes)));
    if (mac && item.group === "icloud") {
      attachQuickLook(row, item.path);
      row.append(quickLookButton(item.path));
    }
    row.append(revealButton(item.path));
    list.append(row);
  }
}
$("appCacheGroup").onchange = () => { if (appCacheReport) { showAppCaches(appCacheReport); applyInsightFilterAndSort(); } };

$("reviewAppCaches").onclick = () => {
  if (busy || !appCacheTrashChecks.size || appCacheTrashChecks.size > 100) return;
  openReviewModal({
    title: "核对 " + appCacheTrashChecks.size + " 项浏览器、通讯或日志缓存",
    intro: "请先退出对应浏览器或通讯软件。仅清理缓存与日志目录，不触碰聊天记录数据库、书签或密码。",
    foot: "移到系统回收站，清倒前可恢复。",
    button: "移到系统回收站…",
    lines: Array.from(appCacheTrashChecks.values(), item => "[" + item.app + "] " + item.name + "　" + format(item.bytes) + " · " + item.path),
    onConfirm: async () => {
      setBusy(true, "核对并移入系统回收站…");
      let result;
      try {
        result = await call("TrashAppCaches", Array.from(appCacheTrashChecks.keys()));
      } catch (error) {
        setBusy(false);
        await loadInsight();
        showError(error);
        return;
      }
      setBusy(false);
      if (result.cancelled) return;
      invalidateReports();
      await loadInsight();
      showTrashReceipt("浏览器与通讯缓存清理结果", result, "已移到系统回收站");
    }
  });
};

$("evictICloud").onclick = () => {
  if (busy || !appCacheEvictChecks.size || appCacheEvictChecks.size > 100) return;
  openReviewModal({
    title: "释放 " + appCacheEvictChecks.size + " 个 iCloud 本地副本",
    intro: "将通过 macOS brctl evict 仅释放这些文件占用的本地磁盘块。云端原文件完整保留，下次打开时会自动按需下载。",
    foot: "不删除任何云端数据，也不会进入回收站。",
    button: "仅释放本地副本…",
    lines: Array.from(appCacheEvictChecks.values(), item => item.name + "　" + format(item.bytes) + " · " + item.path),
    onConfirm: async () => {
      setBusy(true, "正在释放 iCloud 本地副本…");
      let result;
      try {
        result = await call("EvictICloudFiles", Array.from(appCacheEvictChecks.keys()));
      } catch (error) {
        setBusy(false);
        await loadInsight();
        showError(error);
        return;
      }
      setBusy(false);
      if (result.cancelled) return;
      invalidateReports();
      await loadInsight();
      showTrashReceipt("iCloud 本地副本释放结果", result, "已释放本地副本");
    }
  });
};

// --- Leftover Installers (.dmg / .pkg / .iso / .xip) ---
const installerChecks = new Map();

function resetInstallers() {
  installerChecks.clear();
  $("reviewInstallers").disabled = true;
}

function updateInstallerCount() {
  const count = installerChecks.size;
  const bytes = Array.from(installerChecks.values()).reduce((sum, item) => sum + item.bytes, 0);
  $("copyCount").textContent = count > 200 ? "每次最多移入 200 个安装包，请减少勾选" :
    count ? "已选 " + count + " 个安装包 · " + format(bytes) : "";
  $("reviewInstallers").disabled = busy || !count || count > 200;
  syncSelectAllUI();
}

function showInstallers(report) {
  installerChecks.clear();
  updateInstallerCount();
  const ready = report.items.filter(item => item.id).length;
  $("insightSummary").textContent = report.items.length + " 个遗留安装包 · 共 " + format(report.bytes);
  $("insightDetail").textContent = "可移入回收站 " + ready + " 个 · " + format(report.eligibleBytes);
  const list = $("insightRows");
  list.replaceChildren();
  if (!report.items.length) {
    return placeholder("insightRows", "下载、桌面与文稿目录中未发现遗留的 .dmg / .pkg / .iso / .xip 安装包。");
  }
  for (const item of report.items) {
    const row = element("div", "row projectRow");
    if (item.id) {
      const check = element("input");
      check.type = "checkbox";
      check.setAttribute("aria-label", "选择 " + item.name);
      check.onchange = () => {
        if (check.checked) installerChecks.set(item.id, item);
        else installerChecks.delete(item.id);
        updateInstallerCount();
      };
      row.append(check);
    } else {
      row.append(element("i", "i-lock"));
    }
    const text = element("div", "identity");
    const nameLine = element("span", "name");
    nameLine.append(element("span", "tagPill", item.source + " · ." + item.ext), item.name);
    text.append(nameLine, element("span", "path", shorten(item.path)));
    text.title = item.path;
    const meta = element("div", "projectMeta");
    meta.append(element("span", item.id ? "ready" : "", localizeReason(item.reason)), element("time", "", dateTime(item.modifiedAt)));
    row.append(text, meta, element("span", "value", format(item.bytes)));
    if (mac) {
      attachQuickLook(row, item.path);
      row.append(quickLookButton(item.path));
    }
    row.append(revealButton(item.path));
    list.append(row);
  }
}

$("reviewInstallers").onclick = () => {
  if (busy || !installerChecks.size || installerChecks.size > 200) return;
  openReviewModal({
    title: "核对 " + installerChecks.size + " 个遗留安装包",
    intro: "确认相关软件已完成安装后即可安全移到系统回收站。当前已挂载的 .dmg 镜像已自动保护。",
    foot: "移到系统回收站，清倒前可恢复。",
    button: "移到系统回收站…",
    lines: Array.from(installerChecks.values(), item => item.name + "　" + format(item.bytes) + " · " + item.path),
    onConfirm: async () => {
      setBusy(true, "核对并移入系统回收站…");
      let result;
      try {
        result = await call("TrashInstallers", Array.from(installerChecks.keys()));
      } catch (error) {
        setBusy(false);
        await loadInsight();
        showError(error);
        return;
      }
      setBusy(false);
      if (result.cancelled) return;
      invalidateReports();
      await loadInsight();
      showTrashReceipt("遗留安装包清理结果", result, "已移到系统回收站");
    }
  });
};

// --- Unpacked Redundant Archives & VM Disk Images ---
const archiveChecks = new Map();

function resetArchives() {
  archiveChecks.clear();
  $("reviewArchives").disabled = true;
}

function updateArchiveCount() {
  const count = archiveChecks.size;
  const bytes = Array.from(archiveChecks.values()).reduce((sum, item) => sum + item.bytes, 0);
  $("copyCount").textContent = count > 200 ? "每次最多移入 200 个压缩包，请减少勾选" :
    count ? "已选 " + count + " 个已解压压缩包 · " + format(bytes) : "";
  $("reviewArchives").disabled = busy || !count || count > 200;
  syncSelectAllUI();
}

function showArchives(report) {
  archiveChecks.clear();
  updateArchiveCount();
  const ready = report.items.filter(item => item.id).length;
  $("insightSummary").textContent = report.items.length + " 项 · 共 " + format(report.bytes);
  $("insightDetail").textContent = "已解压压缩包 " + ready + " 个 · " + format(report.eligibleBytes);
  const list = $("insightRows");
  list.replaceChildren();
  if (!report.items.length) {
    return placeholder("insightRows", "未发现同级已有解压目录的压缩包（≥ 5 MiB），也未发现大型虚拟磁盘镜像。");
  }
  for (const item of report.items) {
    const row = tagRowSort(element("div", "row projectRow"), item.bytes, item.modifiedAt, item.name);
    if (item.id) {
      const check = element("input");
      check.type = "checkbox";
      check.setAttribute("aria-label", "选择 " + item.name);
      check.onchange = () => {
        if (check.checked) archiveChecks.set(item.id, item);
        else archiveChecks.delete(item.id);
        updateArchiveCount();
      };
      row.append(check);
    } else {
      row.append(element("i", "i-lock"));
    }
    const text = element("div", "identity");
    const nameLine = element("span", "name");
    nameLine.append(element("span", "tagPill", item.kind === "vm" ? "虚拟磁盘" : "已解压压缩包"), item.name);
    text.append(nameLine, element("span", "path", item.detail || shorten(item.path)));
    text.title = item.path + (item.detail ? "\n" + item.detail : "");
    const meta = element("div", "projectMeta");
    meta.append(element("span", item.id ? "ready" : "", localizeReason(item.reason)), element("time", "", dateTime(item.modifiedAt)));
    row.append(text, meta, element("span", "value", format(item.bytes)));
    if (item.command) {
      const copyBtn = element("button", "subtle cmdCopy", "复制指引");
      copyBtn.onclick = () => {
        navigator.clipboard?.writeText(item.command);
        copyBtn.textContent = "已复制";
        setTimeout(() => { copyBtn.textContent = "复制指引"; }, 1600);
      };
      row.append(copyBtn);
    }
    if (mac && item.kind === "archive") {
      attachQuickLook(row, item.path);
      row.append(quickLookButton(item.path));
    }
    row.append(revealButton(item.path));
    list.append(row);
  }
}

$("reviewArchives").onclick = () => {
  if (busy || !archiveChecks.size || archiveChecks.size > 200) return;
  openReviewModal({
    title: "核对 " + archiveChecks.size + " 个已解压压缩包",
    intro: "这些压缩包同级已存在同名解压目录。仅移走压缩包本身，不触碰解压后的目录。",
    foot: "移到系统回收站，清倒前可恢复。",
    button: "移到系统回收站…",
    lines: Array.from(archiveChecks.values(), item => item.name + "　" + format(item.bytes) + " · " + item.path),
    onConfirm: async () => {
      setBusy(true, "核对并移入系统回收站…");
      let result;
      try {
        result = await call("TrashArchives", Array.from(archiveChecks.keys()));
      } catch (error) {
        setBusy(false);
        await loadInsight();
        showError(error);
        return;
      }
      setBusy(false);
      if (result.cancelled) return;
      invalidateReports();
      await loadInsight();
      showTrashReceipt("已解压压缩包清理结果", result, "已移到系统回收站");
    }
  });
};

// --- Multi-Snapshot Timeline Comparison ---
let timelineSnaps = [];

async function loadTimelineView() {
  timelineSnaps = await call("TimelineSnapshots");
  const fromSel = $("timelineFrom");
  const toSel = $("timelineTo");
  fromSel.replaceChildren();
  toSel.replaceChildren();
  if (timelineSnaps.length < 2) {
    $("timelineBar").hidden = true;
    $("insightSummary").textContent = "已保存 " + timelineSnaps.length + " 份目录快照";
    $("insightDetail").textContent = "至少需要 2 份快照才可对比";
    return placeholder("insightRows", timelineSnaps.length === 1
      ? "已保存 1 份快照（" + dateTime(timelineSnaps[0].at, true) + "）。过一段时间后点击「记录目录快照」（或开启定时守护）即可对比期间暴涨的目录。"
      : "点击上方「记录目录快照」建立第一份目录快照；开启设置页定时守护后也会自动按周期留档。");
  }
  $("timelineBar").hidden = false;
  for (const s of timelineSnaps) {
    const label = dateTime(s.at) + " · " + s.label + " (可用 " + format(s.available) + ")";
    fromSel.add(new Option(label, s.id));
    toSel.add(new Option(label, s.id));
  }
  toSel.selectedIndex = 0;
  fromSel.selectedIndex = Math.min(1, timelineSnaps.length - 1);
  await renderTimelineDiff();
}

async function renderTimelineDiff() {
  const fromID = $("timelineFrom").value;
  const toID = $("timelineTo").value;
  if (!fromID || !toID || fromID === toID) {
    $("timelineSummary").textContent = "请选择两份不同的快照";
    return placeholder("insightRows", "请选择两份不同时间的快照进行对比。");
  }
  const diff = await call("CompareTimeline", fromID, toID);
  $("timelineSummary").textContent = "可用空间变化 " + spaceDelta(diff.freeDelta) + " · 目录净变化 " + spaceDelta(diff.netDelta);
  $("insightSummary").textContent = "变化目录 " + diff.items.length + " 个 · 增长 Top " + diff.topGrown.length;
  $("insightDetail").textContent = dateTime(diff.from.at) + " → " + dateTime(diff.to.at);
  const list = $("insightRows");
  list.replaceChildren();
  if (!diff.items.length) {
    return placeholder("insightRows", "两份快照之间各目录占用没有显著变化。");
  }
  for (const item of diff.items) {
    const row = element("div", "row");
    const text = element("div", "identity");
    text.append(element("span", "name", item.name), element("span", "path", shorten(item.path) + " · " + format(item.before) + " → " + format(item.after)));
    text.title = item.path;
    const deltaEl = element("span", "delta " + (item.delta > 0 ? "loss" : "gain"), spaceDelta(item.delta));
    row.append(text, element("span", "value", format(item.after)), deltaEl, revealButton(item.path));
    list.append(row);
  }
}

$("timelineFrom").onchange = () => renderTimelineDiff().catch(showError);
$("timelineTo").onchange = () => renderTimelineDiff().catch(showError);
$("takeTimelineBtn").onclick = async () => {
  if (busy) return;
  setBusy(true, "正在记录目录快照…");
  try {
    await call("TakeTimelineSnapshot", "手动快照");
  } catch (err) {
    setBusy(false);
    showError(err);
    return;
  }
  setBusy(false);
  return loadInsight();
};

// Unified live filter, sort, and select-all for Deep Analysis lists
$("insightSearch").oninput = () => applyInsightFilterAndSort();
$("insightSort").onchange = () => applyInsightFilterAndSort();
$("insightSelectAll").onclick = () => toggleSelectAllVisible();
$("insightHeaderAll").onchange = () => toggleSelectAllVisible($("insightHeaderAll").checked);

initSpaceChart();
start().catch(showError);
call("Exclusions").then(displayRules).catch(showError);
