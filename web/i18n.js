// Bilingual (zh / en) UI translator with lossless zh snapshot restoration.
const enTextById = {
  checkup: "Space Checkup",
  space: "Space Analysis",
  large: "Large Files",
  insights: "Deep Analysis",
  caches: "Tool Caches",
  safe: "Safe Cleanup",
  bin: "Recovery Zone",
  byFolder: "By Folder",
  byApp: "By App",
  excludeButton: "Exclusions",
  stop: "Stop Scan",
  refresh: "Rescan",
  duplicates: "Duplicates",
  projects: "Projects",
  worktrees: "Git Worktrees",
  aimodels: "AI Models",
  docker: "Containers",
  idecaches: "IDE & Browsers",
  xcode: "Xcode",
  residuals: "Leftovers",
  history: "Space Trends",
  chooseDuplicates: "Choose Folder…",
  chooseProjects: "Choose Folder…",
  chooseRepo: "Choose Repo / Workspace…",
  recordSpace: "Record Capacity",
  growthAction: "Record Baseline…",
  growthReset: "Reset Baseline…",
  growthClear: "Clear Baseline…",
  reviewProjects: "Review Folders…",
  reviewAI: "Review Models…",
  reviewIDE: "Review Caches…",
  reviewXcode: "Review Folders…",
  reviewContainers: "Review Cleanup…",
  reviewResiduals: "Review Leftovers…",
  reviewCopies: "Review Copies…",
  exportCheckupMd: "Export Markdown…",
  exportCheckupJson: "Export JSON…",
  checkupSpace: "Open Space Analysis ›",
  analyzeVolume: "Analyze Volume ›",
  devBack: "All Tools",
  devAll: "View All Candidate Files",
  devScope: "Scope",
  largeChoose: "Choose Folder…",
  sendToTrash: "Move to System Trash…",
  clean: "Delete Selected…",
  choose: "Choose Folder…",
  back: "Up One Level",
  listMode: "List",
  mapMode: "Treemap",
  typeMode: "File Types",
  uninstall: "Uninstall App…",
  review: "Delete Selected…",
  setEditExclusions: "Edit Rules…",
  setManageProtected: "Manage Protected…",
  setOpenPrivacy: "Open System Settings…",
  setClearHistory: "Clear History…",
  setOpenBin: "Open Recovery Zone ›",
  setCheckUpdate: "Check for Updates",
  setDocGuide: "User Guide",
  setDocIssues: "Feedback",
  setReset: "Reset to Defaults",
  addProtectedBtn: "Add Folder…",
  closeProtectedBtn: "Done"
};

