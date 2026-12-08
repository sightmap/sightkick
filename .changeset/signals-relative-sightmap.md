---
"@sightmap/sightkick": patch
---

`sightkick signals run` and `signals check` accept a relative `--sightmap` path (or `$SIGHTMAP_BIN`), such as `.tools/sightmap`. The driver runs the binary from the app's directory, so a relative path used to fail every check with "fork/exec: no such file or directory"; it is now resolved against the directory the command was run from.
