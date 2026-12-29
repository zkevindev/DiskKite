const fileViews = {large: "大文件", safe: "安全清理", bin: "回收区"};
const filePageSize = 100;
let fileReport, filePage = 0, fileSort = "bytes", fileDescending = true;
let filePageRows = [];
const fileChecks = new Set();
const inBin = () => view === "bin";
let batches = [];
let receiptBatch = "";
const fileTimeKey = () => inBin() && !$("batchSelect").value ? "storedAt" : "modifiedAt";

function recoveryBatches(items) {
  const groups = new Map();
  for (const item of items) {
    if (!item.batchId) continue;
    let group = groups.get(item.batchId);
    if (!group) {
      group = {id:item.batchId,storedAt:item.storedAt,items:[],bytes:0,kinds:new Set()};
      groups.set(group.id,group);
    }
    group.items.push(item);
    group.bytes += item.bytes;
    group.kinds.add(item.kind);
  }
  return [...groups.values()].sort((a,b) => b.storedAt-a.storedAt || a.id.localeCompare(b.id));
}

let devReport, devSelection = null, devAge = 7;

function developerSummary(groups, days) {
  const rows = groups.map(group => ({...group, current:group.eligible[days]}));
  rows.sort((a,b) => b.current.bytes-a.current.bytes || b.recognized.bytes-a.recognized.bytes);
  return {
    rows,
    total:rows.reduce((sum,row) => sum+row.recognized.bytes,0),
    bytes:rows.reduce((sum,row) => sum+row.current.bytes,0),
    count:rows.reduce((sum,row) => sum+row.current.count,0)
  };
}

function openDevFiles(group) {
  if (busy) return;
  devSelection = group;
  $("fileQuery").value = "";
  return loadFiles();
}

function renderDeveloper() {
  const {rows,bytes,count} = developerSummary(devReport.groups,devAge);
  [$("devBytes").textContent,$("devUnit").textContent] = format(bytes).split(" ");
  $("devCount").textContent = count ? count + " 个文件可核对" : "暂无符合条件的文件";
  $("devAll").disabled = !count;
  const list = $("devRows");
  list.replaceChildren();
  list.scrollTop = 0;
  if (!rows.length) placeholder("devRows","未找到开发工具缓存目录。点击下方「识别范围」查看支持的工具。");
  for (const group of rows) {
    const eligible = group.current.count > 0;
    const row = element(eligible ? "button" : "div","row");
    row.dataset.kind = group.kind;
    row.title = group.impact + (group.warnings ? " 有 " + group.warnings + " 处无法核实。" : "");
    const icon = element("span","icon");
    icon.append(element("i","i-"+group.kind));
    const meta = element("span","meta");
    const reason = eligible ? "需人工确认 · " + group.current.count + " 个候选文件" :
      group.busyCount ? "建议保留 · 文件正在使用" :
      group.warnings ? "部分文件无法核实" : group.recognized.count ? "未满 " + devAge + " 天" : "未识别到缓存文件";
    meta.append(element("span","name",group.name),element("span","path",reason + (eligible && group.busyCount ? " · 跳过 " + group.busyCount + " 个占用文件" : "")));
    row.append(icon,meta,element("span","updated",dateTime(group.modifiedAt)),
      element("span","value",format(group.recognized.bytes)),
      element("span","value devAmount",eligible ? format(group.current.bytes) : "—"),
      element("i",eligible ? "i-right" : "i-lock"));
    if (eligible) row.onclick = () => openDevFiles(group);
    list.append(row);
  }
}

for (const days of [7,30,90]) $("dev"+days).onclick = () => {
  if (busy || !devReport) return;
  devAge = days;
  for (const button of $("devAges").children) button.setAttribute("aria-pressed",String(button.id==="dev"+days));
  renderDeveloper();
};
$("devAll").onclick = () => openDevFiles({kind:"",name:"全部工具",impact:"缓存可能需要重新生成或下载。"});
$("devBack").onclick = () => openDevFiles(null);
$("devScope").onclick = () => {
  $("devDirect").hidden = $("devMacNote").hidden = !mac;
  $("devHelp").showModal();
};
$("devDirect").onclick = async () => {
  $("devHelp").close();
  await switchView("cleanup");
  $("items").querySelector('[data-kind="docker"]')?.scrollIntoView({block:"nearest"});
};