const enExactText = {
  "分析与查找": "Analyze & Find",
  "清理与恢复": "Clean & Recover",
  "仅在本机处理": "Processed locally only",
  "空间体检": "Space Checkup",
  "空间分析": "Space Analysis",
  "大文件": "Large Files",
  "深度分析": "Deep Analysis",
  "工具缓存": "Tool Caches",
  "缓存统计": "Cache Stats",
  "安全清理": "Safe Cleanup",
  "回收区": "Recovery Zone",
  "设置": "Settings",
  "可核对释放": "Actionable Space",
  "隐形与待清空": "Hidden & Pending",
  "内置卷可用": "Built-in Free Space",
  "外观与显示": "Appearance & Display",
  "界面语言": "Language",
  "切换简体中文或英文界面": "Switch between Simplified Chinese and English",
  "主题外观": "Appearance",
  "切换浅色、深色或跟随系统外观": "Follow system or choose light / dark theme",
  "跟随系统": "System",
  "浅色": "Light",
  "深色": "Dark",
  "空间容量单位": "Storage Units",
  "二进制（GiB / MiB）或与访达一致的十进制（GB / MB）": "Binary (GiB / MiB) or Finder-style decimal (GB / MB)",
  "启动默认页面": "Startup View",
  "打开 DiskKite 后自动进入的视图": "Initial view opened when launching DiskKite",
  "扫描与默认阈值": "Scanning & Defaults",
  "安全清理默认未修改天数": "Safe Cleanup Default Age",
  "开发工具缓存页默认选中的时长门槛": "Default inactivity threshold for developer caches",
  "项目清理默认未修改天数": "Project Cleanup Default Age",
  "项目依赖与产物页默认选中的静默时长": "Default inactivity threshold for project artifacts",
  "大文件默认最小体积": "Large Files Minimum Size",
  "进入「大文件」页面时的默认过滤下限": "Default size filter when opening Large Files",
  "全局扫描排除规则": "Global Scan Exclusions",
  "永久保护路径": "Protected Paths",
  "加入保护的目录在项目清理、AI 模型、IDE 缓存、Xcode 和疑似残留中始终锁定": "Protected folders stay locked across Projects, AI Models, IDE Caches, Xcode, and Leftovers",
  "隐私与网络": "Privacy & Network",
  "启动时自动检查新版本": "Check for Updates on Launch",
  "关闭后应用完全离线运行，不发起任何网络请求；仍可手动点击检查更新": "Turn off for 100% offline operation; manual checks remain available",
  "权限与本机数据": "Permissions & Local Data",
  "完全磁盘访问权限（macOS）": "Full Disk Access (macOS)",
  "本地配置与历史数据": "Local Config & History",
  "DiskKite 回收区": "DiskKite Recovery Zone",
  "关于 DiskKite": "About DiskKite",
  "本机分析 · 无需登录 · 无需 API 密钥": "Local-only · No login · No API keys",
  "配置仅保存在本机，不会上传。只读命令行参数不受界面偏好影响。": "Preferences are stored locally only and never uploaded. CLI flags stay read-only.",
  "体检完全只读，不会自动删除任何文件。点击任意卡片前往对应页面逐项核对。": "Checkup is strictly read-only and never deletes files automatically. Click any card to review."
};

function setElementLabel(el, text) {
  if (!el) return;
  const icon = el.querySelector(":scope > i");
  if (icon) {
    el.replaceChildren(icon, document.createTextNode(text));
  } else {
    el.textContent = text;
  }
}

function getElementLabel(el) {
  if (!el) return "";
  return el.textContent.trim();
}

function applyLanguage(lang) {
  const en = lang === "en";
  document.documentElement.lang = en ? "en" : "zh-CN";
  for (const [id, enLabel] of Object.entries(enTextById)) {
    const el = $(id);
    if (!el) continue;
    if (!el.dataset.zh) el.dataset.zh = getElementLabel(el);
    setElementLabel(el, en ? enLabel : el.dataset.zh);
  }
  for (const el of document.querySelectorAll(".nav-group, .settings-heading, .setting-info strong, .setting-info .note, .kicker, .seg button, .privacy > span, #checkupView footer .note, #settingsView footer .note")) {
    if (el.id && enTextById[el.id]) continue;
    if (!el.dataset.zh) el.dataset.zh = getElementLabel(el);
    const zh = el.dataset.zh;
    if (en && enExactText[zh]) {
      setElementLabel(el, enExactText[zh]);
    } else if (!en && zh) {
      setElementLabel(el, zh);
    }
  }
  const headingMap = {
    checkup: en ? "Space Checkup" : "空间体检",
    settings: en ? "Settings" : "设置",
    insights: en ? "Deep Analysis" : "深度分析",
    analysis: en ? "Space Analysis" : "空间分析",
    cleanup: en ? (mac ? "Tool Caches" : "Cache Stats") : cacheTitle(),
    large: en ? "Large Files" : "大文件",
    safe: en ? "Safe Cleanup" : "安全清理",
    bin: en ? "Recovery Zone" : "回收区"
  };
  if ($("heading") && headingMap[view]) $("heading").textContent = headingMap[view];
  if ($("paletteInput")) $("paletteInput").placeholder = en ? "Jump to view, volume, or action… (⌘K)" : "快速跳转到页面、外接卷或操作… (⌘K)";
}
