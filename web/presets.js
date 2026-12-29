// Modular cleanup presets and unified multi-module review flow.
let presetsList = [];
let presetModulesMeta = [];
let activePresetID = "all";
let presetReviewReport = null;
let presetReviewSelected = new Set();

function summarizePresetSelection(report, selectedIds) {
  let count = 0;
  let bytes = 0;
  const byGroup = {};
  if (!report || !Array.isArray(report.groups)) return {count, bytes, byGroup};
  for (const grp of report.groups) {
    let gCount = 0;
    let gBytes = 0;
    for (const item of grp.items || []) {
      if (selectedIds.has(item.id)) {
        count++;
        bytes += item.bytes || 0;
        gCount++;
        gBytes += item.bytes || 0;
      }
    }
    byGroup[grp.key] = {count: gCount, bytes: gBytes, total: (grp.items || []).length};
  }
  return {count, bytes, byGroup};
}

async function loadPresets() {
  try {
    const [list, mods] = await Promise.all([
      call("Presets"),
      call("PresetModules").catch(() => [])
    ]);
    presetsList = list || [];
    presetModulesMeta = mods || [];
  } catch {
    presetsList = [];
  }
  renderPresetChips();
}

function renderPresetChips() {
  const box = $("presetChips");
  if (!box) return;
  box.replaceChildren();
  const makeChip = (id, label, removable = false) => {
    const btn = element("button", "preset-chip");
    btn.setAttribute("aria-pressed", String(activePresetID === id));
    btn.append(document.createTextNode(label));
    if (removable) {
      const del = element("span", "preset-del", "✕");
      del.title = tr("删除自定义方案", "Delete preset");
      del.onclick = async e => {
        e.stopPropagation();
        try {
          presetsList = await call("DeletePreset", id);
          if (activePresetID === id) activePresetID = "all";
          renderPresetChips();
          if (checkupReport) renderCheckup(checkupReport);
        } catch (err) { showError(err); }
      };
      btn.append(del);
    }
    btn.onclick = () => {
      activePresetID = id;
      renderPresetChips();
      if (checkupReport) renderCheckup(checkupReport);
    };
    box.append(btn);
  };
  makeChip("all", tr("全部项目", "All Categories"));
  for (const p of presetsList) {
    makeChip(p.id, isEn() && p.nameEn ? p.nameEn : p.name, !p.builtIn);
  }
}

function openCreatePresetDialog() {
  $("presetNameInput").value = "";
  const grid = $("presetChecks");
  grid.replaceChildren();
  const mods = presetModulesMeta.length ? presetModulesMeta : [
    {key: "safe", title: "开发工具缓存", titleEn: "Developer Caches", defaultOn: true},
    {key: "idecaches", title: "IDE 与测试工具", titleEn: "IDE & Test Tools", defaultOn: true},
    {key: "toolchains", title: "历史工具链版本", titleEn: "Runtime Toolchains"},
    {key: "installers", title: "遗留安装包", titleEn: "Leftover Installers", defaultOn: true},
    {key: "archives", title: "已解压压缩包", titleEn: "Unpacked Archives", defaultOn: true},
    {key: "aimodels", title: "AI 模型与本地 Agent", titleEn: "AI Models & Agents"},
    {key: "docker", title: "容器与镜像", titleEn: "Containers & Images"},
    {key: "appcaches", title: "浏览器与通讯缓存", titleEn: "Browser & Messengers"},
    {key: "xcode", title: "Xcode 开发占用", titleEn: "Xcode Storage"},
    {key: "residuals", title: "疑似卸载残留", titleEn: "Suspected Leftovers"}
  ];
  for (const mod of mods) {
    const lbl = element("label");
    const chk = element("input");
    chk.type = "checkbox";
    chk.value = mod.key;
    chk.checked = Boolean(mod.defaultOn);
    lbl.append(chk, document.createTextNode(isEn() ? mod.titleEn : mod.title));
    grid.append(lbl);
  }
  $("presetDialog").showModal();
  $("presetNameInput").focus();
}

