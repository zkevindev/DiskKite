let insightMode = "duplicates";
let duplicateRoot = "";
const insightModes = ["duplicates", "residuals", "history"];

function setInsightBusy(active) {
  for (const id of ["insights", ...insightModes, "chooseDuplicates", "duplicateMinimum", "recordSpace"]) {
    $(id).disabled = active;
  }
  if (view === "insights" && insightMode === "duplicates" && !duplicateRoot) $("refresh").hidden = true;
}

function openInsight(mode) {
  if (busy) return;
  insightMode = mode;
  for (const id of insightModes) $(id).setAttribute("aria-pressed", String(id === mode));
  $("duplicateMinimum").hidden = $("chooseDuplicates").hidden = mode !== "duplicates";
  $("recordSpace").hidden = mode !== "history";
  $("insightNote").textContent = {
    duplicates: "按文件大小和 SHA-256 分组，硬链接只计一次。副本大小按每组保留一份计算，实际可释放空间可能更小。",
    residuals: "安装位置可能不在检查范围内，目录也可能含有个人数据。请先核实归属，切勿据此直接删除。",
    history: "仅在点击「记录当前容量」时保存时间、总容量和可用空间。最近 90 条记录保存在本机 ~/.diskkite/space.json。"
  }[mode];
  if (mode === "duplicates") {
    setBusy(false, "只读分析");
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
      for (const item of group.copies) box.append(insightRow(item, item.path.split(separator).pop()));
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
  const duplicates = insightMode === "duplicates";
  const history = insightMode === "history";
  if (duplicates && !duplicateRoot) return openInsight(insightMode);
  const source = mac ? "应用缓存和日志" : separator === "\\" ? "Windows 应用包数据" : "Flatpak 数据";
  $("insightScope").textContent = duplicates ? duplicateRoot : history ?
    $("volumeName").textContent + " · 折线按记录顺序从左到右，明细按最新优先" :
    source + " · 未匹配到已安装应用，且至少 30 天未修改";
  $("insightSummary").textContent = "正在读取…";
  $("insightDetail").textContent = "";
  const list = $("insightRows");
  list.replaceChildren();
  list.scrollTop = 0;
  if (!history) pendingScan = new AbortController();
  setBusy(true, history ? "读取容量…" : duplicates ? "正在查重…" : "核对应用…");
  try {
    if (history) {
      showHistory(await call(save ? "RecordSpace" : "SpaceHistory"));
      await call("Volume").then(showVolume).catch(showError);
    } else {
      const result = await window.mygo.callWith(duplicates ? "Disk.DuplicateFiles" : "Disk.Residuals",
        duplicates ? [Number($("duplicateMinimum").value)] : [], {signal:pendingScan.signal});
      if (duplicates) showDuplicates(result);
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
    setBusy(false, history ? "本机记录" : "只读分析");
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
    setBusy(false, "只读分析");
  }
  return loadInsight();
};
$("duplicateMinimum").onchange = () => loadInsight();
$("recordSpace").onclick = () => loadInsight(true);
start().catch(showError);
