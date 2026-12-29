// Complete bilingual (zh / en) UI translator with lossless zh snapshot restoration,
// full <option>/placeholder coverage, and automatic dynamic-text localization in English mode.
const enTextById = {
  referenceRootsTitle: "Project reference folders",
  referenceRootsHint: "Check extra folders and attached drives for runtime and image references on the next scan.",
  setReferenceRoots: "Manage folders…",
  checkup: "Space Checkup",
  health: "System Status",
  ports: "Ports",
  portAll: "All",
  reviewPresetBtn: "Batch Review…",
  protectRoot: "Protect Folder",
  presetReviewTitle: "Batch Preset Review",
  presetReviewAllLabel: "Select all reviewable items",
  presetReviewCancel: "Cancel",
  presetReviewConfirm: "Move to System Trash…",
  portColumn: "Protocol & port",
  processColumn: "Process",
  addressColumn: "Bound address",
  portTimeColumn: "Uptime / Started",
  actionColumn: "Action",
  portNote: "Visible local TCP listeners and UDP bindings. Ending a process affects all of its ports and tasks.",
  space: "Space Analysis",
  large: "Large Files",
  insights: "Deep Analysis",
  insightAllLabel: "All tools",
  insightGroup0: "Files",
  insightGroup1: "Development",
  insightGroup2: "AI & Runtimes",
  insightGroup3: "System & Trends",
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
  aimodels: "AI & Agents",
  docker: "Containers",
  idecaches: "IDE & Tools",
  toolchains: "Toolchains",
  appcaches: "Apps & Cloud",
  installers: "Installers",
  archives: "Archives & VMs",
  xcode: "Xcode",
  residuals: "Leftovers",
  history: "Space Trends",
  chooseDuplicates: "Choose Folder…",
  selectAllDuplicates: "Select All Copies",
  chooseProjects: "Choose Folder…",
  chooseRepo: "Choose Repo / Workspace…",
  recordSpace: "Record Capacity",
  takeTimelineBtn: "Take Folder Snapshot",
  growthAction: "Record Baseline…",
  growthReset: "Reset Baseline…",
  growthClear: "Clear Baseline…",
  reviewProjects: "Review Folders…",
  reviewAI: "Review Cleanup…",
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
  addPresetBtn: "+ Custom Preset…",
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
  closeProtectedBtn: "Done",
  closeLedgerBtn: "Done",
  clearLedgerDlgBtn: "Clear Ledger…",
  insightSelectAll: "Select Eligible",
  savePresetBtn: "Save Preset",
  updateOpenWebBtn: "Open Releases in Browser",
  updateDownloadBtn: "Download & Verify (SHA-256)",
  prevPage: "Previous",
  nextPage: "Next"
};

