//go:build !darwin

package main

import (
	"context"
	"errors"
)

func guardPlistPath(string) string { return "" }

func syncLaunchAgent(string, GuardConfig) error {
	return errors.New("LaunchAgent 定时守护仅在 macOS 上可用")
}

func sendGuardNotification(context.Context, string, string) {}