function fileStatus() {
  if (view === "safe" && !devSelection && devReport) return "已识别 " + format(developerSummary(devReport.groups,devAge).total);
  if (!fileReport) return "";
  return inBin() ? "回收区占用 " + format(fileReport.recovery.allocatedBytes) :
    fileReport.count + " 项 · " + format(fileReport.bytes);
}

function storageGroups(stats) {
  const categories = [
    ["large","大文件","var(--used)"],
    ["duplicate","重复文件","var(--free)"],
    ["store","工具缓存","var(--other)"]
  ];
  const groups = categories.map(([key,label,color]) => ({
    label,color,bytes:stats.sources[key]?.bytes || 0,count:stats.sources[key]?.count || 0
  }));
  groups.push({label:"清单及其他",color:"#95a1b3",bytes:Math.max(0,stats.allocatedBytes-stats.tracked.bytes)});
  return groups;
}

$("binDetails").onclick = () => {
  if (busy || !inBin() || !fileReport) return;
  const stats = fileReport.recovery;
  $("binTotal").textContent = format(stats.allocatedBytes);
  $("binTracked").textContent = "可管理 " + stats.batches + " 批 · " + stats.tracked.count + " 个文件 · " + format(stats.tracked.bytes);
  const meter = $("binMeter"), sources = $("binSources");
  meter.replaceChildren();
  sources.replaceChildren();
  for (const group of storageGroups(stats)) {
    const row = element("div"), dot = element("span");
    dot.style.background = group.color;
    if (group.bytes) {
      const segment = dot.cloneNode();
      segment.style.flexGrow = group.bytes;
      meter.append(segment);
    }
    row.append(dot,element("span","",group.label),
      element("span","note",group.count === undefined ? "" : group.count + " 个文件"),
      element("strong","",format(group.bytes)));
    sources.append(row);
  }
  const reasons = {manifest:"清单缺失、损坏或格式不支持",unreadable:"无法读取",unlisted:"清单外的文件或目录",
    invalid:"原路径无效",changed:"文件身份无法核实",empty:"空批次"};
  const problems = Object.entries(stats.problems).map(([key,n]) => (reasons[key] || "无法核实") + " × " + n);
  $("binWarnings").hidden = $("binReveal").hidden = !stats.warnings;
  $("binWarnings").textContent = "以下项目已跳过，文件保留在回收区。" + problems.join("、");
  $("binReveal").textContent = "在" + fileManager + "中定位回收区";
  $("binDialog").showModal();
};

$("binReveal").onclick = async () => {
  try { await call("RevealRecovery"); }
  catch (error) { $("binDialog").close(); showError(error); }
};

function selectBatch(wanted) {
  batches = recoveryBatches(fileReport.items);
  const select = $("batchSelect");
  select.replaceChildren(new Option("全部批次 · " + batches.length, ""));
  for (const [index,batch] of batches.entries()) {
    const title = "#" + (batches.length-index) + " · " + dateTime(batch.storedAt,true) + " · " + [...batch.kinds].join("、");
    select.add(new Option(title,batch.id));
  }
  select.value = batches.some(batch => batch.id === wanted) ? wanted : "";
  $("batchLocation").hidden = $("batchBar").hidden = !batches.length;
  $("fileWhere").hidden = !!batches.length;
  const {thirtyDays,warnings} = fileReport.recovery;
  $("binTools").hidden = false;
  $("ageLabel").textContent = "存放满 30 天 · " + thirtyDays.count + " 项 · " + format(thirtyDays.bytes);
  $("binDetails").classList.toggle("warning",warnings > 0);
  $("binDetails").textContent = warnings ? "占用明细 · " + warnings + " 处待检查 ›" : "占用明细 ›";
}

