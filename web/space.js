let spaceMode = "list";
const typeLabels = {
  video:"视频", images:"图片", audio:"音频", documents:"文档", archives:"压缩包",
  apps:"应用与安装包", code:"代码与配置", databases:"数据库", models:"模型文件",
  logs:"日志", noExtension:"无扩展名", other:"其他文件"
};
const typeColors = {
  video:"#5485f5", images:"#32bca7", audio:"#e78a76", documents:"#9d8ae6",
  archives:"#eab266", apps:"#779bed", code:"#61becf", databases:"#99a6ba",
  models:"#c58fd2", logs:"#8fb787", noExtension:"#a5adb8", other:"#768296"
};
const mapColors = ["#447fee","#26a89a","#8870d6","#609dcc","#d69b4c","#7490c4",
  "#5fa8aa","#9b96cc","#8eacc9","#81aabb","#789cb8","#68a0bd","#74a3bf","#879bb3","#8598b0"];

// Split the longer edge at the prefix closest to half the remaining weight.
// Each partition owns its parent's exact area, including on narrow windows.
function tileLayout(weights, width, height) {
  const rects = [];
  function divide(start, end, x, y, w, h) {
    if (end - start === 1) {
      rects.push({x, y, w, h});
      return;
    }
    let sum = 0;
    for (let i = start; i < end; i++) sum += weights[i];
    let split = start + 1, first = weights[start];
    while (split < end - 1 && Math.abs(first + weights[split] - sum/2) < Math.abs(first - sum/2)) {
      first += weights[split++];
    }
    const fraction = first / sum;
    if (w >= h) {
      const cut = w * fraction;
      divide(start, split, x, y, cut, h);
      divide(split, end, x+cut, y, w-cut, h);
    } else {
      const cut = h * fraction;
      divide(start, split, x, y, w, cut);
      divide(split, end, x, y+cut, w, h-cut);
    }
  }
  if (weights.length) divide(0, weights.length, 0, 0, width, height);
  return rects;
}

function rankedEntries(items, query) {
  const sorted = items.filter(item => item.bytes > 0 &&
    (!query || item.name.toLowerCase().includes(query) || (item.category && item.path.toLowerCase().includes(query))))
    .sort((a,b) => b.bytes - a.bytes);
  if (sorted.length <= 15) return sorted;
  const tail = sorted.slice(15);
  const members = tail.filter(item => item.advice?.id);
  const advice = members.length ? {
    state:"partial", count:members.reduce((sum,item) => sum + item.advice.count,0),
    bytes:members.reduce((sum,item) => sum + item.advice.bytes,0),
    reason:"仅选择其余项目中通过检查的旧日志和缓存。点击「其余」可在列表中逐项查看判断依据。"
  } : null;
  return [...sorted.slice(0,15), {name:"其余 " + tail.length + " 项", more:true, members, advice,
    bytes:tail.reduce((sum, item) => sum + item.bytes, 0)}];
}

function chartVisible() {
  return !!breakdown && spaceMode !== "list";
}

function syncSpaceMode() {
  if (breakdown?.app && spaceMode === "types") spaceMode = "map";
  $("spaceModes").hidden = !breakdown;
  $("typeMode").hidden = !!breakdown?.app;
  for (const [id, mode] of [["listMode","list"],["mapMode","map"],["typeMode","types"]]) {
    $(id).setAttribute("aria-pressed", String(spaceMode === mode));
  }
  $("analysis").classList.toggle("chart", chartVisible());
  $("spaceChart").hidden = !chartVisible();
  $("query").parentElement.hidden = chartVisible() && spaceMode === "types";
  if (!chartVisible()) {
    $("tiles").replaceChildren();
    $("typeWheel").replaceChildren();
    $("ranking").replaceChildren();
  }
}

function changeSpaceMode(mode) {
  if (busy || !breakdown || spaceMode === mode) return;
  spaceMode = mode;
  chosenRows.clear();
  matchingRows = [];
  onlyEligible = false;
  renderFilter();
  renderDirectories();
  $("status").textContent = analysisStatus();
  $("directories").scrollTop = 0;
}

function openType(entry) {
  $("typeHeading").textContent = entry.name + " · " + format(entry.bytes);
  $("typeSummary").textContent = "共 " + entry.count + " 个文件，按占用列出最大的 " + entry.largest.length + " 个。";
  const list = $("typeFiles");
  list.replaceChildren();
  for (const item of entry.largest) {
    const row = element("div","row");
    const meta = element("div","meta");
    meta.append(element("span","name",item.path.split(separator).pop()),
      element("span","path",shorten(item.path)));
    meta.title = item.path;
    row.append(meta, updateCell(item), element("span","value",format(item.bytes)), revealButton(item.path));
    list.append(row);
  }
  const advice = !readOnly() && entry.advice;
  $("typeAdvice").hidden = readOnly();
  $("typeAdvice").textContent = advice ? advice.reason : "此类型没有符合清理规则的文件。";
  $("typeReview").hidden = !advice?.id;
  if (advice?.id) {
    $("typeReview").textContent = "查看 " + advice.count + " 个可清理文件…";
    $("typeReview").onclick = () => {
      $("typeDialog").close();
      previewRows([advice.id], false);
    };
  }
  $("typeDialog").showModal();
  list.scrollTop = 0;
}

