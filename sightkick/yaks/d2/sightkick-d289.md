---
id: sightkick-d289
title: Installed CLI must supply the runtime bundle for the debug/inject loop (embed + 'sightkick runtime' emit)
status: shorn
type: task
priority: 2
created: '2026-09-03T02:11:09Z'
tags:
- generator
- runtime
- release
---

GAP found validating the external-user path post-0.1.0: the installed sightkick CLI only exposes 'build' + 'skills install'. The debug/inject loop needs packages/runtime/dist/sightkick-runtime.js (the ~19KB payload window.__sightkick.load(ir) registers), but the sightkick-debug skill obtains it via 'cd packages/runtime && node build.mjs' — only works inside a repo checkout. The meta npm package ships bin/+README+skills/ only (no runtime); @sightkick/runtime is private, so no npm/CDN path either. Net: an external user (or isolated agent) can compile IR but cannot inject/drive. Fix (mirror skills-embedding): build sightkick-runtime.js at generate time, go:embed into the Go binary (like generator/skills), add 'sightkick runtime [-o file.js]' to emit it (symmetric with 'skills install'); wire the bundle build into go generate + release (goreleaser builds the binary, so the bundle must exist at Go build time — generate+commit like embedded skills, CI drift-check). Then update sightkick-debug skill step 1 to 'sightkick runtime -o /tmp/x.js'. Distinct from 3a57 (site-owner standalone script/userscript exporter) — this is the debug/test injection path.

#### 2026-09-03T02:29:00Z

DONE (commit ad1e7ce, pushed; CI green). Added 'sightkick runtime [-o file.js]' which emits the runtime bundle embedded in the binary. Mirrors the skills-embedding pattern: committed generator/runtimebundle/sightkick-runtime.js synced from packages/runtime/dist by 'go generate ./runtimebundle/...' (pure-Go copy; errors if dist missing), go:embed'd via runtimebundle.JS, exposed by cmd_runtime.go + main.go dispatch + usage. CI runtime job now rebuilds the bundle (pnpm -r build) + re-syncs + 'git diff --exit-code -- runtimebundle' (added setup-go to that job) — drift caught. sightkick-debug skill rewritten to build both artifacts from the installed CLI ('sightkick runtime' + 'sightkick build'), no repo assumptions; Mode B inspector path generalized to <INSPECTOR_DIR>. AGENTS.md documents the rebuild+regen. Verified: /tmp binary builds search IR (5 tools) + emits 19103-byte bundle byte-identical to embedded; go+node tests green. NOTE: released 0.1.0 lacks this; a 0.2.0 Version Packages PR is now open from the changeset.