function updateBatchBar() {
  if (!inBin() || !batches.length) return;
  const current = batches.find(b => b.id === $("batchSelect").value);
  const group = current || batches[0];
  const searching = !!$("fileQuery").value.trim() || $("binAged").checked;
  const button = $("batchAction");
  $("batchName").textContent = (current ? "本批剩余" : "最近移入") + " · " +
    group.items.length + " 个文件 · " + format(group.bytes);
  $("batchDetail").textContent = current ?
    (searching ? "清除筛选后可核对整批。" : fileChecks.size ?
      "已勾选部分文件，请点击下方「核对恢复」。" : "可跨页核对整批，也可在下方逐项勾选。") :
    dateTime(group.storedAt,true) + "  " + [...group.kinds].join("、");
  button.textContent = searching ? "清除筛选" : current ? "核对整批…" : "查看最近一批";
  button.disabled = busy || (!searching && fileChecks.size > 0);
  button.title = !searching && fileChecks.size ? "请先取消勾选，或使用下方按钮恢复所选文件" : "";
  button.onclick = () => {
    if (busy) return;
    if (searching) {
      $("fileQuery").value = "";
      $("binAged").checked = false;
    } else if (current) return reviewRestore(current.items,true);
    else $("batchSelect").value = group.id;
    filePage = 0;
    renderFiles();
  };
}


function setFileBusy(active) {
  for (const id of [...Object.keys(fileViews), "largeChoose", "largeRoots", "largeMinimum",
    "fileQuery", "batchSelect", "timeOrder", "sizeOrder", "largeType", "largeAge", "largeEligible"]) $(id).disabled = active;
  if (!fileViews[view]) return;
  $("devBack").disabled = $("devScope").disabled = active;
  for (const button of $("devAges").children) button.disabled = active || !devReport;
  $("binDetails").disabled = active;
  $("binAged").disabled = active || !fileReport?.recovery?.thirtyDays.count;
  $("largeEligible").disabled = active || !!fileReport?.readOnly;
  for (const input of $("fileRows").querySelectorAll("input")) input.disabled = active;
  updateFileSelection();
}

function updateFileSelection() {
  updateBatchBar();
  const checked = filePageRows.filter(item => item.id && fileChecks.has(item.id));
  $("fileAll").disabled = busy || !filePageRows.length;
  $("fileAll").checked = checked.length > 0 && checked.length === filePageRows.length;
  $("fileAll").indeterminate = checked.length > 0 && checked.length < filePageRows.length;
  $("fileAction").disabled = $("sendToTrash").disabled = busy || !checked.length;
  const available = filePageRows.filter(item => item.id).length;
  const prompt = view !== "large" ? "尚未选择" : !fileReport ? "手动整理" :
    available ? "本页 " + available + " 项可移入回收区" : filePageRows.length ? "本页仅供查看" : "未选择文件";
  $("fileSelected").textContent = !checked.length ? prompt :
    "已选 " + checked.length + " 项 · " + format(checked.reduce((n,item) => n + item.bytes,0));
}

function enterFiles() {
  devSelection = null;
  const large = view === "large";
  $("fileView").classList.toggle("managed", !large);
  $("batchSelect").replaceChildren();
  $("fileQuery").placeholder = inBin() ? "搜索原路径或来源" : "搜索文件";
  for (const id of ["largeLocation","largeChoose"]) $(id).hidden = !large;
  $("largeMinimum").parentElement.hidden = !large;
  $("pageSelect").hidden = large;
  $("fileAction").hidden = large;
  $("largeFilters").hidden = true;
  $("fileAction").textContent = large ? "核对所选…" : inBin() ? "核对恢复…" : "移到回收区…";
  $("sendToTrash").hidden = !inBin();
  $("fileNote").textContent = large ? "仅列出最大的 500 个文件。请手动判断是否仍需保留。" :
    inBin() ? "恢复不覆盖同名文件。清空系统回收站后才释放空间。" :
    "请先停止相关构建和安装。移入回收区后仍占空间，可随时恢复。";
  $("fileQuery").value = "";
  fileSort = inBin() ? "storedAt" : "bytes";
  fileDescending = true;
  return loadFiles();
}

