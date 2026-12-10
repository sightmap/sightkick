package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"

	"sightkick/generator/internal/signals"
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

// sessionFor picks what drives the app: `sightmap browser` for a web environment (against base, else
// the corpus's home URL) or `sightmap device` for an iOS one (against the app the device session
// runs). It returns a factory, because a check's sampler reads on a connection of its own, and the
// base URL the runner reports.
func sessionFor(l *signals.Loaded, platform, sm, corpus, base string) (func() signals.Backend, string, error) {
	dir := filepath.Dir(l.SkDir)
	if platform == signals.PlatformIOS {
		if base != "" {
			return nil, "", errors.New("--url names a web origin: an iOS run drives the app the device session started, and its server is the app's own launch configuration")
		}
		mk := func() signals.Backend {
			return &signals.DeviceBackend{Bin: sm, CorpusDir: corpus, Dir: dir, Corpus: l.Corpus}
		}
		id, err := mk().(*signals.DeviceBackend).AppID()
		if err != nil {
			return nil, "", err
		}
		return mk, "ios://" + id + "/", nil
	}
	if base == "" {
		base = l.BaseURL()
	}
	if base == "" {
		return nil, "", errors.New("no base URL: pass --url, or give a view `url:` in the corpus")
	}
	return func() signals.Backend { return &signals.CLIBackend{Bin: sm, CorpusDir: corpus, Dir: dir} }, base, nil
}
