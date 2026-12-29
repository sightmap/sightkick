package gen

import (
	"os"
	"path/filepath"
	"testing"
)

// TestAliasedSignalToolsAreDropped: a signal tool reached through a YAML alias
// is the signals package's, like any other, and never decoded as a layer tool.
func TestAliasedSignalToolsAreDropped(t *testing.T) {
	dir := t.TempDir()
	src := "x: &st {name: s, signal: S, description: d, params: {a: {required: true}}}\n" +
		"tools:\n  - *st\n  - name: t\n    steps: [{click: {query: A}}]\n"
	if err := os.WriteFile(filepath.Join(dir, "a.yaml"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	m, diags, err := LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range diags {
		if d.Code == "manifest.parse-error" {
			t.Fatalf("aliased signal tool reached the layer's decoder: %+v", d)
		}
	}
	if len(m.Tools) != 1 || m.Tools[0].Name != "t" {
		t.Fatalf("layer tools: %+v", m.Tools)
	}
}
