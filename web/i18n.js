// Bilingual (zh / en) UI translator with lossless zh snapshot restoration
// plus dynamic localization for backend-supplied titles, subtitles, and reasons.
const enTextById = {
  checkup: "Space Checkup",
  health: "System Status",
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
  idecaches: "IDE & Agents",
  toolchains: "Toolchains",
  appcaches: "Apps & Cloud",
  installers: "Installers",
  archives: "Archives & VMs",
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
  reviewToolchains: "Review Versions…",
  reviewAppCaches: "Review Caches…",
  evictICloud: "Evict Local Copies…",
  reviewInstallers: "Review Installers…",
  reviewArchives: "Review Archives…",
  reviewXcode: "Review Folders…",
  reviewContainers: "Review Cleanup…",
  reviewResiduals: "Review Leftovers…",
  cloneCopies: "APFS Lossless Dedup…",
  reviewCopies: "Move to Recovery…",
  exportCheckupMd: "Export Markdown…",
  exportCheckupJson: "Export JSON…",
  checkupSpace: "Open Space Analysis ›",
  openLedgerBtn: "View Ledger…",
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
  setViewLedger: "View Ledger…",
  setClearLedger: "Clear Ledger…",
  setRunGuardNow: "Run Snapshot Now",
  setOpenBin: "Open Recovery Zone ›",
  setCheckUpdate: "Check for Updates",
  setDocGuide: "User Guide",
  setDocIssues: "Feedback",
  setReset: "Reset to Defaults",
  addProtectedBtn: "Add Folder…",
  addPresetBtn: "+ Custom Preset…",
  takeTimelineBtn: "Take Folder Snapshot",
  insightSelectAll: "Select Eligible",
  closeProtectedBtn: "Done",
  closeLedgerBtn: "Done",
  clearLedgerDlgBtn: "Clear Ledger…"
};

const enExactText = {
  "分析与查找": "Analyze & Find",
  "清理与恢复": "Clean & Recover",
  "仅在本机处理": "Processed locally only",
  "空间体检": "Space Checkup",
  "系统状态": "System Status",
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
  "CPU 负载": "CPU Load",
  "内存占用": "Memory Usage",
  "电池电量": "Battery",
  "快捷方案": "Presets",
  "启用顶部菜单栏常驻图标": "Show Menu Bar Icon",
  "在系统菜单栏实时显示可用空间，并支持一键打开常用页面": "Display live free space in the menu bar with quick jumps to core views",
  "关闭主窗口时驻留菜单栏": "Keep Running in Menu Bar on Close",
  "点击窗口关闭按钮后隐藏主窗口而非退出应用（需先开启菜单栏图标）": "Hide the window instead of quitting when clicking Close (requires menu bar icon)",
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
  "加入保护的目录在项目清理、AI 模型、IDE 缓存、Xcode 和疑似残留中始终锁定": "Protected folders stay locked across Projects, AI Models, IDE Caches, Toolchains, App Caches, Installers, Xcode, and Leftovers",
  "后台定时快照与低空间预警（macOS）": "Scheduled Snapshots & Low-Disk Guard (macOS)",
  "启用 LaunchAgent 定时守护": "Enable LaunchAgent Background Guard",
  "按计划静默记录一次容量快照，空间不足或异常暴涨时发送系统通知，不删除任何文件": "Quietly records space snapshots on schedule and notifies on low free space or sudden spikes without deleting anything",
  "检查周期": "Check Interval",
  "低空间提醒阈值（GiB）": "Low Free-Space Alert (GiB)",
  "异常增长提醒阈值（GiB）": "Growth Spike Alert (GiB)",
  "每天": "Daily",
  "每周": "Weekly",
  "隐私与网络": "Privacy & Network",
  "启动时自动检查新版本": "Check for Updates on Launch",
  "关闭后应用完全离线运行，不发起任何网络请求；仍可手动点击检查更新": "Turn off for 100% offline operation; manual checks remain available",
  "权限与本机数据": "Permissions & Local Data",
  "完全磁盘访问权限（macOS）": "Full Disk Access (macOS)",
  "本地配置与历史数据": "Local Config & History",
  "清理历史账单": "Cleanup History Ledger",
  "DiskKite 回收区": "DiskKite Recovery Zone",
  "关于 DiskKite": "About DiskKite",
  "本机分析 · 无需登录 · 无需 API 密钥": "Local-only · No login · No API keys",
  "配置仅保存在本机，不会上传。只读命令行参数不受界面偏好影响。": "Preferences are stored locally only and never uploaded. CLI flags stay read-only.",
  "体检完全只读，不会自动删除任何文件。点击任意卡片前往对应页面逐项核对。": "Checkup is strictly read-only and never deletes files automatically. Click any card to review.",
  "系统状态完全只读；需要管理员权限的维护命令仅提供核对复制，不会后台提权。": "System status is strictly read-only; admin maintenance commands are copyable for manual verification without background elevation.",
  "安全系统维护": "Safe System Maintenance",
  "用户级启动项（~/Library/LaunchAgents）": "User LaunchAgents (~/Library/LaunchAgents)"
};

