package main

type Volume struct {
	Total     int64 `json:"total"`
	Available int64 `json:"available"`
	Data      int64 `json:"data"`
}

type Location struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type Directory struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Bytes      int64  `json:"bytes"`
	Folder     bool   `json:"folder"`
	ModifiedAt int64  `json:"modifiedAt"`
	Category   string `json:"category,omitempty"`
	Advice     Advice `json:"advice"`
}

type Breakdown struct {
	FileTypes      []FileType  `json:"fileTypes,omitempty"`
	DirectoryBytes int64       `json:"directoryBytes,omitempty"`
	ReadOnly       bool        `json:"readOnly"`
	App            *AppUsage   `json:"app,omitempty"`
	Items          []Directory `json:"items"`
	Bytes          int64       `json:"bytes"`
	Warnings       int         `json:"warnings"`
}

// A row may contain private data as well as removable files. Only individual
// regular files get tickets. The row itself can never be a trash target.
type Advice struct {
	State  string `json:"state"`
	Reason string `json:"reason"`
	ID     string `json:"id,omitempty"`
	Count  int    `json:"count,omitempty"`
	Bytes  int64  `json:"bytes,omitempty"`
}

type AppUsage struct {
	BundleID   string `json:"bundleID"`
	LastUsedAt int64  `json:"lastUsedAt"`
	Binary     int64  `json:"binary"`
	Data       int64  `json:"data"`
	Shared     int64  `json:"shared"`
	Cache      int64  `json:"cache"`
}

type Report struct {
	ReadOnly      bool   `json:"readOnly"`
	Volume        Volume `json:"volume"`
	Items         []Item `json:"items"`
	Skipped       int    `json:"skipped"`
	ScannedAt     int64  `json:"scannedAt"`
	LastCleanedAt int64  `json:"lastCleanedAt"`
}

type Item struct {
	ID         string `json:"id,omitempty"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	Impact     string `json:"impact"`
	Bytes      int64  `json:"bytes"`
	Count      int    `json:"count"`
	Blocked    string `json:"blocked"`
	ModifiedAt int64  `json:"modifiedAt"`
}

type Outcome struct {
	Name       string `json:"name"`
	Detail     string `json:"detail"`
	Incomplete bool   `json:"incomplete"`
}
