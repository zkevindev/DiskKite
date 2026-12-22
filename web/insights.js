let insightMode = "duplicates";
let duplicateRoot = "";
let worktreeRoot = "";
const insightModes = ["duplicates", "projects", "worktrees", "residuals", "history"];

function setInsightBusy(active) {
  for (const id of ["insights", ...insightModes, "chooseRepo", "chooseDuplicates", "duplicateMinimum", "recordSpace", "chooseProjects", "projectOnly"]) {
    $(id).disabled = active;
  }
  for (const button of $("projectAges").children) button.disabled = active;
  $("reviewProjects").disabled = active || !projectChecks.size || projectChecks.size > 10;
  if (view === "insights" && insightMode === "projects" && !projectRoot) $("refresh").hidden = true;
  for (const id of ["trendMode","growthAction","growthReset","growthClear","growthFilter"]) $(id).disabled = active;
  if (view === "insights" && trackingGrowth()) $("refresh").hidden = true;
  if (view === "insights" && insightMode === "worktrees" && !worktreeRoot) $("refresh").hidden = true;
  for (const button of document.querySelectorAll(".removeWorktree")) button.disabled = active;
  $("excludeButton").disabled = active;
  $("reviewCopies").disabled = active || !copyChecks.size || copyChecks.size > 500;
  if (view === "insights" && insightMode === "duplicates" && !duplicateRoot) $("refresh").hidden = true;
}