const enExactText = {
  "监听端口或进程身份已变化，请刷新后重试": "The ports or process identity changed. Rescan and try again.",
  "无法完整读取本机端口，请检查系统权限": "Could not read local ports. Check system permissions.",
  "请通过应用窗口确认": "Confirm in the app window.",
  "分析与查找": "Analyze & Find",
  "清理与恢复": "Clean & Recover",
  "仅在本机处理": "Processed locally only",
  "内置磁盘": "Built-in Disk",
  "个人目录所在卷": "Home Volume",
  "数据卷": "Data Volume",
  "已用空间": "Used Space",
  "系统及其他": "System & Other",
  "保留及其他": "Reserved & Other",
  "可用空间": "Available",
  "本机偏好": "Preferences",
  "实时只读监控": "Live read-only",
  "只读分析": "Read-only",
  "智能分析": "Smart Analysis",
  "仅看可删": "Cleanable Only",
  "仅看缓存": "Caches Only",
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
  "文件": "Files",
  "开发与 AI": "Dev & AI",
  "系统与趋势": "System & Trends",
  "全选": "Select All",
  "本页": "Page",
  "全部": "All",
  "仅看可核对": "Eligible only",
  "仅看可清理": "Cleanable only",
  "仅看历史版本": "Old versions only",
  "仅看可移入项": "Eligible only",
  "至少未修改": "Untouched for",
  "按大小降序": "Largest first",
  "按最近修改": "Recently modified",
  "按名称": "Name",
  "按占用排序": "Sorted by size",
  "最近修改": "Modified",
  "最近更新": "Updated",
  "占用空间": "Size",
  "全部来源": "All sources",
  "全部分类": "All categories",
  "本地模型": "Local Models",
  "Agent 可清缓存": "Agent Caches",
  "Agent 只读数据": "Agent Data (Read-Only)",
  "浏览器缓存": "Browsers",
  "通讯软件缓存": "Messengers",
  "日志与崩溃报告": "Logs & Crashes",
  "iCloud 本地副本": "iCloud Local",
  "磁盘容量": "Disk Capacity",
  "多快照时间轴对比": "Snapshot Timeline",
  "目录变化": "Folder Growth",
  "应用变化": "App Growth",
  "项目产物变化": "Project Growth",
  "隐形空间诊断": "APFS Hidden Space",
  "基准快照": "From",
  "对比快照": "To",
  "仅看变化": "Changes only",
  "占用增长": "Increased",
  "占用减少": "Decreased",
  "全部项目": "All items",
  "全部类型": "All types",
  "全部修改时间": "Any age",
  "选择扫描范围": "Choose scan scope",
  "每 3 秒自动刷新": "Auto-refresh every 3s",
  "系统状态只读监控": "Read-only system telemetry",
  "一键并行体检": "Parallel Space Checkup",
  "预计可清理": "Estimated Cleanable",
  "已识别缓存": "Recognized Caches",
  "全选可清理项": "Select All Cleanable",
  "缓存来源": "Cache Sources",
  "尚未选择": "Nothing selected",
  "可移入回收区": "Ready for Recovery",
  "未修改时长": "Inactivity Age",
  "开发工具": "Developer Tool",
  "已识别": "Recognized",
  "可移入": "Actionable",
  "关联占用": "Related Space",
  "占用排行": "Top Usage",
  "文件类型": "File Type",
  "数量": "Count",
  "占用": "Size",
  "占比": "Share",
  "移到回收区…": "Move to Recovery…",
  "核对所选…": "Review Selected…",
  "取消": "Cancel",
  "完成": "Done",
  "关闭": "Close",
  "返回": "Back",
  "移除": "Remove",
  "保存并应用": "Save & Apply",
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
  "启用顶部菜单栏常驻图标": "Show Menu Bar Icon",
  "在系统菜单栏实时显示可用空间，并支持一键打开常用页面": "Display live free space in the menu bar with quick jumps to core views",
  "关闭主窗口时驻留菜单栏": "Keep Running in Menu Bar on Close",
  "点击窗口关闭按钮后隐藏主窗口而非退出应用（需先开启菜单栏图标）": "Hide the window instead of quitting when clicking Close (requires menu bar icon)",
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
  "可用空间低于该值时推送系统提醒（5–500）": "Notify when free space drops below this threshold (5–500)",
  "异常增长提醒阈值（GiB）": "Growth Spike Alert (GiB)",
  "较上次快照额外消耗超过该值时提醒（1–200）": "Notify when usage jumps by more than this amount since last snapshot (1–200)",
  "每天": "Daily",
  "每周": "Weekly",
  "尚未运行": "Not yet run",
  "尚未运行（开启后按周期静默记录空间快照）": "Not yet run (records space snapshots automatically when enabled)",
  "隐私与网络": "Privacy & Network",
  "启动时自动检查新版本": "Check for Updates on Launch",
  "关闭后应用完全离线运行，不发起任何网络请求；仍可手动点击检查更新": "Turn off for 100% offline operation; manual checks remain available",
  "权限与本机数据": "Permissions & Local Data",
  "完全磁盘访问权限（macOS）": "Full Disk Access (macOS)",
  "检测权限状态中…": "Checking permissions…",
  "检测中": "Checking",
  "已授权": "Granted",
  "部分受限": "Limited",
  "可读取系统废纸篓与应用容器，获得完整统计结果。": "Can read System Trash and app containers for complete analysis.",
  "目前无法读取系统废纸篓等受保护目录，授权后可显示完整隐形空间与应用占用。": "Protected folders like System Trash are currently restricted. Grant Full Disk Access for full diagnostics.",
  "本地配置与历史数据": "Local Config & History",
  "清理历史账单": "Cleanup History Ledger",
  "DiskKite 回收区": "DiskKite Recovery Zone",
  "关于 DiskKite": "About DiskKite",
  "本机分析 · 无需登录 · 无需 API 密钥": "Local-only · No login · No API keys",
  "所有更改自动保存到 ~/.diskkite/settings.json": "Changes are saved automatically to ~/.diskkite/settings.json",
  "已恢复默认设置": "Settings reset to defaults",
  "配置仅保存在本机，不会上传。只读命令行参数不受界面偏好影响。": "Preferences are stored locally only and never uploaded. CLI flags stay read-only.",
  "体检完全只读，不会自动删除任何文件。点击任意卡片前往对应页面逐项核对。": "Checkup is strictly read-only and never deletes files automatically. Click any card to review.",
  "系统状态完全只读；需要管理员权限的维护命令仅提供核对复制，不会后台提权。": "System status is strictly read-only; admin maintenance commands are copyable for manual verification without background elevation.",
  "按磁盘分配块统计，APFS 副本可能共享空间。": "Measured by allocated disk blocks; APFS clones may share extents.",
  "安全系统维护": "Safe System Maintenance",
  "用户级启动项（~/Library/LaunchAgents）": "User LaunchAgents (~/Library/LaunchAgents)",
  "刷新 Quick Look 缩略图缓存": "Refresh Quick Look Thumbnail Cache",
  "重置访达快速预览与缩略图缓存，解决预览空白或图标错乱（用户级操作，无需管理员密码）": "Reset Finder Quick Look and thumbnail cache to fix blank previews (safe user-level action, no sudo)",
  "刷新系统 DNS 缓存": "Flush System DNS Cache",
  "清理本机 DNS 解析缓存，解决网络解析异常或域名切换延迟（需要终端输入管理员密码）": "Clear local DNS resolver cache to fix stale domain lookups (requires sudo in Terminal)",
  "重置系统字体缓存": "Reset System Font Cache",
  "清理受损字体缓存并在重启后重建，修复应用字体显示异常（需要终端管理员权限）": "Clear corrupted font caches to fix glyph rendering issues (requires sudo in Terminal)",
  "重建主卷 Spotlight 索引": "Rebuild Spotlight Index",
  "当访达搜索结果缺失或索引体积异常膨胀时，可手动触发重建（需要管理员权限）": "Rebuild main volume Spotlight index if search results are missing or bloated (requires sudo in Terminal)",
  "新建自定义清理方案": "Create Custom Preset",
  "勾选常用检查模块，保存后可在「空间体检」顶部一键组合查看。": "Choose categories to group together as a quick preset on Space Checkup.",
  "发现新版本": "Update Available",
  "扫描排除规则": "Scan Exclusion Rules",
  "在访达中显示": "Reveal in Finder",
  "在文件资源管理器中显示": "Reveal in Explorer",
  "在文件管理器中显示": "Reveal in File Manager"
};