function updatePresetReviewSummary() {
  const stats = summarizePresetSelection(presetReviewReport, presetReviewSelected);
  const allTotal = presetReviewReport ? presetReviewReport.totalCount : 0;
  const master = $("presetReviewAll");
  if (master) {
    master.checked = allTotal > 0 && stats.count === allTotal;
    master.indeterminate = stats.count > 0 && stats.count < allTotal;
    master.disabled = allTotal === 0;
  }
  for (const chk of document.querySelectorAll("#presetReviewList input[data-group-master]")) {
    const g = stats.byGroup[chk.dataset.groupMaster];
    if (!g) continue;
    chk.checked = g.total > 0 && g.count === g.total;
    chk.indeterminate = g.count > 0 && g.count < g.total;
  }
  $("presetReviewTotal").textContent = stats.count
    ? tr("已选 " + stats.count + " 项 · 预计移入 " + format(stats.bytes), "Selected " + stats.count + " items · " + format(stats.bytes))
    : tr("请勾选要移入系统回收站的项目", "Select items to move to System Trash");
  $("presetReviewConfirm").disabled = busy || stats.count === 0;
}

function renderPresetReviewDialog(report) {
  presetReviewReport = report;
  presetReviewSelected = new Set();
  // Require explicit selection, including recommended items.
  const title = isEn() && report.presetNameEn ? report.presetNameEn : report.presetName;
  $("presetReviewTitle").textContent = tr("聚合核对 · " + title, "Batch Review · " + title);
  $("presetReviewSubtitle").textContent = report.totalCount
    ? tr(
        "共发现 " + report.totalCount + " 项可逐一核对后移入系统回收站（总计 " + format(report.totalBytes) + "），清空前均可恢复。",
        "Found " + report.totalCount + " reviewable items (" + format(report.totalBytes) + " total). Recoverable until OS Trash is emptied."
      )
    : tr("当前方案下暂无可直接移入系统回收站的项目。", "No reviewable items found under this preset.");

  const list = $("presetReviewList");
  list.replaceChildren();
  if (!report.groups || !report.groups.length) {
    list.append(element("div", "empty preset-review-empty", tr("所有可移入回收站的模块均已整洁。", "All reviewable categories in this preset look clean.")));
  } else {
    for (const grp of report.groups) {
      const section = element("div", "preset-group");
      const head = element("div", "preset-group-head");
      const label = element("label", "preset-group-toggle");
      const gChk = element("input");
      gChk.type = "checkbox";
      gChk.checked = false;
      gChk.dataset.groupMaster = grp.key;
      gChk.onchange = () => {
        for (const item of grp.items) {
          if (gChk.checked) presetReviewSelected.add(item.id);
          else presetReviewSelected.delete(item.id);
        }
        for (const rowChk of section.querySelectorAll("input[data-item-id]")) {
          rowChk.checked = gChk.checked;
        }
        updatePresetReviewSummary();
      };
      const gTitle = isEn() && grp.titleEn ? grp.titleEn : grp.title;
      label.append(gChk, element("strong", "", gTitle), element("span", "note", tr(grp.items.length + " 项", grp.items.length + " items")));
      head.append(label, element("span", "preset-group-size", format(grp.bytes)));
      section.append(head);

      for (const item of grp.items) {
        const row = element("div", "preset-item");
        const chk = element("input");
        chk.type = "checkbox";
        chk.checked = false;
        chk.dataset.itemId = item.id;
        chk.onchange = () => {
          if (chk.checked) presetReviewSelected.add(item.id);
          else presetReviewSelected.delete(item.id);
          updatePresetReviewSummary();
        };
        const info = element("div", "preset-item-info");
        const top = element("div", "preset-item-top");
        top.append(element("span", "grade-tag " + item.level, gradeLabel(item.level)), element("span", "name", item.name));
        top.title = item.reason || "";
        if (item.subtitle) top.append(element("span", "preset-item-tag", item.subtitle));
        const pathEl = element("div", "path", item.path);
        pathEl.title = item.path;
        info.append(top, pathEl);

        const size = element("span", "preset-item-size", format(item.bytes));
        const reveal = element("button", "icon-btn");
        reveal.type = "button";
        reveal.title = tr("在" + fileManager + "中显示", "Reveal in " + fileManager);
        reveal.append(element("i", "i-folder"));
        reveal.onclick = () => call("Reveal", item.path).catch(showError);

        row.append(chk, info, size, reveal);
        section.append(row);
      }
      list.append(section);
    }
  }

  const extWrap = $("presetReviewExternal");
  extWrap.replaceChildren();
  if (report.externalModules && report.externalModules.length) {
    extWrap.hidden = false;
    extWrap.append(element("div", "preset-ext-head", tr("以下模块采用独立安全流程，请单独前往核对：", "Modules below use a separate safety workflow — review individually:")));
    for (const ext of report.externalModules) {
      const card = element("div", "preset-ext-row");
      const meta = element("div", "preset-ext-info");
      meta.append(
        element("strong", "", (isEn() && ext.titleEn ? ext.titleEn : ext.title) + " · " + format(ext.actionableBytes)),
        element("div", "note", isEn() && ext.noteEn ? ext.noteEn : ext.note)
      );
      const go = element("button", "subtle", tr("前往核对 ›", "Review ›"));
      go.type = "button";
      go.onclick = () => {
        $("presetReviewDialog").close();
        if (ext.targetView === "insights") goToInsight(ext.targetMode || insightMode);
        else switchView(ext.targetView);
      };
      card.append(meta, go);
      extWrap.append(card);
    }
  } else {
    extWrap.hidden = true;
  }

  updatePresetReviewSummary();
}

