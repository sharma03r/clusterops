package main

import (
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
		{"valid file", []string{valid}, 0, table, ""},
		{"missing argument", nil, 2, "", "usage: clusterops <csv-file>"},
		{"extra argument", []string{valid, invalid}, 2, "", "usage: clusterops <csv-file>"},
		{"missing file", []string{missing}, 1, "", missing},
		{"invalid endpoint", []string{invalid}, 1, "", "record 4"},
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