const enCheckupTitles = {
  safe: "Developer Caches",
  docker: "Containers & Images",
  aimodels: "AI Models & Agents",
  idecaches: "IDE & Test Tool Caches",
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
  aimodels: "Review AI & Agents",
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
  "Agent 临时缓存 · 可移入回收站": "Agent temp cache · Trashable",
  "Agent 缓存产物 · 可移入回收站": "Agent cache artifacts · Trashable",
  "Agent 应用缓存 · 可移入回收站": "Agent app cache · Trashable",
  "旧版更新备份 · 核对后可移入回收站": "Old update backups · Trashable",
  "更新器缓存 · 可移入回收站": "Updater cache · Trashable",
  "含历史恢复快照（只读保护）": "Recovery snapshots (read-only)",
  "含用户生成的作品（只读保护）": "User-created artwork (read-only)",
  "可重新下载 · 可移入回收站": "Redownloadable · Trashable",
  "当前最新版本（受保护）": "Latest version (protected)",
  "含本地工作树（只读保护）": "Local worktrees (read-only)",
  "含任务产物（只读保护）": "Task artifacts (read-only)",
  "Agent 运行数据（只读保护）": "Agent runtime data (read-only)",
  "本地 VM 环境（只读保护）": "Local VM runtime (read-only)",
  "编辑器与 Agent 扩展（只读保护）": "Editor & agent extensions (read-only)",
  "含对话数据库（只读保护）": "Chat database (read-only)",
  "含对话历史与配置（只读保护）": "Sessions & config (read-only)",
  "含本地技能与配置（只读保护）": "Local skills & config (read-only)",
  "含历史任务（只读保护）": "Task history (read-only)",
  "本地模型目录（只读保护）": "Local model folder (read-only)",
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
  "可重建索引缓存 · 可移入回收站": "Rebuildable index · Trashable",
  "未使用镜像 · 可移除": "Unused image · Removable",
  "悬空镜像 · 可移除": "Dangling image · Removable",
  "已停止 · 可移除": "Stopped · Removable",
  "可回收": "Reclaimable",
  "运行中（受保护）": "Running (protected)",
  "容器引用中（受保护）": "Referenced by container (protected)"
};

