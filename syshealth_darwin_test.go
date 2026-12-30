//go:build darwin

package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestParseDarwinDiskUtilJSON(t *testing.T) {
	rootJSON := []byte(`{
		"DeviceIdentifier": "disk3s1s1",
		"ParentWholeDisk": "disk3",
		"BusProtocol": "Apple Fabric",
		"SolidState": true,
		"SMARTStatus": "Verified",
		"APFSPhysicalStores": [{"APFSPhysicalStore": "disk0s2"}]
	}`)
	physJSON := []byte(`{
		"DeviceIdentifier": "disk0",
		"MediaName": "APPLE SSD AP0512Z",
		"BusProtocol": "Apple Fabric",
		"SolidState": true,
		"SMARTStatus": "Verified",
		"SMARTDeviceSpecificKeysMayVaryNotGuaranteed": {
			"PERCENTAGE_USED": 2,
			"AVAILABLE_SPARE": 100,
			"DATA_UNITS_WRITTEN_0": 141874161,
			"DATA_UNITS_READ_0": 306381150,
			"POWER_ON_HOURS_0": 2348,
			"TEMPERATURE": 309,
			"MEDIA_ERRORS_0": 0
		}
	}`)
	h := parseDarwinDiskUtilJSON(rootJSON, physJSON)
	if !h.Available || h.Model != "APPLE SSD AP0512Z" || h.SmartStatus != "Verified" || h.WearPercent != 2 || h.TemperatureC != 36 || h.PowerOnHours != 2348 {
		t.Fatalf("unexpected DiskHealth: %+v", h)
	}
	if h.DataWrittenTB < 72 || h.DataWrittenTB > 73 {
		t.Fatalf("unexpected DataWrittenTB: %v", h.DataWrittenTB)
	}
}

func TestInspectLaunchAgentTargetFlagsOrphans(t *testing.T) {
	home := t.TempDir()
	missing := LaunchAgentInfo{Label: "com.example.gone", Program: filepath.Join(home, "missing-helper")}
	inspectLaunchAgentTarget(context.Background(), home, &missing, false)
	if !missing.TargetMissing || missing.AppInTrash {
		t.Fatalf("expected TargetMissing: %+v", missing)
	}

	trashed := LaunchAgentInfo{Label: "com.example.trash", Program: filepath.Join(home, ".Trash", "Old.app", "Contents", "MacOS", "Old")}
	inspectLaunchAgentTarget(context.Background(), home, &trashed, false)
	if !trashed.AppInTrash || trashed.TargetMissing {
		t.Fatalf("expected AppInTrash: %+v", trashed)
	}

	existingPath := filepath.Join(home, "ok-helper")
	if err := os.WriteFile(existingPath, []byte("#!/bin/sh\n"), 0700); err != nil {
		t.Fatal(err)
	}
	okAgent := LaunchAgentInfo{Label: "com.example.ok", Program: existingPath}
	inspectLaunchAgentTarget(context.Background(), home, &okAgent, false)
	if okAgent.TargetMissing || okAgent.AppInTrash {
		t.Fatalf("existing helper should not be flagged: %+v", okAgent)
	}
}
