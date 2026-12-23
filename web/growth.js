let growthBase, growthReport;
const growthKinds = {folders:"目录",apps:"应用",projects:"项目产物"};
const trackingGrowth = () => insightMode === "history" && $("trendMode").value !== "volume" && $("trendMode").value !== "hidden" && $("trendMode").value !== "timeline";

function growthRows(items, filter) {
  const rows = items.filter(item => {
    if (filter === "up") return item.delta > 0;
    if (filter === "down") return item.delta < 0;
    return filter === "all" || item.state !== "same";
  });
  return rows.sort((a,b) => Math.abs(b.delta) - Math.abs(a.delta) || b.delta - a.delta);
}

function showGrowthBase(base) {
  growthBase = base;
  growthReport = undefined;
  const list = $("insightRows");
  list.replaceChildren();
  list.scrollTop = 0;
  $("growthAction").textContent = base.at ? "对比现在" : "记录基准…";
  $("growthBar").hidden = true;
  $("growthClear").hidden = $("growthReset").hidden = !base.at;
  $("insightDetail").textContent = base.at ? "基准占用" : "";
  $("insightNote").textContent = "手动记录时在本机保存路径、名称、时间和占用。对比不会修改基准。";
  $("insightScope").textContent = base.at ? (base.root || base.entries.map(e => e.name).join("、")) :
    {folders:"按一级子目录统计，直属文件合并为一项", apps:"选择最多 12 个应用，比较程序及关联数据的占用", projects:"按工作目录中的 node_modules、.venv、target 和 build 统计"}[base.kind];
  $("insightSummary").textContent = growthKinds[base.kind] + "变化";
  if (!base.at) {
    placeholder("insightRows", "点击「记录基准」选择" + (base.kind === "apps" ? "应用" : "目录") + "，下次即可查看占用变化。");
    return;
  }
  const total = base.entries.reduce((sum,e) => sum + e.bytes, 0);
  $("insightSummary").textContent = dateTime(base.at, true) + "　" + base.entries.length + " 项 · " + format(total);
  if (!base.entries.length) placeholder("insightRows", "基准中没有产物目录。对比时可查看新增项。");
  for (const item of [...base.entries].sort((a,b) => b.bytes - a.bytes)) {
    const row = element("div","row");
    const label = element("div","identity");
    label.title = item.path;
    label.append(element("span","name", item.name),element("span","path",shorten(item.path)));
    row.append(label, element("span","value",format(item.bytes)));
    list.append(row);
  }
}

function showGrowthComparison(report) {
  growthReport = report;
  $("growthBar").hidden = false;
  const net = report.bytes - report.before;
  $("growthNet").textContent = net === 0 ? "净变化 0 B" : (net > 0 ? "净增 " : "净减 ") + format(Math.abs(net));
  $("growthPeriod").textContent = dateTime(report.at) + " → " + dateTime(report.comparedAt);
  $("growthPeriod").title = dateTime(report.at,true) + " → " + dateTime(report.comparedAt,true);
  const items = growthRows(report.items, $("growthFilter").value);
  const max = items.reduce((n,e) => Math.max(n,Math.abs(e.delta)),1);
  $("insightSummary").textContent = "显示 " + items.length + " / " + report.items.length + " 项　按变化量排序";
  $("insightDetail").textContent = "占用减少 ←　→ 占用增长";
  $("insightNote").textContent = report.kind === "apps" ?
    "各应用分别计量，可能重复包含共享数据。净变化仅代表所选应用的合计。" :
    "按路径对比。改名或移动可能同时显示新增和原路径未见，净变化仅代表所选范围。";
  const list = $("insightRows");
  list.replaceChildren();
  list.scrollTop = 0;
  if (!items.length) return placeholder("insightRows", "当前筛选下没有变化，可切换到「全部项目」查看占用。");
  for (const item of items) {
    const less = item.delta < 0;
    const row = element("div","row growthRow" + (less ? " decrease" : ""));
    const label = element("div","identity");
    label.title = item.path;
    const before = item.state === "new" ? "新增" : format(item.before);
    const after = item.state === "missing" ? "原路径未见" : format(item.bytes);
    label.append(element("span","name",item.name),element("span","path",before + " → " + after));
    const plot = element("div","growthPlot");
    plot.setAttribute("aria-hidden","true");
    const bar = element("span");
    bar.style.width = (item.delta ? Math.max(1,50*Math.abs(item.delta)/max) : 0) + "%";
    plot.append(bar);
    const delta = element("span","delta" + (item.delta ? "" : " flat"),spaceDelta(item.delta));
    const action = item.state === "missing" ? element("span","row-action") : revealButton(item.path);
    row.append(label,plot,delta,action);
    list.append(row);
  }
}