const enCheckupTitles = {
  safe: "Developer Caches",
  docker: "Containers & Images",
  aimodels: "Local AI Models",
  idecaches: "IDE & AI Agent Caches",
  toolchains: "Runtime Toolchains",
  appcaches: "Browser, Messenger & iCloud",
  installers: "Leftover Installers",
  archives: "Unpacked Archives & VMs",
  xcode: "Xcode Storage",
  residuals: "Suspected Leftovers",
  bin: "Recovery Zone",
  hidden: "APFS Hidden Space"
};

const enCheckupActions = {
  safe: "Review Safe Cleanup",
  docker: "Review Containers",
  aimodels: "Review Models",
  idecaches: "Review Caches",
  toolchains: "Review Versions",
  appcaches: "Review Caches",
  installers: "Review Installers",
  archives: "Review Archives",
  xcode: "Review Xcode",
  residuals: "Review Leftovers",
  bin: "Open Recovery Zone",
  hidden: "View Diagnostics"
};

const enReasonMap = {
  "当前激活版本（受保护）": "Active version (protected)",
  "已加入永久保护": "Protected path",
  "无法完整统计": "Unable to measure completely",
  "含 Git 目录": "Contains Git directory",
  "历史版本 · 核对后可移入回收站": "Inactive version · Trashable",
  "旧版本 Cellar（只读 · 运行 brew cleanup）": "Old Homebrew keg (run brew cleanup)",
  "浏览器缓存 · 可移入回收站": "Browser cache · Trashable",
  "应用缓存 · 可移入回收站": "App cache · Trashable",
  "崩溃日志 · 可移入回收站": "Crash reports · Trashable",
  "用户应用日志 · 可移入回收站": "User app logs · Trashable",
  "已下载到本地（30 天未改 · 可仅释放本地副本，保留云端）": "Downloaded locally (>30d · Evict local copy only)",
  "遗留安装包 · 核对后可移入回收站": "Leftover installer · Trashable",
  "镜像当前已挂载（请先推出）": "Disk image mounted (eject first)",
  "存在同名解压目录 · 可核对移入回收站": "Unpacked sibling exists · Trashable",
  "虚拟磁盘镜像（只读保护）": "Virtual disk image (read-only)",
  "虚拟机包（只读保护）": "VM bundle (read-only)",
  "AI 代理日志缓存 · 可移入回收站": "AI agent log cache · Trashable",
  "AI 代理临时快照 · 可移入回收站": "AI agent temp snapshots · Trashable",
  "历史编辑缓存 · 核对后可移入回收站": "Edit history cache · Trashable",
  "过期任务缓存 · 可移入回收站": "Stale task cache · Trashable",
  "可重建缓存 · 可移入回收站": "Rebuildable cache · Trashable",
  "含对话历史（只读保护）": "Contains chat history (read-only)",
  "含历史任务（只读展示）": "Contains task history (read-only)",
  "模拟器镜像（只读）": "Emulator image (read-only)",
  "旧版本缓存 · 推荐核对": "Old version cache · Review",
  "IDE 索引缓存 · 可重建": "IDE index cache · Rebuildable",
  "编辑器缓存 · 可移入回收站": "Editor cache · Trashable",
  "孤立工作区缓存 · 可核对": "Orphaned workspace cache · Review",
  "可重新下载 · 可核对": "Redownloadable · Review",
  "可重建索引缓存 · 可移入回收站": "Rebuildable index · Trashable"
};

function isEn() {
  return typeof appSettings !== "undefined" && appSettings.language === "en";
}

function tr(zh, en) {
  return isEn() ? en : zh;
}

function localizeReason(text) {
  if (!isEn() || !text) return text || "";
  return enReasonMap[text] || text;
}

function localizeCheckupCard(cat) {
  if (!isEn()) return {title: cat.title, subtitle: cat.subtitle, actionLabel: cat.actionLabel};
  const title = enCheckupTitles[cat.key] || cat.title;
  const actionLabel = enCheckupActions[cat.key] || cat.actionLabel;
  let subtitle = cat.subtitle;
  if (cat.count > 0 && !cat.infoOnly) {
    subtitle = cat.count + " reviewable item" + (cat.count === 1 ? "" : "s");
  } else if (cat.key === "hidden") {
    subtitle = "APFS purgeable, local snapshots & iOS backups";
  } else if (cat.key === "bin") {
    subtitle = cat.count > 0 ? cat.count + " file(s) staged in Recovery Zone" : "Recovery Zone is empty";
  } else if (cat.totalBytes === 0) {
    subtitle = "Clean — nothing notable found";
  }
  return {title, subtitle, actionLabel};
}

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
  for (const el of document.querySelectorAll(".nav-group, .settings-heading, .setting-info strong, .setting-info .note, .kicker, .seg button, .privacy > span, #checkupView footer .note, #settingsView footer .note, #healthView footer .note")) {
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
    health: en ? "System Status" : "系统状态",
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
