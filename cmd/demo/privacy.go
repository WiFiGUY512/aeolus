package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"time"
)

// The sample release is the one used in the quick start. A release build
// can supply another tag with -ldflags "-X main.demoVersion=v...".
var demoVersion = "v0.428.0"

// demoDetails replaces host-dependent fields before a response is named.
// Decode the object so a Windows path, including any escaped characters,
// is treated exactly like a Unix path. Leave other fields byte-accurate.
func demoDetails(path string, body []byte) ([]byte, error) {
	if path != "/v1/backups" && path != "/v1/system/health" {
		return body, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
		return nil, fmt.Errorf("%s: expected an object for demo settings", path)
	}
	if path == "/v1/backups" {
		fields["dir"] = json.RawMessage(`"/var/lib/aeolus/backups"`)
	} else {
		// Use a sample manager, even when the recorder runs on a Linux host
		// that reports memory, disk capacity and load as well as processors.
		fields["host"] = json.RawMessage(`{"cpus":4}`)
		fields["process"] = json.RawMessage(`{"goroutines":24,"heap":33554432}`)
		fields["slow"] = json.RawMessage(`{"after_ms":1000,"last_hour":0,"recent":[]}`)
		fields["databases"] = json.RawMessage("[]")
		fields["started"], _ = json.Marshal(time.Now().UTC().Add(-72 * time.Hour))
		fields["uptime"] = json.RawMessage("259200")
	}
	return json.Marshal(fields)
}

// Stop the whole build on a new source of local paths, including paths in
// nested JSON, strings in logs, object keys or the index itself.
var buildPath = regexp.MustCompile(`(?i)(?:(?:^|[^a-z0-9])[a-z]:[\\/]|[\\/]+(?:users|home|tmp|appdata|private[\\/]var[\\/]folders)[\\/]+|#!sandbox|aeolus-demo-[0-9])`)

func checkRecording(body []byte) error {
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		return err
	}
	var private func(any) bool
	private = func(x any) bool {
		switch y := x.(type) {
		case string:
			return buildPath.MatchString(y)
		case map[string]any:
			for k, v := range y {
				if private(k) || private(v) {
					return true
				}
			}
		case []any:
			for _, v := range y {
				if private(v) {
					return true
				}
			}
		}
		return false
	}
	if private(v) {
		return fmt.Errorf("local path in demo data")
	}
	return nil
}