async function loadFiles() {
  const overview = view === "safe" && !devSelection;
  $("devOverview").hidden = !overview;
  $("fileView").classList.toggle("overview",overview);
  $("devBack").hidden = view !== "safe" || overview;
  devReport = undefined;
  if (overview) {
    $("devAll").disabled = true;
    $("devBytes").textContent = "—";
    $("devUnit").textContent = $("devCount").textContent = "";
    placeholder("devRows","正在统计开发工具缓存…");
  }
  const wanted = inBin() ? receiptBatch || $("batchSelect").value : "";
  receiptBatch = "";
  batches = [];
  $("binAged").checked = false;
  $("binTools").hidden = $("batchLocation").hidden = $("batchBar").hidden = true;
  $("fileWhere").hidden = false;
  fileReport = undefined;
  filePageRows = [];
  filePage = 0;
  fileChecks.clear();
  if (view === "large") {
    $("largeFilters").hidden = $("fileAction").hidden = true;
    $("fileNote").textContent = "仅列出最大的 500 个文件。请手动判断是否仍需保留。";
    $("largeEligible").checked = false;
    $("largeAge").value = "0";
  }
  $("fileSummary").textContent = "正在统计…";
  $("pages").hidden = true;
  $("fileWhere").textContent = "";
  $("fileWhere").title = "";
  placeholder("fileRows", "正在检查文件…");
  pendingScan = new AbortController();
  setBusy(true, "正在扫描…");
  const options = {signal:pendingScan.signal};
  try {
    if (overview) {
      devReport = await window.mygo.callWith("Disk.DeveloperCaches",[],options);
      renderDeveloper();
      if (devReport.warnings) showError("有 " + devReport.warnings + " 处无法核实，已跳过。");
      return;
    }
    if (view === "large") {
      const select = $("largeRoots");
      if (select.options.length === 1) {
        const locations = await call("Locations");
        locations.forEach((loc,index) => {
          const option = new Option(loc.name,index);
          option.title = loc.path;
          select.add(option);
        });
      }
      if (select.value === "") {
        $("fileSummary").textContent = "文件名与路径";
        placeholder("fileRows", "选择上方的扫描范围，或点击「选择目录…」开始查找。");
        return;
      }
      $("fileWhere").textContent = select.selectedOptions[0].title;
      fileReport = await window.mygo.callWith("Disk.LargeFiles",
        [Number(select.value),Number($("largeMinimum").value)],options);
      const types = $("largeType");
      types.replaceChildren(new Option("全部类型",""));
      const counts = new Map();
      for (const row of fileReport.items) counts.set(row.kind,(counts.get(row.kind) || 0)+1);
      for (const [kind,count] of counts) types.add(new Option(typeLabels[kind] + " · " + count,kind));
      $("largeFilters").hidden = !fileReport.items.length;
      $("fileAction").hidden = fileReport.readOnly;
      $("fileNote").textContent = fileReport.readOnly ?
        "仅支持个人目录中的普通文件。受保护的位置、链接和其他卷仅供查看。" :
        "文件可能是唯一副本。移入后仍占空间，可在回收区恢复。";
    } else if (inBin()) {
      $("fileWhere").textContent = "显示已移入的缓存、大文件和重复文件 · 下方显示原始路径";
      fileReport = await window.mygo.callWith("Disk.ReviewFiles",[true],options);
      selectBatch(wanted);
    } else {
      $("fileWhere").textContent = devSelection.name + " · " + devAge + " 天未修改　" + devSelection.impact;
      fileReport = await window.mygo.callWith("Disk.ReviewDeveloper",[devSelection.kind,devAge],options);
    }
    $("fileWhere").title = $("fileWhere").textContent;
    renderFiles();
    if (!inBin() && fileReport.warnings) showError("已跳过 " + fileReport.warnings + " 个无法核实的文件或位置。");
  } catch (error) {
    if (overview) placeholder("devRows","扫描未完成，请点击重新扫描。");
    $("fileSummary").textContent = "扫描未完成";
    placeholder("fileRows", "点击重新扫描后重试。");
    if (!pendingScan.signal.aborted) showError(error);
  } finally {
    pendingScan = undefined;
    setBusy(false,fileStatus());
  }
}

function filterLargeRows(items, query, kind, days, eligible, now) {
  const cutoff = now - days * 86400000;
  return items.filter(item => (!eligible || item.id) && (!kind || item.kind === kind) &&
    (!days || (item.modifiedAt > 0 && item.modifiedAt <= cutoff)) &&
    (!query || (item.path + " " + typeLabels[item.kind]).toLowerCase().includes(query)));
}