const enPlaceholders = {
  portSearch: "Port, process, command, folder, PID or IP",
  paletteInput: "Jump to view, volume, or action… (⌘K)",
  insightSearch: "Filter",
  fileQuery: "Search files",
  query: "Filter by name",
  growthSearch: "Search apps",
  presetNameInput: "Preset name, e.g. Pre-Release Cleanup"
};

const enPatterns = [
  [/^(\d+)\s*天$/, "$1d"],
  [/^(\d+)\s*天未修改$/, "$1d untouched"],
  [/^(GiB|GB)\s*可用$/, "$1 free"],
  [/^已保存设置\s*·\s*(.+)$/, "Settings saved · $1"],
  [/^用于「大文件」和「重复文件」，当前\s*(\d+)\s*条规则$/, "Applies to Large Files & Duplicates · $1 rule(s)"],
  [/^在项目清理.*当前\s*(\d+)\s*条路径$/, "Locked across all cleanup modules · $1 protected path(s)"],
  [/^(.+?)\s*·\s*占用\s*([^·]+)\s*·\s*容量历史\s*(\d+)\s*条\s*·\s*趋势基准\s*(\d+)\s*份$/, "$1 · $2 · $3 history pts · $4 baselines"],
  [/^(.+?)\s*·\s*当前占用\s*(.+)$/, "$1 · Currently $2"],
  [/^体检完成\s*·\s*(.+)$/, "Checkup ready · $1"],
  [/^今天\s+(.+)$/, "Today $1"],
  [/^总容量\s*(.+)$/, "Total $1"],
  [/^共\s*(\d+)\s*项（模型与本地 Agent）\s*·\s*(.+)$/, "$1 items (Models & Agents) · $2"],
  [/^共\s*(\d+)\s*项\s*·\s*(.+)$/, "$1 items · $2"],
  [/^(.+?)\s*·\s*模型$/, "$1 · Model"],
  [/^(.+?)\s*·\s*缓存$/, "$1 · Cache"],
  [/^(.+?)\s*·\s*只读数据$/, "$1 · Read-Only"],
  [/^可核对\s*(\d+)\s*项\s*·\s*(.+)$/, "$1 reviewable · $2"],
  [/^可清理\s*(\d+)\s*项\s*·\s*(.+)$/, "$1 cleanable · $2"],
  [/^已连接\s*(.+?)\s*·\s*共\s*(\d+)\s*项$/, "Connected: $1 · $2 items"],
  [/^正在.+…$/, "Scanning…"],
  [/^当前已是最新版本\s*v([\d.]+)。?$/, "Already up to date (v$1)."],
  [/^发现新版本\s*v([\d.]+).*$/, "Update available: v$1"]
];

function isEn() {
  return typeof appSettings !== "undefined" && appSettings.language === "en";
}

function tr(zh, en) {
  return isEn() ? en : zh;
}

function translateZhToEn(text) {
  if (!text) return text;
  const trimmed = text.trim();
  if (!trimmed || trimmed === "简体中文") return text;
  if (enExactText[trimmed]) return enExactText[trimmed];
  if (enReasonMap[trimmed]) return enReasonMap[trimmed];
  for (const [re, rep] of enPatterns) {
    if (re.test(trimmed)) return trimmed.replace(re, rep);
  }
  return text;
}

function localizeReason(text) {
  if (!isEn() || !text) return text || "";
  return translateZhToEn(text);
}

