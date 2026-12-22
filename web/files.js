const fileViews = {large: "大文件", safe: "安全清理", bin: "回收区"};
const filePageSize = 100;
let fileReport, filePage = 0, fileSort = "bytes", fileDescending = true;
let filePageRows = [];
const fileChecks = new Set();
const inBin = () => view === "bin";

function setFileBusy(active) {
  for (const id of [...Object.keys(fileViews), "largeChoose", "largeRoots", "largeMinimum",
    "fileQuery", "timeOrder", "sizeOrder", "largeType", "largeAge", "largeEligible"]) $(id).disabled = active;
  if (!fileViews[view]) return;
  $("largeEligible").disabled = active || !!fileReport?.readOnly;
  for (const input of $("fileRows").querySelectorAll("input")) input.disabled = active;
  updateFileSelection();
}

function updateFileSelection() {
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
  const large = view === "large";
  $("fileView").classList.toggle("managed", !large);
  for (const id of ["largeLocation","largeChoose"]) $(id).hidden = !large;
  $("largeMinimum").parentElement.hidden = !large;
  $("pageSelect").hidden = large;
  $("fileAction").hidden = large;
  $("largeFilters").hidden = true;
  $("fileAction").textContent = large ? "核对所选…" : inBin() ? "恢复原位…" : "移到回收区…";
  $("sendToTrash").hidden = !inBin();
  $("fileNote").textContent = large ? "仅列出最大的 500 个文件。请手动判断是否仍需保留。" :
    inBin() ? "恢复不会覆盖同名文件。移到系统回收站并清空后才释放空间。" :
    "请先停止相关构建和安装。移入回收区后仍占空间，可随时恢复。";
  $("fileQuery").value = "";
  fileSort = inBin() ? "storedAt" : "bytes";
  fileDescending = true;
  return loadFiles();
}

async function loadFiles() {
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
    } else {
      $("fileWhere").textContent = inBin() ? "显示已移入的缓存、大文件和重复文件 · 下方显示原始路径" :
        "仅列出默认目录中已满 7 天的 Go 构建缓存和 npm 包内容";
      fileReport = await window.mygo.callWith("Disk.ReviewFiles",[inBin()],options);
    }
    $("fileWhere").title = $("fileWhere").textContent;
    renderFiles();
    if (fileReport.warnings) showError("已跳过 " + fileReport.warnings + " 个无法核实的文件或位置。");
  } catch (error) {
    $("fileSummary").textContent = "扫描未完成";
    placeholder("fileRows", "点击重新扫描后重试。");
    if (!pendingScan.signal.aborted) showError(error);
  } finally {
    pendingScan = undefined;
    setBusy(false,fileReport ? fileReport.count + " 项 · " + format(fileReport.bytes) : "");
  }
}

function filterLargeRows(items, query, kind, days, eligible, now) {
  const cutoff = now - days * 86400000;
  return items.filter(item => (!eligible || item.id) && (!kind || item.kind === kind) &&
    (!days || (item.modifiedAt > 0 && item.modifiedAt <= cutoff)) &&
    (!query || (item.path + " " + typeLabels[item.kind]).toLowerCase().includes(query)));
}

function renderFiles() {
  const large = view === "large";
  const timeKey = inBin() ? "storedAt" : "modifiedAt";
  const arrow = key => fileSort === key ? (fileDescending ? " ↓" : " ↑") : "";
  $("timeOrder").textContent = (inBin() ? "移入时间" : "最近修改") + arrow(timeKey);
  $("sizeOrder").textContent = "占用空间" + arrow("bytes");
  if (!fileReport) return;
  const q = $("fileQuery").value.trim().toLowerCase();
  const rows = large ? filterLargeRows(fileReport.items,q,$("largeType").value,
    Number($("largeAge").value),$("largeEligible").checked,Date.now()) : fileReport.items.filter(item => (item.path + " " + (item.kind || "")).toLowerCase().includes(q));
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
  if (large) {
    const capped = fileReport.count > fileReport.items.length;
    $("fileSummary").textContent = rows.length === fileReport.count ? "文件名与路径" :
      rows.length + " 项 · " + format(rows.reduce((n,r) => n+r.bytes,0)) + (capped ? " · 仅前 500 项" : "");
  }
  const list = $("fileRows");
  list.replaceChildren();
  list.scrollTop = 0;
  if (!rows.length) placeholder("fileRows",q ? "没有匹配的文件" : large ? (fileReport.count ? "没有符合筛选条件的文件" : "未发现达到所选大小的文件") :
    inBin() ? "回收区中没有可恢复的文件" : "没有符合保留期和文件规则的旧缓存");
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
    const displayKind = large ? typeLabels[item.kind] : item.kind;
    meta.append(element("span","name",displayKind ? displayKind + " · " + name : name),
      element("span","path",shorten(item.path)));
    label.title = item.path;
    label.append(meta);
    row.append(label);
    if (!inBin()) row.append(revealButton(item.path));
    const time = element("span","updated",dateTime(item[timeKey]));
    time.title = dateTime(item[timeKey],true);
    row.append(time,element("span","value",format(item.bytes)));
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

async function applyFiles(action) {
  if (busy || !fileChecks.size || (view === "large") !== (action === "large")) return;
  const ids = Array.from(fileChecks);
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
    setBusy(false,fileReport.count + " 项 · " + format(fileReport.bytes));
    return;
  }
  invalidateReports();
  await loadFiles();
  showFileReceipt(action, result);
}

function invalidateReports() {
  report = breakdown = undefined;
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
$("largeType").onchange = $("largeAge").onchange = $("largeEligible").onchange = $("fileQuery").oninput = () => {filePage=0;renderFiles();};
$("prevPage").onclick = () => {if (!busy) {filePage--;renderFiles();}};
$("nextPage").onclick = () => {if (!busy) {filePage++;renderFiles();}};
for (const id of ["timeOrder","sizeOrder"]) $(id).onclick = () => {
  const key = id === "sizeOrder" ? "bytes" : inBin() ? "storedAt" : "modifiedAt";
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
$("fileAction").onclick = () => view === "large" ? reviewLargeFiles() : applyFiles(inBin() ? "restore" : "store");
$("sendToTrash").onclick = () => applyFiles("trash");