function filterManagedRows(items,query,batchId,cutoff) {
  return items.filter(item => (!batchId || item.batchId === batchId) &&
    (!cutoff || (item.storedAt > 0 && item.storedAt <= cutoff)) &&
    (item.path + " " + (item.kind || "")).toLowerCase().includes(query));
}

function renderFiles() {
  const large = view === "large";
  const timeKey = fileTimeKey();
  if (fileSort !== "bytes") fileSort = timeKey;
  const arrow = key => fileSort === key ? (fileDescending ? " ↓" : " ↑") : "";
  $("timeOrder").textContent = (timeKey === "storedAt" ? "移入时间" : "最近修改") + arrow(timeKey);
  $("sizeOrder").textContent = "占用空间" + arrow("bytes");
  if (!fileReport) return;
  const q = $("fileQuery").value.trim().toLowerCase();
  const batchId = inBin() ? $("batchSelect").value : "";
  const cutoff = inBin() && $("binAged").checked ? fileReport.recovery.cutoff : 0;
  const rows = large ? filterLargeRows(fileReport.items,q,$("largeType").value,
    Number($("largeAge").value),$("largeEligible").checked,Date.now()) :
    filterManagedRows(fileReport.items,q,batchId,cutoff);
  rows.sort((a,b) => (a[fileSort] - b[fileSort]) * (fileDescending ? -1 : 1));
  fileChecks.clear();
  const pages = Math.ceil(rows.length/filePageSize);
  filePage = Math.max(0,Math.min(filePage,pages-1));
  filePageRows = rows.slice(filePage*filePageSize,(filePage+1)*filePageSize);
  $("pages").hidden = pages < 2;
  $("pageNumber").textContent = (filePage+1) + " / " + pages;
  $("prevPage").disabled = filePage === 0;
  $("nextPage").disabled = filePage >= pages-1;
  $("fileSummary").textContent = rows.length + (q ? " 项匹配" : " 个文件");
  if (batchId && !q) $("fileSummary").textContent = "文件名与原路径";
  if (inBin() && (q || cutoff)) {
    $("fileSummary").textContent = rows.length + " 项 · " + format(rows.reduce((n,r) => n+r.bytes,0));
  }
  if (large) {
    const capped = fileReport.count > fileReport.items.length;
    $("fileSummary").textContent = rows.length === fileReport.count ? "文件名与路径" :
      rows.length + " 项 · " + format(rows.reduce((n,r) => n+r.bytes,0)) + (capped ? " · 仅前 500 项" : "");
  }
  const list = $("fileRows");
  list.replaceChildren();
  list.scrollTop = 0;
  if (!rows.length) placeholder("fileRows",q || cutoff ? "没有匹配的文件" : large ? (fileReport.count ? "没有符合筛选条件的文件" : "未发现达到所选大小的文件") :
    fileReport.recovery?.warnings ? "没有可核实的文件，请查看「占用明细」。" :
    inBin() ? "回收区中没有可恢复的文件" : "没有符合保留期和文件规则的旧缓存");
  const singleKind = batchId && batches.find(batch => batch.id === batchId)?.kinds.size === 1;
  for (const item of filePageRows) {
    const row = element("div","row");
    const label = element(item.id ? "label" : "div","file-display");
    if (item.id) {
      const input = element("input");
      input.type = "checkbox";
      input.value = item.id;
      input.onchange = () => {
        if (input.checked) fileChecks.add(item.id);
        else fileChecks.delete(item.id);
        updateFileSelection();
      };
      label.append(input);
    } else {
      const lock = element("i","i-lock locked");
      lock.title = "仅供查看，文件位置、类型或权限不符合移动条件";
      lock.setAttribute("aria-label",lock.title);
      label.append(lock);
    }
    const meta = element("span","meta");
    const name = item.path.split(separator).at(-1);
    const displayKind = large ? typeLabels[item.kind] : singleKind || devSelection?.kind ? "" : item.kind;
    meta.append(element("span","name",displayKind ? displayKind + " · " + name : name),
      element("span","path",shorten(item.path)));
    label.title = item.path;
    label.append(meta);
    row.append(label);
    if (!inBin()) row.append(revealButton(item.path));
    const time = element("span","updated",dateTime(item[timeKey]));
    time.title = dateTime(item[timeKey],true);
    row.append(time,element("span","value",format(item.bytes)));
    if (view === "large" && typeof mac !== "undefined" && mac && typeof attachQuickLook === "function") {
      attachQuickLook(row, item.path);
      row.append(quickLookButton(item.path));
    }
    list.append(row);
  }
  updateFileSelection();
}

