package main

import "github.com/zkevindev/DiskKite/internal/scan"

const exclusionName = "exclusions.json"

func (d *Disk) Exclusions() ([]string, error) {
	root, err := localDir(d.home, false)
	if err != nil || root == nil {
		return []string{}, err
	}
	defer root.Close()
	rules, err := readList[string](root, exclusionName)
	if err != nil {
		return nil, err
	}
	return scan.CompileExclusions(rules)
}

func (d *Disk) SaveExclusions(lines []string) ([]string, error) {
	rules, err := scan.CompileExclusions(lines)
	if err != nil {
		return nil, err
	}
	d.files.mu.Lock()
	defer d.files.mu.Unlock()
	root, err := localDir(d.home, true)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if _, err := readList[string](root, exclusionName); err != nil {
		return nil, err
	}
	if err := writeList(root, exclusionName, []string(rules)); err != nil {
		return nil, err
	}
	d.files.copies = nil
	d.files.tickets = nil
	return rules, nil
}
