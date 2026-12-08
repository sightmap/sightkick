package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
)

// sightmapBin names the sightmap binary a signals command runs: the flag, else $SIGHTMAP_BIN, else
// `sightmap` on PATH. A path given with a directory in it (`.tools/sightmap`) is made absolute here,
// against the caller's directory, because the driver runs the binary from the app's directory,
// where a relative path would name something else.
func sightmapBin(flagValue string) (string, error) {
	sm := flagValue
	if sm == "" {
		sm = os.Getenv("SIGHTMAP_BIN")
	}
	if sm == "" {
		p, err := exec.LookPath("sightmap")
		if err != nil {
			return "", errors.New("the sightmap CLI is required: put it on PATH, or pass --sightmap BIN or set SIGHTMAP_BIN")
		}
		return p, nil
	}
	if filepath.Base(sm) != sm {
		return filepath.Abs(sm)
	}
	return sm, nil
}