function openChartEntry(entry) {
  if (busy) return;
  if (entry.more) {
    order.analysis = {field:"bytes",descending:true};
    sortButtons("analysis");
    changeSpaceMode("list");
    const next = $("directories").children[15];
    if (next) {
      next.scrollIntoView({block:"start"});
      next.querySelector("button")?.focus({preventScroll:true});
    }
  } else if (entry.kind) openType(entry);
  else if (entry.folder) enterDirectory(entry);
  else call("Reveal",entry.path).catch(showError);
}

function placeTiles() {
  const container = $("tiles");
  const tiles = [...container.querySelectorAll(".tile")];
  if (!tiles.length || !container.clientWidth || !container.clientHeight) return;
  const rects = tileLayout(tiles.map(t => Number(t.dataset.bytes)),container.clientWidth,container.clientHeight);
  tiles.forEach((tile, i) => {
    const {x,y,w,h} = rects[i];
    Object.assign(tile.style,{left:x+"px",top:y+"px",width:w+"px",height:h+"px"});
    tile.classList.toggle("tiny", w < 55 || h < 33);
    tile.classList.toggle("compact", w < 108 || h < 70);
    tile.classList.toggle("roomy", w >= 160 && h >= 115);
  });
}

// Use a small angular gap only where the two segments can afford it.
function ringArcs(entries,total) {
  let offset = 0;
  const full = 2*Math.PI;
  const multiple = entries.filter(entry => entry.bytes > 0).length > 1;
  return entries.map(({bytes}) => {
    if (!total || !bytes) return null;
    const span = full*(bytes/total);
    const gap = multiple ? Math.min(0.021,span/5) : 0;
    const start = offset + gap/2;
    offset += span;
    return {start, span:span-gap};
  });
}

function segment(arc) {
  const svg = "http://www.w3.org/2000/svg";
  const circle = arc.span >= 2*Math.PI;
  const el = document.createElementNS(svg, circle ? "circle" : "path");
  if (circle) {
    el.setAttribute("cx","160");
    el.setAttribute("cy","160");
    el.setAttribute("r","127");
  } else {
    const point = a => (160+127*Math.sin(a)) + " " + (160-127*Math.cos(a));
    el.setAttribute("d","M"+point(arc.start)+" A127 127 0 "+(arc.span>Math.PI ? 1 : 0)+" 1 "+point(arc.start+arc.span));
  }
  $("typeWheel").append(el);
  return el;
}

