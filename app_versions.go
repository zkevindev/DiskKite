package main

// The CLI only exports advice. Only the native review can mint action IDs.
type AppVersion struct {
	AdHoc         bool   `json:"adHoc,omitempty"`
	ID            string `json:"id,omitempty"`
	Name          string `json:"name"`
	Path          string `json:"path"`
	Source        string `json:"source"`
	BundleID      string `json:"bundleID,omitempty"`
	Version       string `json:"version,omitempty"`
	Build         string `json:"build,omitempty"`
	Team          string `json:"team,omitempty"`
	Fingerprint   string `json:"fingerprint,omitempty"`
	Channel       string `json:"channel,omitempty"`
	Running       bool   `json:"running"`
	LastUsedAt    int64  `json:"lastUsedAt,omitempty"`
	ModifiedAt    int64  `json:"modifiedAt"`
	Bytes         int64  `json:"bytes"`
	Level         string `json:"level"`
	Reason        string `json:"reason"`
	Keeper        string `json:"keeper,omitempty"`
	KeeperVersion string `json:"keeperVersion,omitempty"`
	Eligible      bool   `json:"eligible"`
}

type AppVersionReport struct {
	Skipped       []string     `json:"skipped,omitempty"`
	ReadOnly      bool         `json:"readOnly"`
	Scanned       int          `json:"scanned"`
	Warnings      int          `json:"warnings"`
	Items         []AppVersion `json:"items"`
	EligibleBytes int64        `json:"eligibleBytes"`
}
