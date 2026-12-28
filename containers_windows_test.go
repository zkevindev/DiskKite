//go:build windows

package main

import "testing"

func TestWindowsAllowedDockerPipes(t *testing.T) {
	if !isAllowedWindowsPipe(`\\.\pipe\docker_engine`) {
		t.Fatal("expected docker_engine pipe allowed")
	}
	if isAllowedWindowsPipe(`\\.\pipe\untrusted_pipe`) {
		t.Fatal("unexpectedly allowed untrusted pipe")
	}
	if err := dockerSocketRequest(t.Context(), `\\.\pipe\untrusted_pipe`, "GET", "system/df", nil); err == nil {
		t.Fatal("expected rejection for untrusted pipe")
	}
}