function reviewLargeFiles() {
  if (busy || view !== "large" || !fileChecks.size) return;
  const list = $("largePaths");
  list.replaceChildren();
  const selected = filePageRows.filter(item => item.id && fileChecks.has(item.id));
  const update = () => {
    const rows = selected.filter(item => fileChecks.has(item.id));
    $("largeTotal").textContent = rows.length + " 个文件 · " + format(rows.reduce((n,r) => n+r.bytes,0));
    $("moveLarge").disabled = !rows.length;
    updateFileSelection();
  };
  for (const item of selected) {
    const row = element("label","row");
    const check = element("input");
    check.type = "checkbox";
    check.checked = true;
    check.onchange = () => {
      if (check.checked) fileChecks.add(item.id);
      else fileChecks.delete(item.id);
      update();
    };
    const meta = element("span","meta");
    meta.append(element("span","name",item.path.split(separator).at(-1)),
      element("span","path",item.path),element("span","path",dateTime(item.modifiedAt,true)));
    row.append(check,meta,element("span","value",format(item.bytes)));
    list.append(row);
  }
  update();
  $("largeReview").showModal();
  list.scrollTop = 0;
  $("largeBack").focus();
}

$("largeReview").onclose = () => {
  for (const input of $("fileRows").querySelectorAll("input")) input.checked = fileChecks.has(input.value);
};
$("moveLarge").onclick = () => {
  $("largeReview").close();
  applyFiles("large");
};

async function reviewRestore(items, wholeBatch) {
  if (busy || !inBin() || !items.length) return;
  setBusy(true,"正在检查恢复位置…");
  let issues;
  try {
    issues = await call("PreviewRestore", items.map(row => row.id));
  } catch (error) {
    showError(error);
    return;
  } finally {
    setBusy(false,fileStatus());
  }
  // Keep the cross-page selection private to this dialog. It cannot be
  // reused by the page-level system trash action.
  const checks = new Set();
  const list = $("restorePaths");
  list.replaceChildren();
  const blocked = Object.keys(issues).length;
  $("restoreTitle").textContent = wholeBatch ? "核对整批恢复" : "核对所选恢复";
  $("restoreSummary").textContent = (wholeBatch ? dateTime(items[0].storedAt,true) + " 移入 · " : "") +
    "共 " + items.length + " 项" + (blocked ? "，" + blocked + " 项存在冲突，保留在回收区。" : "，将按下方原路径恢复。");
  const update = () => {
    const bytes = items.reduce((sum,row) => sum + (checks.has(row.id) ? row.bytes : 0),0);
    $("restoreTotal").textContent = "已选 " + checks.size + " 项 · " + format(bytes);
    $("restoreConfirm").disabled = !checks.size;
  };
  for (const item of items) {
    const row = element("label","row");
    const check = element("input");
    check.type = "checkbox";
    check.disabled = !!issues[item.id];
    check.checked = !check.disabled;
    if (check.checked) checks.add(item.id);
    check.onchange = () => {
      if (check.checked) checks.add(item.id);
      else checks.delete(item.id);
      update();
    };
    const meta = element("span","meta");
    meta.append(element("span","name",item.path.split(separator).at(-1)),
      element("span","path",item.path),element("span","path",wholeBatch ? "修改于 " + dateTime(item.modifiedAt,true) : "移入于 " + dateTime(item.storedAt,true)));
    if (check.disabled) meta.append(element("span","restoreIssue",issues[item.id]));
    row.append(check,meta,element("span","value",format(item.bytes)));
    list.append(row);
  }
  update();
  $("restoreReview").onclose = () => {
    if (!wholeBatch && !busy) {
      for (const input of $("fileRows").querySelectorAll("input")) {
        if (!checks.has(input.value)) {
          input.checked = false;
          fileChecks.delete(input.value);
        }
      }
      updateFileSelection();
    }
  };
  $("restoreConfirm").onclick = () => {
    $("restoreReview").close();
    applyFiles("restore",Array.from(checks));
  };
  $("restoreReview").showModal();
  list.scrollTop = 0;
  $("restoreBack").focus();
}