function openInsight(mode) {
  if (busy) return;
  insightMode = mode;
  $("excludeButton").hidden = mode !== "duplicates";
  resetCopies();
  resetProjects();
  for (const id of insightModes) $(id).setAttribute("aria-pressed", String(id === mode));
  $("duplicateMinimum").hidden = $("chooseDuplicates").hidden = mode !== "duplicates";
  $("projectTools").hidden = $("chooseProjects").hidden = $("reviewProjects").hidden = mode !== "projects";
  $("chooseRepo").hidden = mode !== "worktrees";
  $("trendMode").hidden = mode !== "history";
  $("recordSpace").hidden = mode !== "history" || trackingGrowth();
  $("growthAction").hidden = !trackingGrowth();
  $("growthBar").hidden = $("growthReset").hidden = $("growthClear").hidden = true;
  $("insightNote").textContent = {
    duplicates: "优先保留无副本后缀、修改较新、路径较短的文件。请逐组核对，默认不勾选。",
    projects: "按项目与产物的最近修改时间筛选。整目录移到系统回收站，可能需要重装依赖或重新构建。",
    worktrees: "仅核对本地远端跟踪记录，可能过期。Git 直接移除整个工作目录，跳过回收站。保留分支。",
    residuals: "安装位置可能不在检查范围内，目录也可能含有个人数据。请先核实归属，切勿据此直接删除。",
    history: "仅在点击「记录当前容量」时保存时间、总容量和可用空间。最近 90 条记录保存在本机 ~/.diskkite/space.json。"
  }[mode];
  if (mode === "worktrees" && !worktreeRoot) {
    setBusy(false);
    $("feedback").hidden = true;
    $("insightScope").textContent = "支持 GitHub 和其他本地 Git 仓库，需已安装 Git";
    $("insightSummary").textContent = "工作树占用";
    $("insightDetail").textContent = "";
    placeholder("insightRows", "选择一个仓库根目录，查看关联工作树、分支和保留原因。");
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
  row.append(revealButton(item.path));
  return row;
}

function showDuplicates(result) {
  $("insightSummary").textContent = result.count + " 组 · 副本逻辑大小 " + format(result.extraBytes);
  $("insightDetail").textContent = result.count > result.groups.length ? "仅显示前 " + result.groups.length + " 组" : "文件最近修改";
  if (!result.count) return placeholder("insightRows", "当前大小范围内未发现重复文件。");
  $("reviewCopies").hidden = result.readOnly;
  $("insightNote").textContent = result.readOnly ?
    "仅个人目录下的下载、桌面、文档和媒体目录中符合条件的普通文件可移动。受保护路径和未完整列出的组只读。" :
    "优先保留无副本后缀、修改较新、路径较短的文件。勾选的副本将移到回收区。";
  const list = $("insightRows");
  for (const group of result.groups) {
    const box = element("details");
    const summary = element("summary", "", group.count + " 份 × " + format(group.size) +
      "　·　副本 " + format((group.count - 1) * group.size));
    const name = group.copies[0].path.split(separator).pop();
    summary.append(element("span", "sampleName", name));
    summary.title = name;
    box.append(summary);
    function populate() {
      populateCopies(box, group);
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
}

function showResiduals(result) {
  $("insightSummary").textContent = "疑似残留 " + result.count + " 项 · " + format(result.bytes);
  $("insightDetail").textContent = "最近修改　 /　 占用空间";
  if (!result.count) return placeholder("insightRows", "已核实的目录中未发现符合条件的项目。");
  for (const item of result.items) {
    $("insightRows").append(insightRow(item, item.path.split(separator).pop() + " · " + item.kind));
  }
}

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

async function loadInsight(save = false) {
  if (busy) return;
  resetCopies();
  resetProjects();
  if (trackingGrowth()) return growthTask("load");
  const worktrees = insightMode === "worktrees";
  if (worktrees && !worktreeRoot) return openInsight(insightMode);
  const projects = insightMode === "projects";
  if (projects && !projectRoot) return openInsight(insightMode);
  const duplicates = insightMode === "duplicates";
  const history = insightMode === "history";
  if (duplicates && !duplicateRoot) return openInsight(insightMode);
  const source = mac ? "应用缓存和日志" : separator === "\\" ? "Windows 应用包数据" : "Flatpak 数据";
  $("insightScope").textContent = worktrees ? worktreeRoot : projects ? projectRoot : duplicates ? duplicateRoot : history ?
    $("volumeName").textContent + " · 折线按记录顺序从左到右，明细按最新优先" :
    source + " · 未匹配到已安装应用，且至少 30 天未修改";
  $("insightSummary").textContent = "正在读取…";
  $("insightDetail").textContent = "";
  const list = $("insightRows");
  list.replaceChildren();
  list.scrollTop = 0;
  if (!history) pendingScan = new AbortController();
  setBusy(true, history ? "读取容量…" : worktrees ? "核对工作树…" : projects ? "正在检查项目…" : duplicates ? "正在查重…" : "核对应用…");
  try {
    if (history) {
      showHistory(await call(save ? "RecordSpace" : "SpaceHistory"));
      await call("Volume").then(showVolume).catch(showError);
    } else {
      const result = await window.mygo.callWith(worktrees ? "Disk.Worktrees" : projects ? "Disk.ProjectFolders" : duplicates ? "Disk.DuplicateFiles" : "Disk.Residuals",
        projects ? [projectDays] : duplicates ? [Number($("duplicateMinimum").value)] : [], {signal:pendingScan.signal});
      if (worktrees) showWorktrees(result);
      else if (projects) showProjects(result);
      else if (duplicates) showDuplicates(result);
      else showResiduals(result);
      if (result.warnings) showError("有 " + result.warnings + " 项无法核实，结果可能不完整。");
    }
  } catch (error) {
    const stopped = pendingScan?.signal.aborted;
    $("insightSummary").textContent = stopped ? "已停止" : "读取未完成";
    placeholder("insightRows", "点击「重新扫描」重试。");
    if (!stopped) showError(error);
  } finally {
    pendingScan = undefined;
    setBusy(false, history ? "本机记录" : duplicates || projects || worktrees ? "" : "只读分析");
  }
}

$("insights").onclick = () => switchView("insights");
for (const id of insightModes) $(id).onclick = () => openInsight(id);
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
  $("reviewCopies").hidden = true;
  $("reviewCopies").disabled = true;
  $("copyCount").textContent = "";
  $("copyPaths").replaceChildren();
}

function updateCopyCount() {
  let total = 0;
  for (const entry of copyChecks.values()) total += entry.size;
  $("copyCount").textContent = copyChecks.size > 500 ? "一次最多移动 500 份，请减少勾选" :
    copyChecks.size ? "已选 " + copyChecks.size + " 份 · 逻辑大小 " + format(total) : "";
  $("reviewCopies").disabled = busy || !copyChecks.size || copyChecks.size > 500;
}

function populateCopies(box, group) {
  let keeper = group.copies.find(item => item.recommended);
  const controls = [];
  const toggle = element("button", "groupToggle");
  const selectedCount = element("span", "checkedCopies");
  box.querySelector("summary").append(selectedCount);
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
  } catch (error) {
    $("excludeError").textContent = error?.message || String(error);
  } finally {
    $("saveExclusions").disabled = false;
  }
};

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
  $("copyCount").textContent = count > 10 ? "每次最多移动 10 个目录，请减少勾选" :
    count ? "已选 " + count + " 个目录 · " + format(bytes) : "";
  $("reviewProjects").disabled = busy || !count || count > 10;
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
$("projectOnly").onchange = () => { if (projectReport) showProjects(projectReport); };

$("reviewProjects").onclick = () => {
  if (busy || !projectChecks.size || projectChecks.size > 10) return;
  $("projectTitle").textContent = "核对 " + projectChecks.size + " 个完整目录";
  const paths = $("projectPaths");
  paths.replaceChildren();
  for (const item of projectChecks.values()) paths.append(element("div", "", item.path + "　" + format(item.bytes)));
  $("projectReview").showModal();
  paths.scrollTop = 0;
};

$("trashProjects").onclick = async () => {
  if (busy || !projectChecks.size) return;
  $("projectReview").close();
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
  $("resultTitle").textContent = "项目清理结果";
  $("delta").textContent = "已移到系统回收站 " + result.moved.length + " 个 · " + format(result.bytes) +
    "　跳过 " + result.skipped.length + " 个";
  const details = $("results");
  details.replaceChildren();
  if (result.moved.length) details.append(element("p", "", "可从系统回收站恢复。清空前仍占用空间。"));
  for (const path of result.moved) details.append(element("p", "", "已移入　" + path));
  if (result.skipped.length) details.append(element("p", "warning", "目录有变动、可能在使用或系统无法移入，请检查后重试。"));
  for (const path of result.skipped) details.append(element("p", "", "已跳过　" + path));
  $("receipt").showModal();
};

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
  $("insightSummary").textContent = report.items.length + " 个工作树 · 不含 Git 元数据";
  $("insightDetail").textContent = "可核对 " + count + " 个 · " + format(report.eligibleBytes);
  for (const item of report.items) {
    const row = element("div","row worktreeRow");
    const text = element("div","identity");
    const label = (item.main ? "主工作树" : item.path.split(separator).pop()) + "　" + (item.branch || "未知分支");
    text.append(element("span","name",label),element("span","path",shorten(item.path)));
    text.title = item.path + "\n" + item.branch + "  " + item.head;
    const meta = element("div","projectMeta");
    if (item.id) {
      const button = element("button","removeWorktree","核对移除…");
      button.title = "工作树干净，本地远端跟踪分支包含当前提交。点击核对完整路径。";
      button.onclick = () => removeWorktree(item);
      meta.append(button);
    } else {
      const reason = element("span","",item.reason);
      reason.title = item.reason;
      meta.append(reason);
    }
    if (item.modifiedAt) meta.append(element("time","",dateTime(item.modifiedAt)));
    meta.title = "最近修改时间（不含 Git 元数据）";
    row.append(text,meta,element("span","value",item.missing ? "—" : format(item.bytes)),
      item.missing ? element("span","row-action") : revealButton(item.path));
    $("insightRows").append(row);
  }
}

async function removeWorktree(item) {
  if (busy || !item.id) return;
  setBusy(true,"复核工作树…");
  let moved, failure;
  try {
    moved = await call("RemoveWorktree",item.id);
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
  $("results").replaceChildren(element("p","",item.path),element("p","","工作目录已由 Git 直接移除。分支与远端仓库保持不变。"));
  $("receipt").showModal();
}

initSpaceChart();
start().catch(showError);
call("Exclusions").then(displayRules).catch(showError);
