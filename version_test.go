package main

import (
	"encoding/json"
	"os"
	"testing"
)

// wails.json cannot read Go constants, so this keeps it in step by hand:
// change Version in version.go, then make wails.json match.
func TestWailsJSONVersion(t *testing.T) {
	b, err := os.ReadFile("wails.json")
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Info struct {
			ProductVersion string `json:"productVersion"`
			Comments       string `json:"comments"`
		} `json:"info"`
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Info.ProductVersion != Version {
		t.Errorf("wails.json info.productVersion = %q, version.go Version = %q", cfg.Info.ProductVersion, Version)
	}
	if cfg.Info.Comments != VersionLabel() {
		t.Errorf("wails.json info.comments = %q, want %q", cfg.Info.Comments, VersionLabel())
	}
}
