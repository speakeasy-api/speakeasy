package cmd

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFormatAndCopySpecPreservesNeighbor(t *testing.T) {
	inputDir := t.TempDir()
	source := filepath.Join(inputDir, "schema.json")
	neighbor := filepath.Join(inputDir, "schema.formatted.yaml")
	destination := filepath.Join(t.TempDir(), "old.openapi.yaml")
	const original = "# existing file\n"

	if err := os.WriteFile(source, []byte(`{"openapi":"3.0.3","info":{"title":"Example","version":"1.0.0"},"paths":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(neighbor, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := formatAndCopySpec(context.Background(), source, destination); err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(neighbor)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != original {
		t.Errorf("neighbor changed to %q, want %q", content, original)
	}
	content, err = os.ReadFile(destination)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(content), "openapi: 3.0.3") {
		t.Errorf("destination does not contain formatted YAML: %q", content)
	}
}
