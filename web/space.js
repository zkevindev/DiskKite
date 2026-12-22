let spaceMode = "list";
const typeLabels = {
  video:"视频", images:"图片", audio:"音频", documents:"文档", archives:"压缩包",
  apps:"应用与安装包", code:"代码与配置", databases:"数据库", models:"模型文件",
  logs:"日志", noExtension:"无扩展名", other:"其他文件"
};
const mapColors = ["#245dbc","#09796e","#7352af","#a54c27","#386f91","#99456c",
  "#3c7170","#4b5fa0","#7d5f29","#734479","#32698b","#586635","#804953","#495f82","#465c68"];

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
  return [...sorted.slice(0,15), {name:"其余 " + tail.length + " 项", more:true,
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

function renderSpaceChart(query) {
  const types = spaceMode === "types";
  const entries = types ? (breakdown.fileTypes || []).map(t => ({...t,name:typeLabels[t.kind] || t.kind})) :
    rankedEntries(breakdown.items,query);
  const total = entries.reduce((sum,item) => sum + item.bytes,0);
  const count = types ? entries.reduce((sum,t) => sum+t.count,0) : 0;
  const tiles = $("tiles"), ranking = $("ranking");
  tiles.replaceChildren();
  ranking.replaceChildren();
  ranking.scrollTop = 0;
  const scope = types ? count + " 个文件" : query ? "匹配项" : breakdown.app ? "关联位置" : "当前层级";
  $("chartScope").textContent = scope + " · " + format(total) + (breakdown.warnings ? " · 统计不完整" : "");
  const hint = types ? "按扩展名归类，含子目录。点击类型查看占用最大的文件。" :
    "点击文件夹进入下一级，点击文件在" + fileManager + "中定位。";
  function describe(entry) {
    $("chartFocus").textContent = entry ? (entry.path ? shorten(entry.path) : entry.name) :
      types ? "文件占用 · 不含目录自身的分配空间" : "面积表示占用比例";
    $("chartFocus").title = entry?.path || $("chartFocus").textContent;
    $("chartHint").textContent = entry ? format(entry.bytes) + " · " + share(entry.bytes) +
      (entry.kind ? " · " + entry.count + " 个文件" : entry.more ? " · 在列表中查看" : " · " + dateTime(entry.modifiedAt)) : hint;
  }
  function share(bytes) {
    const pct = total ? 100 * bytes / total : 0;
    return pct > 0 && pct < 0.1 ? "<0.1%" : pct.toFixed(1) + "%";
  }
  describe();
  if (!total) placeholder("tiles",query && !types ? "没有匹配的占用项" : "没有已分配的文件空间");
  if (!entries.length) placeholder("ranking","暂无排行");
  entries.forEach((entry,index) => {
    const colorIndex = entry.kind ? Object.keys(typeLabels).indexOf(entry.kind) : index;
    const tone = entry.more || colorIndex < 0 ? "#596878" : mapColors[colorIndex % mapColors.length];
    const tile = element("button","tile");
    tile.dataset.bytes = entry.bytes;
    const name = element("span","tileName",entry.name);
    const info = element("span","tileInfo",format(entry.bytes));
    const detail = entry.kind ? entry.count + " 个文件" : entry.more ? "查看列表" : entry.folder ? "进入目录" : "定位文件";
    tile.append(name, info, element("span","tileDetail",detail));
    if (entry.bytes) tiles.append(tile);
    const rank = element("button","rankEntry");
    const title = element("span","rankTitle");
    title.append(element("i","rankKey"), element("span","rankName",entry.name));
    rank.append(title, element("span","rankSize",format(entry.bytes)), element("span","rankPct",share(entry.bytes)));
    ranking.append(rank);
    const highlight = active => {
      tile.classList.toggle("lit",active);
      rank.classList.toggle("lit",active);
      describe(active ? entry : undefined);
    };
    for (const button of [tile,rank]) {
      button.style.setProperty("--tone",tone);
      button.title = (entry.path || entry.name) + "\n" + format(entry.bytes) + " · " + share(entry.bytes) + " · " + detail;
      button.setAttribute("aria-label",button.title);
      button.onclick = () => openChartEntry(entry);
      button.onmouseenter = button.onfocus = () => highlight(true);
      button.onmouseleave = button.onblur = () => highlight(false);
    }
  });
  placeTiles();
}

function initSpaceChart() {
  $("listMode").onclick = () => changeSpaceMode("list");
  $("mapMode").onclick = () => changeSpaceMode("map");
  $("typeMode").onclick = () => changeSpaceMode("types");
  new ResizeObserver(placeTiles).observe($("tiles"));
}
