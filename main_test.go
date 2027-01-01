package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	dir := t.TempDir()
	valid := filepath.Join(dir, "valid.csv")
	invalid := filepath.Join(dir, "invalid.csv")
	missing := filepath.Join(dir, "missing.csv")
	const input = "host,port,description\napi,443,\"API, prod\"\ndb,5432,\"primary\neast\"\n"
	if err := os.WriteFile(valid, []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(invalid, []byte(input+"cache,0,Cache\n"), 0600); err != nil {
		t.Fatal(err)
	}

	const table = "HOST  PORT  DESCRIPTION\n" +
		"api   443   API, prod\n" +
		"db    5432  primary\\neast\n" +
		"\nTotal endpoints: 2\n"
	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantOutput string
		wantErr    string
	}{
		// Preserve the original offline listing without resolving the fixture hosts.
		{"valid file", []string{"--list", valid}, 0, table, ""},
		{"missing argument", nil, 2, "", "usage: clusterops <csv-file>"},
		{"extra argument", []string{valid, invalid}, 2, "", "usage: clusterops <csv-file>"},
		{"missing file", []string{missing}, 1, "", missing},
		{"invalid endpoint", []string{invalid}, 1, "", "record 4"},
		{"empty path", []string{""}, 2, "", "usage:"},
		{"help", []string{"--help"}, 0, "", "default 5s"},
		{"unknown option", []string{"--unknown", valid}, 2, "", "flag provided but not defined"},
		{"invalid duration", []string{"--timeout=invalid", valid}, 2, "", "invalid value"},
		{"zero timeout", []string{"--timeout=0", valid}, 2, "", "must be positive"},
		{"negative timeout", []string{"--timeout=-1s", valid}, 2, "", "must be positive"},
		{"conflicting flags", []string{"--list", "--reverse-dns", valid}, 2, "", "cannot be combined"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr strings.Builder
			code := run(tc.args, &stdout, &stderr)
			if code != tc.wantCode {
				t.Errorf("exit code = %d, want %d", code, tc.wantCode)
			}
			if got := stdout.String(); got != tc.wantOutput {
				t.Errorf("stdout = %q, want %q", got, tc.wantOutput)
			}
			if tc.wantErr == "" && stderr.Len() != 0 {
				t.Errorf("unexpected stderr: %q", stderr.String())
			} else if !strings.Contains(stderr.String(), tc.wantErr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), tc.wantErr)
			}
		})
	}
}

func TestRunConnectivity(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	path := filepath.Join(t.TempDir(), "endpoints.csv")
	input := fmt.Sprintf("host,port,description\n127.0.0.1,%d,\"local, test\"\n", port)
	if err := os.WriteFile(path, []byte(input), 0600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr strings.Builder
	code := run([]string{"--timeout", "2s", path}, &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
	for _, want := range []string{"127.0.0.1", fmt.Sprint(port), "CONNECTED", "local, test",
		"Total endpoints: 1  PASS: 1  DEGRADED: 0  FAIL: 0"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("report missing %q: %s", want, stdout.String())
		}
	}
}