async function applyFiles(action, ids = Array.from(fileChecks)) {
  if (busy || !ids.length || (view === "large") !== (action === "large")) return;
  setBusy(true,"正在核对…");
  let result;
  try {
    result = await call("ApplyFiles",action,ids);
  } catch (error) {
    await loadFiles();
    showError(error);
    return;
  }
  if (result.cancelled) {
    setBusy(false,fileStatus());
    if (action === "restore") {
      $("restoreReview").showModal();
      $("restoreBack").focus();
    }
    return;
  }
  invalidateReports();
  await loadFiles();
  showFileReceipt(action, result);
}

function invalidateReports() {
  report = breakdown = checkupReport = undefined;
  if (typeof analysisCache !== "undefined") analysisCache.clear();
  parents.length = 0;
  folderPath = "";
  selected.clear();
  chosenRows.clear();
}

function showFileReceipt(action, result) {
  $("resultTitle").textContent = ({large:"移到回收区",store:"移到回收区",restore:"恢复原位",trash:"移到系统回收站"})[action];
  $("delta").textContent = "完成 " + result.completed + " 项 · " + format(result.bytes) +
    (result.skipped ? " · 跳过 " + result.skipped + " 项" : "");
  $("results").replaceChildren();
  if (result.warning) $("results").append(element("p","warning",result.warning));
  if (result.completed && (action === "store" || action === "large")) $("results").append(element("p","","在左侧「回收区」中可恢复文件。当前操作尚未释放空间。"));
  if (result.completed && result.batchId) {
    const open = element("button","subtle","查看本次移入");
    open.onclick = () => {
      if (busy) return;
      $("receipt").close();
      receiptBatch = result.batchId;
      switchView("bin");
    };
    $("results").append(open);
  }
  $("receipt").showModal();
}

for (const id of Object.keys(fileViews)) $(id).onclick = () => switchView(id);
$("largeMinimum").onchange = $("largeRoots").onchange = loadFiles;
$("largeChoose").onclick = async () => {
  if (busy) return;
  setBusy(true,"选择目录…");
  let folder;
  try { folder = await call("ChooseLargeFolder"); }
  catch (error) { showError(error); }
  finally { setBusy(false); }
  if (!folder?.path) return;
  const select = $("largeRoots");
  select.querySelector('option[value="-1"]')?.remove();
  const option = new Option(folder.name,"-1");
  option.title = folder.path;
  select.add(option);
  select.value = "-1";
  await loadFiles();
};
$("binAged").onchange = $("batchSelect").onchange = $("largeType").onchange = $("largeAge").onchange = $("largeEligible").onchange = $("fileQuery").oninput = () => {filePage=0;renderFiles();};
$("prevPage").onclick = () => {if (!busy) {filePage--;renderFiles();}};
$("nextPage").onclick = () => {if (!busy) {filePage++;renderFiles();}};
for (const id of ["timeOrder","sizeOrder"]) $(id).onclick = () => {
  const key = id === "sizeOrder" ? "bytes" : fileTimeKey();
  fileDescending = fileSort !== key || !fileDescending;
  fileSort = key;
  filePage = 0;
  renderFiles();
};
$("fileAll").onchange = () => {
  if (view === "large") return;
  const checked = $("fileAll").checked;
  fileChecks.clear();
  for (const input of $("fileRows").querySelectorAll("input")) {
    input.checked = checked;
    if (checked) fileChecks.add(input.value);
  }
  updateFileSelection();
};
$("fileAction").onclick = () => {
  if (view === "large") return reviewLargeFiles();
  if (inBin()) return reviewRestore(filePageRows.filter(row => fileChecks.has(row.id)),false);
  return applyFiles("store");
};
$("sendToTrash").onclick = () => applyFiles("trash");