async function growthTask(action, paths = []) {
  if (busy) return;
  const kind = $("trendMode").value;
  const scanning = action === "record" || action === "compare";
  if (scanning) pendingScan = new AbortController();
  else if (action === "load") {
    growthBase = growthReport = undefined;
    $("insightRows").replaceChildren();
    $("insightScope").textContent = $("insightDetail").textContent = "";
    $("insightSummary").textContent = "读取基准…";
  }
  setBusy(true, scanning ? "统计占用…" : "读取基准…");
  try {
    if (action === "compare") {
      const report = await window.mygo.callWith("Disk.CompareGrowth",[kind],{signal:pendingScan.signal});
      $("growthFilter").value = "changes";
      showGrowthComparison(report);
    } else if (action === "record") {
      showGrowthBase(await window.mygo.callWith("Disk.RecordGrowth",[kind,paths,growthBase.at],{signal:pendingScan.signal}));
    } else {
      if (action === "clear") await call("ClearGrowth", kind, growthBase.at);
      showGrowthBase(await call("GrowthBase",kind));
    }
  } catch (error) {
    if (!growthBase) {
      $("insightSummary").textContent = "无法读取基准";
      placeholder("insightRows","请检查本机基准文件后重试。");
    }
    showError(pendingScan?.signal.aborted ? "已停止，原基准未更改。" : error);
  } finally {
    pendingScan = undefined;
    setBusy(false, "本机记录");
    $("growthAction").disabled = !growthBase;
  }
}

async function editGrowth(clear) {
  if (busy || !growthBase) return;
  const base = growthBase;
  const apps = base.kind === "apps" && !clear;
  const paths = new Set();
  const confirm = $("growthConfirm");
  confirm.disabled = false;
  $("growthPicker").hidden = !apps;
  $("growthApps").replaceChildren();
  $("growthSearch").value = "";
  const title = growthKinds[base.kind] + "基准";
  $("growthTitle").textContent = (clear ? "清除" : base.at ? "重设" : "记录") + title;
  confirm.textContent = clear ? "清除基准" : base.at ? "替换基准" : "记录基准";
  let scope = "";
  if (!clear) {
    setBusy(true);
    try {
      if (apps) {
        const selected = new Set(base.entries.map(e => e.path));
        const update = () => {
          $("growthSelected").textContent = "已选 " + paths.size + " 个应用，最多 12 个";
          confirm.disabled = !paths.size || paths.size > 12;
        };
        for (const app of await call("Applications")) {
          const label = element("label");
          const check = element("input");
          check.type = "checkbox";
          check.checked = selected.has(app.path);
          if (check.checked) paths.add(app.path);
          check.onchange = () => {
            if (check.checked) paths.add(app.path);
            else paths.delete(app.path);
            update();
          };
          const text = element("span","identity");
          text.append(element("span","name",app.name),element("span","path",shorten(app.path)));
          label.append(check,text);
          $("growthApps").append(label);
        }
        update();
        $("growthSearch").oninput = e => {
          const query = e.target.value.toLowerCase().trim();
          for (const row of $("growthApps").children) row.hidden = !row.textContent.toLowerCase().includes(query);
        };
      } else {
        const folder = await call("ChooseGrowthFolder");
        if (!folder.path) return;
        scope = folder.path + "\n";
      }
    } catch (error) {
      showError(error);
      return;
    } finally {
      setBusy(false,"本机记录");
    }
  }
  $("growthPrompt").textContent = clear ? "仅移除本机保存的这份对比记录。原文件、其他基准和磁盘容量历史都会保留。" :
    scope + "将路径、名称、时间和占用保存在本机。" + (base.at ? "扫描成功后会替换原基准。" : "");
  confirm.onclick = () => {
    $("growthDialog").close();
    return growthTask(clear ? "clear" : "record", Array.from(paths));
  };
  $("growthDialog").showModal();
  $("growthApps").scrollTop = 0;
}

$("trendMode").onchange = () => openInsight("history");
$("growthFilter").onchange = () => { if (growthReport) showGrowthComparison(growthReport); };
$("growthAction").onclick = () => growthBase?.at ? growthTask("compare") : editGrowth(false);
$("growthReset").onclick = () => editGrowth(false);
$("growthClear").onclick = () => editGrowth(true);
