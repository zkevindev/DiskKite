//go:build darwin

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

func guardPlistPath(home string) string {
	if home == "" {
		return ""
	}
	return filepath.Join(home, "Library", "LaunchAgents", guardLabel+".plist")
}

func guardExecutablePath() string {
	const installed = "/Applications/DiskKite.app/Contents/MacOS/DiskKite"
	if st, err := os.Stat(installed); err == nil && !st.IsDir() {
		return installed
	}
	exe, err := os.Executable()
	if err != nil {
		return installed
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		return resolved
	}
	return exe
}

func renderGuardPlist(exe string, cfg GuardConfig) string {
	intervalSec := 86400
	if cfg.Interval == "weekly" {
		intervalSec = 7 * 86400
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>--guard</string>
		<string>--low-gib</string>
		<string>%d</string>
		<string>--spike-gib</string>
		<string>%d</string>
	</array>
	<key>StartInterval</key>
	<integer>%d</integer>
	<key>RunAtLoad</key>
	<false/>
	<key>ProcessType</key>
	<string>Background</string>
</dict>
</plist>
`, guardLabel, exe, cfg.LowFreeGiB, cfg.SpikeWarnGiB, intervalSec)
}

func syncLaunchAgent(home string, cfg GuardConfig) error {
	plist := guardPlistPath(home)
	uid := strconv.Itoa(os.Getuid())
	if !cfg.Enabled {
		_ = exec.Command("/bin/launchctl", "bootout", "gui/"+uid, plist).Run()
		if err := os.Remove(plist); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	dir := filepath.Dir(plist)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	content := renderGuardPlist(guardExecutablePath(), cfg)
	if err := os.WriteFile(plist, []byte(content), 0600); err != nil {
		return err
	}
	_ = exec.Command("/bin/launchctl", "bootout", "gui/"+uid, plist).Run()
	_ = exec.Command("/bin/launchctl", "bootstrap", "gui/"+uid, plist).Run()
	return nil
}

func sendGuardNotification(ctx context.Context, title, body string) {
	esc := func(s string) string {
		s = strings.ReplaceAll(s, `\`, `\\`)
		s = strings.ReplaceAll(s, `"`, `\"`)
		return s
	}
	script := fmt.Sprintf(`display notification "%s" with title "%s"`, esc(body), esc(title))
	_ = exec.CommandContext(ctx, "/usr/bin/osascript", "-e", script).Run()
}
