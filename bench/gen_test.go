package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestNewMixedStubUsesUnqualifiedServiceName(t *testing.T) {
	stub := newMixedStub("GetProduct", nil, nil)

	if stub.Service != "EcommerceService" {
		t.Fatalf("service = %q, want %q", stub.Service, "EcommerceService")
	}
}

func TestGenerateDatasetWritesUniqueGlobMatchers(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "stubs")

	if err := generateDataset(2, base, filepath.Join(dir, "names.csv")); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(base + "-glob.json")
	if err != nil {
		t.Fatal(err)
	}

	var stubs []stub
	if err := json.Unmarshal(data, &stubs); err != nil {
		t.Fatal(err)
	}
	if len(stubs) != 2 {
		t.Fatalf("got %d glob stubs, want 2", len(stubs))
	}
	for i, want := range []string{"user-00000[0]", "user-00000[1]"} {
		if got := stubs[i].Input.Glob["name"]; got != want {
			t.Errorf("glob pattern %d = %q, want %q", i, got, want)
		}
	}
}
