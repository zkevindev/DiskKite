package main

import "testing"

func TestPortLsof(t *testing.T) {
	data := []byte("p108\x00cworker name\x00\nf8\x00tIPv6\x00n*:9090\x00\nf9\x00tIPv4\x00n127.0.0.1:9990->127.0.0.1:8123\x00\nf11\x00tIPv4\x00n*:*\x00\np109\x00cother\x00\nf4\x00tIPv4\x00n*:9011\x00\n")
	rows := parseLsof(data, "UDP")
	if len(rows) != 2 || rows[0].endpoint() != "UDP [::]:9090" || rows[0].Process != "worker name" || rows[1].endpoint() != "UDP 0.0.0.0:9011" || rows[1].PID != 109 {
		t.Fatal(rows)
	}
}

func TestPortDarwinContextParsers(t *testing.T) {
	cwds := parseLsofCWD([]byte("p108\x00fcwd\x00n/Users/dev/app\x00\np209\x00fcwd\x00n/tmp/demo\x00\n"))
	if cwds[108] != "/Users/dev/app" || cwds[209] != "/tmp/demo" {
		t.Fatal(cwds)
	}
	args := parsePSArgs([]byte("  108 /opt/homebrew/bin/node vite --port 5173\n209 python3 -m http.server 8000\n"))
	if args[108] != "/opt/homebrew/bin/node vite --port 5173" || args[209] != "python3 -m http.server 8000" {
		t.Fatal(args)
	}
}