function localizeCheckupCard(cat) {
  if (!isEn()) return {title: cat.title, subtitle: cat.subtitle, actionLabel: cat.actionLabel};
  const title = enCheckupTitles[cat.key] || cat.title;
  const actionLabel = enCheckupActions[cat.key] || cat.actionLabel;
  let subtitle = cat.subtitle;
  if (cat.count > 0 && !cat.infoOnly) {
    subtitle = cat.count + " reviewable item" + (cat.count === 1 ? "" : "s");
  } else if (cat.key === "safe" && cat.totalBytes > 0) {
    subtitle = "No eligible files older than 7 days";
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
  const input = el.querySelector(":scope > input");
  if (icon) {
    el.replaceChildren(icon, document.createTextNode(text));
  } else if (input) {
    el.replaceChildren(input, document.createTextNode(text));
  } else {
    el.textContent = text;
  }
}

function getElementLabel(el) {
  if (!el) return "";
  return el.textContent.trim();
}

const origTextNodes = new WeakMap();
let i18nObserver = null;
let i18nApplying = false;

function translateTextNode(node, en) {
  if (!node || node.nodeType !== Node.TEXT_NODE) return;
  const parent = node.parentElement;
  if (!parent || parent.tagName === "SCRIPT" || parent.tagName === "STYLE" || parent.tagName === "PRE") return;
  if (parent.closest("#setLang")) return;
  const cur = node.nodeValue;
  if (!cur || !cur.trim()) return;
  if (en) {
    if (!origTextNodes.has(node) && /[\u4e00-\u9fff]/.test(cur)) {
      origTextNodes.set(node, cur);
    }
    const base = origTextNodes.get(node) || cur;
    const translated = translateZhToEn(base);
    if (translated !== cur) node.nodeValue = translated;
  } else if (origTextNodes.has(node)) {
    const zh = origTextNodes.get(node);
    if (cur !== zh) node.nodeValue = zh;
  }
}

function translateSubtree(root, en) {
  if (!root) return;
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  let node;
  while ((node = walker.nextNode())) {
    translateTextNode(node, en);
  }
  if (root.querySelectorAll) {
    for (const opt of root.querySelectorAll("option")) {
      if (!opt.dataset.zh && /[\u4e00-\u9fff]/.test(opt.textContent)) opt.dataset.zh = opt.textContent;
      if (en) {
        const mapped = translateZhToEn(opt.dataset.zh || opt.textContent);
        if (mapped !== opt.textContent) opt.textContent = mapped;
      } else if (opt.dataset.zh && opt.textContent !== opt.dataset.zh) {
        opt.textContent = opt.dataset.zh;
      }
    }
  }
}

function ensureI18nObserver() {
  if (i18nObserver || typeof MutationObserver === "undefined" || !document.body) return;
  i18nObserver = new MutationObserver(records => {
    if (i18nApplying || !isEn()) return;
    i18nApplying = true;
    try {
      for (const rec of records) {
        if (rec.type === "characterData") {
          translateTextNode(rec.target, true);
        } else {
          for (const added of rec.addedNodes) {
            if (added.nodeType === Node.TEXT_NODE) translateTextNode(added, true);
            else if (added.nodeType === Node.ELEMENT_NODE) translateSubtree(added, true);
          }
        }
      }
    } finally {
      i18nApplying = false;
    }
  });
  i18nObserver.observe(document.body, {subtree: true, childList: true, characterData: true});
}

function applyLanguage(lang) {
  const en = lang === "en";
  i18nApplying = true;
  try {
    document.documentElement.lang = en ? "en" : "zh-CN";
    for (const [id, enLabel] of Object.entries(enTextById)) {
      const el = $(id);
      if (!el) continue;
      if (!el.dataset.zh) el.dataset.zh = getElementLabel(el);
      setElementLabel(el, en ? enLabel : el.dataset.zh);
    }
    for (const [id, enPh] of Object.entries(enPlaceholders)) {
      const el = $(id);
      if (!el) continue;
      if (!el.dataset.zhPh) el.dataset.zhPh = el.placeholder || "";
      el.placeholder = en ? enPh : el.dataset.zhPh;
    }
    translateSubtree(document.body, en);
    const headingMap = {
      checkup: en ? "Space Checkup" : "空间体检",
      ports: en ? "Ports" : "端口管理",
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
    if (view === "settings" && $("status")) $("status").textContent = en ? "Preferences" : "本机偏好";
    const insightFilter = $("insightSearch");
    insightFilter.title = en ? "Filter by name, path, or tag" : "按名称、路径或标签筛选";
    insightFilter.setAttribute("aria-label", insightFilter.title);
    if (view === "insights") syncInsightNavigation();
    if (typeof renderPresetChips === "function") renderPresetChips();
  } finally {
    i18nApplying = false;
  }
  ensureI18nObserver();
}