async function openPresetReview() {
  if (busy) return;
  setBusy(true, tr("正在并行核对方案内可清理项…", "Scanning reviewable items in preset…"));
  try {
    const report = await call("ReviewPreset", activePresetID);
    renderPresetReviewDialog(report);
    $("presetReviewDialog").showModal();
  } catch (err) {
    showError(err);
  } finally {
    setBusy(false, "");
  }
}

async function confirmPresetReviewClean() {
  if (busy || !presetReviewReport || !presetReviewSelected.size) return;
  const ids = Array.from(presetReviewSelected);
  setBusy(true, tr("正在将所选项移入系统回收站…", "Moving selected items to System Trash…"));
  $("presetReviewConfirm").disabled = true;
  try {
    const res = await call("ExecutePresetClean", ids);
    if (res.cancelled) return;
    $("presetReviewDialog").close();
    if (typeof invalidateReports === "function") invalidateReports();
    await runCheckup();
    $("resultTitle").textContent = tr("方案聚合清理完成", "Preset Cleanup Complete");
    $("delta").textContent = tr(
      "已将 " + (res.moved || []).length + " 项（" + format(res.bytes) + "）移到系统回收站" +
      ((res.skipped || []).length ? "，跳过 " + res.skipped.length + " 项" : "") + "。清空回收站后才会释放空间。",
      "Moved " + (res.moved || []).length + " items (" + format(res.bytes) + ") to System Trash" +
      ((res.skipped || []).length ? ", skipped " + res.skipped.length : "") + ". Empty OS Trash to reclaim disk space."
    );
    const results = $("results");
    results.replaceChildren();
    for (const m of res.modules || []) {
      const name = isEn() && m.titleEn ? m.titleEn : m.title;
      results.append(element("p", "", name + " · " + tr("移入 " + m.moved + " 项", "moved " + m.moved) +
        (m.skipped ? tr("（跳过 " + m.skipped + "）", " (skipped " + m.skipped + ")") : "") + " · " + format(m.bytes)));
    }
    for (const path of (res.skipped || []).slice(0, 12)) {
      results.append(element("p", "warning", tr("未能移走，请检查 ", "Skipped, check ") + shorten(path)));
    }
    $("receipt").showModal();
  } catch (err) {
    showError(err);
  } finally {
    setBusy(false, "");
    if ($("presetReviewDialog").open) updatePresetReviewSummary();
  }
}

if ($("addPresetBtn")) $("addPresetBtn").onclick = openCreatePresetDialog;
if ($("savePresetBtn")) {
  $("savePresetBtn").onclick = async () => {
    const name = $("presetNameInput").value.trim();
    const keys = Array.from($("presetChecks").querySelectorAll("input:checked"), i => i.value);
    if (!name || !keys.length) return;
    try {
      presetsList = await call("SavePreset", name, "", keys);
      activePresetID = presetsList[presetsList.length - 1]?.id || "all";
      $("presetDialog").close();
      renderPresetChips();
      if (checkupReport) renderCheckup(checkupReport);
    } catch (err) { showError(err); }
  };
}
if ($("reviewPresetBtn")) $("reviewPresetBtn").onclick = openPresetReview;
if ($("presetReviewAll")) {
  $("presetReviewAll").onchange = () => {
    if (!presetReviewReport) return;
    const checked = $("presetReviewAll").checked;
    presetReviewSelected = new Set();
    if (checked) {
      for (const grp of presetReviewReport.groups || []) {
        for (const item of grp.items || []) presetReviewSelected.add(item.id);
      }
    }
    for (const chk of document.querySelectorAll("#presetReviewList input[type=checkbox]")) {
      chk.checked = checked;
      chk.indeterminate = false;
    }
    updatePresetReviewSummary();
  };
}
if ($("presetReviewConfirm")) $("presetReviewConfirm").onclick = confirmPresetReviewClean;