function renderSpaceChart(query) {
  const types = spaceMode === "types";
  const entries = types ? (breakdown.fileTypes || []).map(t => ({...t,name:typeLabels[t.kind] || t.kind})) :
    rankedEntries(breakdown.items,query);
  $("chartActions").hidden = readOnly();
  setReviewRows(readOnly() ? [] : entries.flatMap(entry => entry.members || [entry]));
  const total = entries.reduce((sum,item) => sum + item.bytes,0);
  const count = types ? entries.reduce((sum,t) => sum+t.count,0) : 0;
  const tiles = $("tiles"), ranking = $("ranking");
  $("spaceChart").classList.toggle("byType",types);
  $("distribution").hidden = !types || !total;
  tiles.hidden = types && !!total;
  tiles.replaceChildren();
  $("typeWheel").replaceChildren();
  ranking.replaceChildren();
  ranking.scrollTop = 0;
  const crumb = !types && breakdown.path ? shorten(breakdown.path) : "";
  const scope = types ? "文件占用分布" : (query ? "匹配项" : breakdown.app ? "关联位置" : crumb || "当前层级") + " · " + format(total);
  $("chartScope").textContent = scope + (breakdown.warnings ? " · 统计不完整" : "");
  $("chartScope").title = breakdown.path || "";
  const hint = types ? "按扩展名归类，含子目录。点击类型查看占用最大的 10 个文件。" :
    "点击文件夹进入下一级，点击文件在" + fileManager + "中定位" + (mac ? "；悬停文件按空格键 Quick Look 预览。" : "。");
  function describe(entry) {
    if (types) {
      $("wheelName").textContent = entry ? entry.name : "全部文件";
      $("wheelSize").textContent = format(entry ? entry.bytes : total);
      $("wheelCount").textContent = (entry ? entry.count : count) + " 个文件";
      return;
    }
    $("chartFocus").textContent = entry ? (entry.path ? shorten(entry.path) : entry.name) : "面积表示占用比例";
    $("chartFocus").title = entry?.path || $("chartFocus").textContent;
    $("chartHint").textContent = entry ? format(entry.bytes) + " · " + share(entry.bytes) +
      (entry.more ? " · 在列表中查看" : " · " + dateTime(entry.modifiedAt)) : hint;
  }
  function share(bytes) {
    const pct = total ? 100 * bytes / total : 0;
    return pct > 0 && pct < 0.1 ? "<0.1%" : pct.toFixed(1) + "%";
  }
  const arcs = types ? ringArcs(entries,total) : [];
  describe();
  $("chartHint").textContent = hint;
  if (!total) placeholder("tiles",query && !types ? "没有匹配的占用项" : "没有已分配的文件空间");
  if (!entries.length) placeholder("ranking","暂无排行");
  let activeMark, activeRank;
  entries.forEach((entry,index) => {
    const tone = types ? typeColors[entry.kind] || typeColors.other :
      entry.more ? "#8996a9" : mapColors[index];
    const rank = element("button","rankEntry");
    const title = element("span","rankTitle");
    title.append(element("i","rankKey"), element("span","rankName",entry.name));
    rank.append(title);
    let mark;
    if (types) {
      const number = entry.count.toLocaleString("zh-CN", entry.count >= 1e6 ? {notation:"compact"} : {});
      rank.append(element("span","rankCount",number));
      if (arcs[index]) mark = segment(arcs[index]);
    } else {
      mark = element("button","tile");
      mark.dataset.bytes = entry.bytes;
      const name = element("span","tileName",entry.name);
      const info = element("span","tileInfo",format(entry.bytes));
      mark.append(element("i",entry.more ? "i-storage" : entry.folder ? "i-folder" : "i-file"),name,info);
      tiles.append(mark);
    }
    rank.append(element("span","rankSize",format(entry.bytes)),element("span","rankPct",share(entry.bytes)));
    if (!readOnly() && entry.advice?.count && (entry.advice.id || entry.members?.length)) {
      const group = element("div","rankGroup");
      const actions = element("div","rankReview");
      const {control,verdict} = reviewControls(entry,entry.members);
      verdict.replaceChildren("可清理 " + entry.advice.count + " 个 · " + format(entry.advice.bytes));
      verdict.setAttribute("aria-label", entry.name + " · " + verdict.textContent + "，查看依据");
      actions.append(control,verdict);
      group.append(rank,actions);
      ranking.append(group);
    } else ranking.append(rank);
    const detail = entry.kind ? entry.count + " 个文件" : entry.more ? "查看列表" : entry.folder ? "进入目录" : "定位文件";
    const label = (entry.path || entry.name) + " · " + format(entry.bytes) + " · " + share(entry.bytes) + " · " + detail;
    rank.title = entry.advice?.reason ? label + "\n" + entry.advice.reason : label;
    rank.setAttribute("aria-label",label);
    if (!types) {
      mark.title = rank.title;
      mark.setAttribute("aria-label",label);
      if (!entry.folder && !entry.more && entry.path && typeof attachQuickLook === "function") {
        attachQuickLook(mark, entry.path);
        attachQuickLook(rank, entry.path);
      }
    }
    const highlight = active => {
      if (!active && activeRank !== rank) return;
      activeMark?.classList.remove("lit");
      activeRank?.classList.remove("lit");
      activeMark = active ? mark : null;
      activeRank = active ? rank : null;
      mark?.classList.toggle("lit",active);
      rank.classList.toggle("lit",active);
      describe(active ? entry : undefined);
    };
    for (const target of [mark,rank]) {
      if (!target) continue;
      target.style.setProperty("--tone",tone);
      target.onclick = () => openChartEntry(entry);
      target.onmouseenter = target.onfocus = () => highlight(true);
      target.onmouseleave = target.onblur = () => highlight(false);
    }
  });
  if (!types) placeTiles();
}

function buildBreadcrumbs(basePath, currentPath, sep = "/") {
  if (!currentPath) return [];
  const norm = p => p.length > 1 && p.endsWith(sep) ? p.slice(0, -1) : p;
  const base = basePath ? norm(basePath) : "";
  const cur = norm(currentPath);
  if (!base || (cur !== base && !cur.startsWith(base + sep))) {
    const label = cur.split(sep).filter(Boolean).pop() || cur;
    return [{label, path: cur}];
  }
  const baseLabel = base.split(sep).filter(Boolean).pop() || base;
  const crumbs = [{label: baseLabel, path: base}];
  if (cur === base) return crumbs;
  const rel = cur.slice(base.length + sep.length).split(sep).filter(Boolean);
  let acc = base;
  for (const part of rel) {
    acc = (acc.endsWith(sep) ? acc : acc + sep) + part;
    crumbs.push({label: part, path: acc});
  }
  return crumbs;
}

function initSpaceChart() {
  $("chartReview").onclick = previewSelection;
  $("listMode").onclick = () => changeSpaceMode("list");
  $("mapMode").onclick = () => changeSpaceMode("map");
  $("typeMode").onclick = () => changeSpaceMode("types");
  new ResizeObserver(placeTiles).observe($("tiles"));
}
