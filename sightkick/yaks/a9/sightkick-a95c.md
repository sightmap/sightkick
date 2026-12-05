---
id: sightkick-a95c
title: Auto-load vendored WebMCP inspector on 'sightkick browser --webmcp' (embed + upstream refresh)
status: shorn
type: feature
priority: 2
created: '2026-09-03T17:53:24Z'
tags:
- browser
---

Today --webmcp only sets the blink flags exposing native document.modelContext; it never loads the WebMCP inspector extension (that needs --extensions .../vendor/webmcp-tool/unpacked, and passing --extensions silently replaces sightmap's overlay).

Make --webmcp auto-load the vendored inspector, sourced from upstream github.com/beaufortfrancois/model-context-tool-inspector (Apache-2.0). Feasibility proven: 'npm install' runs a postinstall esbuild that bundles @google/genai -> js-genai.js and deletes node_modules, leaving a directly-loadable unpacked extension. Source manifest carries update_url + minimum_chrome_version, which we strip (as NOTES already documents).

Scope:
1. scripts/vendor-webmcp-inspector.mjs: pull upstream at a pinned commit, build, strip manifest fields, repopulate vendor/webmcp-tool/unpacked/, write provenance marker. Refresh 1.9.13(store) -> 1.9.14(source).
2. generator embed package (mirror runtimebundle/skills: committed copy under generator/, go:generate sync; go:embed can't escape the module).
3. cmd_browser.go: on --webmcp, extract embedded inspector to a cache dir and append it + the sightmap overlay (~/.sightmap/extension) to --extensions; add --no-inspector escape hatch; explicit --extensions still merges.
4. Docs: NOTES.md, sightkick-debug skill (canonical + regenerate embedded), README, AGENTS.
5. Tests + changeset.

#### 2026-09-03T18:00:48Z

Code done: (1) scripts/vendor-webmcp-inspector.mjs + 'npm run vendor-inspector' — pulls upstream beaufortfrancois/model-context-tool-inspector @ pinned SHA, npm-build (esbuild bundles genai), strips store-only manifest keys, sweeps loadable set into vendor/webmcp-tool/unpacked/, writes .vendored.json provenance. Refreshed store 1.9.13 -> source 1.9.14. (2) generator/webmcpinspector: embed.go (go:embed unpacked + EnsureExtracted content-hash cache extraction + Version()) + internal/gen copier + go:generate (mirrors skills/runtimebundle). (3) cmd_browser.go: --webmcp now auto-loads inspector + re-adds ~/.sightmap/extension overlay; --no-inspector opt-out; user --extensions merged; absCSVPaths->absCSVList + appendUnique + sightmapOverlayDir helpers. Build+vet+tests green (added embed_test + cmd_browser_test). TODO: docs (NOTES/skill/README/AGENTS), drift check, live --webmcp verify, changeset.

#### 2026-09-03T18:07:15Z

DONE + verified. Docs updated (NOTES rewrite, sightkick-debug skill canonical+regenerated embedded, README, AGENTS). Changeset added (minor). Full Go verify green: gofmt clean, build, go generate (skills+webmcpinspector) no drift, all tests pass incl new embed_test + cmd_browser_test. Reverted an accidental generator/runtimebundle/sightkick-runtime.js touch (pre-existing dist drift, out of scope). Live-verified against jetblue --webmcp with the dev binary: inspector extracted to cache (.complete), stderr logs load, Chrome loaded BOTH the inspector (path-derived ext id dkeagb... matched in /json/list) and the overlay (hbfmdc...), blink flags set, search_flights still registers natively. Vendored copy switched store-1.9.13 -> source-1.9.14 (flat js-genai.js layout, self-consistent: sidebar.js imports ./js-genai.js). NOT released/installed — unreleased feature; user rebuilds or merges Version Packages PR to ship.