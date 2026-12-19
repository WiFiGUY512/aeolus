package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalPaths(t *testing.T) {
	for _, dir := range []string{`D:\Users\example\AppData\Local\Temp\aeolus-demo-123\backups`, "/home/example/work/backups", "/tmp/aeolus-demo-987/backups", "/private/var/folders/example/output"} {
		original, _ := json.Marshal(map[string]any{"dir": dir, "keep": 7})
		if checkRecording(original) == nil {
			t.Error("accepted a build path")
		}
		safe, err := demoDetails("/v1/backups", original)
		if err != nil || checkRecording(safe) != nil || !strings.Contains(string(safe), "/var/lib/aeolus/backups") || !strings.Contains(string(safe), `"keep":7`) {
			t.Error("backup settings were not safely recorded")
		}
	}
	for _, bad := range []string{`{"a":[{"log":"error in C:\u005cUsers\u005cexample"}]}`, `{"path":"\\\\server\\Users\\name\\folder"}`, `{"\/Users\/someone\/data":1}`} {
		if checkRecording([]byte(bad)) == nil {
			t.Error("accepted an escaped build path")
		}
	}
}

// This runs in the public tree too, without the private publisher's rules.
func TestPublicRecording(t *testing.T) {
	dir, _ := demo(t)
	idx := readIndex(t, dir)
	for _, p := range []string{"/v1/whoami", "/v1/system/update", "/v1/system/health"} {
		if !strings.Contains(answerOf(t, dir, idx, p, nil), demoVersion) {
			t.Errorf("%s lacks release label", p)
		}
	}
	if !strings.Contains(answerOf(t, dir, idx, "/v1/backups", nil), "/var/lib/aeolus/backups") {
		t.Error("expected demo backup directory")
	}
	if !strings.Contains(answerOf(t, dir, idx, "/v1/system/health", nil), `"host":{"cpus":4}`) {
		t.Error("expected synthetic health")
	}
	names, err := filepath.Glob(filepath.Join(dir, "demo-data", "*.json"))
	if err != nil || len(names) < 10 {
		t.Fatal("recording missing")
	}
	for _, name := range names {
		b, err := os.ReadFile(name)
		if err != nil || checkRecording(b) != nil {
			t.Errorf("invalid public file %s", filepath.Base(name))
		}
	}
}
