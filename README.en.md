<p align="center">
  <img src="docs/images/diskkite.png" width="96" height="96" alt="DiskKite">
</p>

<h1 align="center">DiskKite</h1>

<p align="center"><strong>See where your disk space went, and decide what is worth keeping.</strong></p>

<p align="center">
  macOS · Windows · Linux &nbsp;|&nbsp; 100% Local · No Login · No API Keys
</p>

<p align="center">
  <a href="README.md">简体中文</a> ·
  <a href="#download--install">Download</a> ·
  <a href="#features">Features</a> ·
  <a href="#screenshots">Screenshots</a> ·
  <a href="#safety-model">Safety Model</a> ·
  <a href="#cli">CLI</a> ·
  <a href="docs/cli.md">CLI Docs</a> ·
  <a href="https://github.com/zkevindev/DiskKite/releases">Releases</a>
</p>

DiskKite helps you track down storage growth, review cleanup candidates and recover files. Start with a **Checkup** or explore a folder, app or disk. Scans run locally. **Nothing is selected or deleted automatically.**

![DiskKite native Checkup showing suggested items, items to review and items to keep](docs/images/native-en.jpg)

## Download & Install

**Native desktop app from source** · The default build on `main` uses [MyGo](https://github.com/egoist/mygo) native controls. With Go 1.27.3 or newer installed, run the following commands.

```sh
git clone https://github.com/zkevindev/DiskKite.git
cd DiskKite
go run .
```

Choose English under **偏好设置 → 外观与扫描 → English**. Some diagnostic messages and confirmation dialogs still use Chinese. On macOS, `./packaging/preview.sh` creates a separate app in `build/`. It shares settings and recovery storage with the installed version. See the [build guide](docs/development.md) for platform requirements and the optional `classic` build.

**Packaged release** · The [v1.28.0 downloads](https://github.com/zkevindev/DiskKite/releases/tag/v1.28.0) below use the classic WebView interface. They run without a Go toolchain. On macOS you can also install via Homebrew.

```sh
# macOS (Homebrew Cask)
brew tap zkevindev/diskkite https://github.com/zkevindev/DiskKite
brew install --cask zkevindev/diskkite/diskkite
```

| Platform | Intel / AMD 64-bit | ARM 64-bit | How to launch |
| --- | --- | --- | --- |
| **macOS 15+** | [Intel Mac][mac-x64] | [Apple Silicon][mac-arm] | Drag `DiskKite.app` into Applications and open |
| **Windows** | [x64][win-x64] | [ARM64][win-arm] | Run `DiskKite.exe` (WebView2 required); CLI uses `DiskKite-cli.exe` |
| **Linux** | [x86_64][linux-x64] | [aarch64][linux-arm] | Run `./DiskKite` (GTK 3 + WebKitGTK 4.1 or 4.0) |

> macOS builds are ad-hoc signed (not notarized) and Windows binaries are unsigned. Verify downloads with [SHA256SUMS.txt][checksums]; in-app updates also verify SHA-256 checksums automatically.

---

## Features

### Find out what grew

- **Checkup** groups findings into **Suggested**, **Review** and **Keep**. Inspect the reason and path, export a Markdown or JSON report, or save a set of scans as a preset.
- **Space analyzer** compares directories, applications and volumes. Switch between the space map and the file type chart to identify the largest files. On macOS, supported locations let you review candidate files, then select specific files again before moving them to Trash. Custom folders and Windows or Linux analyzer results are read-only.
- **History** shows the cleanup ledger, free space readings and folder snapshots. Compare two snapshots to pinpoint growth or use **Deep analysis** to track a project or app against a baseline.

### Clean up without losing your place

- Search large files and exact duplicates. Choose which copy to keep. Review restore conflicts in **Recovery** and filter by batch or by files stored for at least 30 days.
- Review stale build outputs, Git worktrees, container images, toolchains, IDE caches, downloads, browser and messaging data. Inspect local models and agent caches separately from protected conversation data.
- On macOS, review app removal, Xcode storage and synced iCloud copies. Optional daily or weekly space alerts record usage without cleaning files.

### Inspect local services

**Ports** groups IPv4 and IPv6 bindings by process, protocol and port. Search by port, PID, address, command or working directory. Check start time and uptime before requesting termination. This affects all ports owned by the process. Protected processes remain read-only.

Use **⌘K** to jump to a tool, **⌘,** for preferences and **⌘R** to rescan. Use Ctrl on Windows and Linux. On macOS, hover over a supported file and press Space for Quick Look.

## Screenshots

Native views with sample data, shown in Chinese. Click an image to enlarge it.

| Space map | File types |
| --- | --- |
| ![Directory sizes](docs/images/native-map.png) | ![File type breakdown](docs/images/native-types.png) |
| **Listening ports** | **Preferences** |
| ![Port owners and uptime](docs/images/native-ports.png) | ![Theme, units and scan thresholds](docs/images/native-settings.png) |

## Safety Model

| Destination | Entry Points | Recovery & Protection |
| --- | --- | --- |
| **DiskKite Recovery Zone** | Large Files, Safe Cleanup, Duplicates | Batch or per-file restore inside the app across restarts |
| **System Trash / Recycle Bin** | AI & Agents, IDE & Browsers, Toolchains, App Caches, Installers, Archives, Projects, Xcode, Leftovers, macOS App Uninstall & Space Analysis | Restore from OS Trash before emptying; protected paths, chat histories & active versions stay locked |
| **Local-Block Release** | Copy-on-write deduplication on APFS or supported Linux filesystems, iCloud Local Eviction (macOS) | Keeps all paths or cloud files intact; frees duplicate/local blocks only |
| **Direct Execution** (no Trash) | Git Worktrees, Containers & Images, macOS Tool Caches direct delete | Cannot be restored from Trash; Git preserves branches without `--force`; running containers & volumes are protected |

- Files moved to the Recovery Zone or OS Trash still occupy space until you empty the OS Trash.
- Add critical folders to **Preferences → Protection** to lock them across cleanup views.

---

## CLI

Inspection commands are **read-only**, outputting JSON by default or aligned terminal tables with `--pretty`:

```sh
# Parallel Space Checkup summary
DiskKite --checkup --pretty

# Inspect local AI models & agents / listening ports
DiskKite --ai-models --pretty
DiskKite --ports --pretty

# Exit with code 2 if free space on the main volume is below 20 GiB
DiskKite --warn-below-gib 20 --pretty
```

> On macOS, invoke `/Applications/DiskKite.app/Contents/MacOS/DiskKite`; on Windows, use `DiskKite-cli.exe`. See [docs/cli.md](docs/cli.md) for the full command reference.

---

## Privacy & Local Data

Scans, file comparisons and port inspection run locally without telemetry. Disable startup update checks in **Preferences → Data & updates**. Checking releases and downloading verified updates require GitHub access.

Settings, reports, the cleanup ledger and recovery metadata can contain private paths. Review exported reports before sharing. Local data and recovery storage use `~/.diskkite/` and `~/.diskkite-recovery/`.

## Docs & Feedback

- [User Guide (Chinese)](docs/guide.md) — Scope, rules, recovery workflows, and FAQ
- [CLI Reference (Chinese)](docs/cli.md) — Read-only flags and JSON report schema
- [Build from Source (Chinese)](docs/development.md) — Go / MyGo setup, tests, and release packaging
- [Issues & Feedback](https://github.com/zkevindev/DiskKite/issues) — Report bugs or suggest features

[mac-arm]: https://github.com/zkevindev/DiskKite/releases/download/v1.28.0/DiskKite-1.28.0-macos-arm64.zip
[mac-x64]: https://github.com/zkevindev/DiskKite/releases/download/v1.28.0/DiskKite-1.28.0-macos-amd64.zip
[win-arm]: https://github.com/zkevindev/DiskKite/releases/download/v1.28.0/DiskKite-1.28.0-windows-arm64.zip
[win-x64]: https://github.com/zkevindev/DiskKite/releases/download/v1.28.0/DiskKite-1.28.0-windows-amd64.zip
[linux-arm]: https://github.com/zkevindev/DiskKite/releases/download/v1.28.0/DiskKite-1.28.0-linux-arm64.tar.gz
[linux-x64]: https://github.com/zkevindev/DiskKite/releases/download/v1.28.0/DiskKite-1.28.0-linux-amd64.tar.gz
[checksums]: https://github.com/zkevindev/DiskKite/releases/download/v1.28.0/SHA256SUMS.txt
