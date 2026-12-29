package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/zkevindev/DiskKite/internal/scan"
)

const ledgerName = "ledger.jsonl"

var ledgerMu sync.Mutex

type LedgerEntry struct {
	Timestamp int64  `json:"timestamp"`
	Module    string `json:"module"`
	Action    string `json:"action"` // "recovery", "trash", "clone", "evict", "docker", "git", "cache"
	Count     int    `json:"count"`
	Bytes     int64  `json:"bytes"`
	Summary   string `json:"summary"`
}

type LedgerReport struct {
	ReadOnly   bool          `json:"readOnly"`
	TotalBytes int64         `json:"totalBytes"`
	TotalCount int           `json:"totalCount"`
	Runs       int           `json:"runs"`
	Entries    []LedgerEntry `json:"entries"`
}

func appendLedgerFile(home string, entry LedgerEntry) error {
	ledgerMu.Lock()
	defer ledgerMu.Unlock()
	if entry.Timestamp == 0 {
		entry.Timestamp = time.Now().UnixMilli()
	}
	root, err := localDir(home, true)
	if err != nil {
		return err
	}
	defer root.Close()
	if st, err := root.Lstat(ledgerName); err == nil {
		if !st.Mode().IsRegular() || scan.CheckPath(filepath.Join(root.Name(), ledgerName)) != nil {
			return errors.New("清理账单文件异常")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	line, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	f, err := root.OpenFile(ledgerName, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	_, wErr := f.Write(line)
	cErr := f.Close()
	if wErr != nil {
		return wErr
	}
	return cErr
}

func readLedgerFile(home string) (LedgerReport, error) {
	ledgerMu.Lock()
	defer ledgerMu.Unlock()
	report := LedgerReport{ReadOnly: true, Entries: []LedgerEntry{}}
	root, err := localDir(home, false)
	if err != nil || root == nil {
		return report, err
	}
	defer root.Close()
	st, err := root.Lstat(ledgerName)
	if os.IsNotExist(err) {
		return report, nil
	}
	if err != nil || !st.Mode().IsRegular() || st.Size() > 8<<20 || scan.CheckPath(filepath.Join(root.Name(), ledgerName)) != nil {
		return report, errors.New("本地清理账单异常，已保留原文件")
	}
	f, err := root.Open(ledgerName)
	if err != nil {
		return report, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 16<<10), 256<<10)
	var all []LedgerEntry
	for sc.Scan() {
		var e LedgerEntry
		if json.Unmarshal(sc.Bytes(), &e) == nil && e.Timestamp > 0 {
			all = append(all, e)
			report.TotalBytes += e.Bytes
			report.TotalCount += e.Count
			report.Runs++
		}
	}
	// Return newest first, capped at 200 entries for UI readability.
	for i, j := 0, len(all)-1; i < j; i, j = i+1, j-1 {
		all[i], all[j] = all[j], all[i]
	}
	if len(all) > 200 {
		all = all[:200]
	}
	report.Entries = all
	return report, nil
}

func (d *Disk) recordLedger(module, action string, count int, bytes int64, summary string) {
	if d == nil || d.home == "" || (count <= 0 && bytes <= 0) {
		return
	}
	_ = appendLedgerFile(d.home, LedgerEntry{
		Timestamp: time.Now().UnixMilli(),
		Module:    module,
		Action:    action,
		Count:     count,
		Bytes:     bytes,
		Summary:   summary,
	})
}

func (d *Disk) CleanupLedger() (LedgerReport, error) {
	return readLedgerFile(d.home)
}

func (d *Disk) ClearLedger(ctx context.Context) (bool, error) {
	parent := confirmationWindow(ctx)
	if parent == nil {
		return false, errors.New("请通过应用窗口确认")
	}
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: parent, Title: "DiskKite", Type: mygo.MessageWarning,
		Message: "清空本地清理历史账单？",
		Detail:  "仅删除本机保存的 ~/.diskkite/ledger.jsonl 统计记录，不影响任何文件或回收区。",
		Buttons: []string{"取消", "清空账单"}, DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
	})
	if err != nil || answer.Button != 1 {
		return false, err
	}
	ledgerMu.Lock()
	defer ledgerMu.Unlock()
	root, err := localDir(d.home, false)
	if err != nil || root == nil {
		return true, err
	}
	defer root.Close()
	if err := root.Remove(ledgerName); err != nil && !os.IsNotExist(err) {
		return false, err
	}
	return true, nil
}
