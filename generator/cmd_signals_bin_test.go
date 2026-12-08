package main

import (
	"path/filepath"
	"testing"
)

func TestSightmapBinMakesRelativePathsAbsolute(t *testing.T) {
	t.Setenv("SIGHTMAP_BIN", "")
	got, err := sightmapBin(".tools/sightmap")
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(got) || filepath.Base(got) != "sightmap" {
		t.Fatalf("want an absolute path to sightmap, got %q", got)
	}
	t.Setenv("SIGHTMAP_BIN", "bin/sm")
	if got, _ = sightmapBin(""); !filepath.IsAbs(got) {
		t.Fatalf("$SIGHTMAP_BIN should be made absolute too, got %q", got)
	}
	if got, _ = sightmapBin("sightmap"); got != "sightmap" {
		t.Fatalf("a bare name is left for PATH lookup, got %q", got)
	}
	if got, _ = sightmapBin("/usr/bin/sm"); got != "/usr/bin/sm" {
		t.Fatalf("an absolute path is kept, got %q", got)
	}
}
