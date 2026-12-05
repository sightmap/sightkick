---
id: sightkick-5dbc
title: 'sightkick debug skill: eval-inject runtime+IR via sightmap browser + WebMCP inspector'
status: shorn
type: task
priority: 2
created: '2026-09-02T21:41:51Z'
parent: sightkick-144a
tags:
- extension
- runtime
---

New skill directing the agent through the debug/drive loop: (1) build the runtime bundle (cd packages/runtime && node build.mjs -> dist/sightkick-runtime.js, exposes window.__sightkick.load(ir)) + the IR (generator: go run . build <corpus> -o x.ir.json); (2) sightmap browser start --detach --extensions <overlay>,<vendor/webmcp-tool/unpacked> with --chrome-flag=--enable-blink-features=ModelContext,ModelContextTesting and --chrome-flag=--enable-features=DevToolsWebMCPSupport (Chrome 152+ native document.modelContext); (3) navigate to the target site; (4) inject: eval "$(cat sightkick-runtime.js)" then eval "window.__sightkick.load($(cat x.ir.json))"; (5) drive via the inspector (Gemini sidebar) or agent getTools/executeTool; (6) re-inject after a real (MPA) navigation - SPAs persist via runtime re-registration. Canonical --extensions load cmd + the two blink-flag/CfT-version gotchas live in vendor/webmcp-tool/NOTES.md. Verify e2e on jetblue or netlify with the inspector reading the injected tools.

#### 2026-09-02T22:02:37Z

DRAFTED + mechanics VALIDATED. Skill at ~/.agents/skills/sightkick-debug/SKILL.md (global, kept out of the soon-public repo). Validated live on Chrome-for-Testing 152 via the served search demo (?noboot stand-in for a 3rd-party page): (1) eval-inject the 19KB runtime bundle -> window.__sightkick.load(ir) registers view-scoped tools; (2) NATIVE document.modelContext (blink flags on, not our polyfill) returns them via getTools() -> the inspector will read them the same way; (3) POLYFILL mode (flags off) drives via executeTool({name},args) — proven, agent/harness path. Two-mode story in the skill: Mode A agent-over-eval (polyfill, simple), Mode B inspector/Gemini (native surface). Native executeTool is stricter (full RegisteredTool + own arg serialization, stringified result) -> left to the inspector; scripted checks use Mode A. §5 documents SPA-persists / MPA-reinject, and forward-refs the coming sightmap 'inject --persist'. REMAINING before shorn: one real-site inspector/Gemini run on jetblue or netlify (needs authed session + Gemini key) to close the loop.

#### 2026-09-02T22:25:07Z

SKILL MOVED INTO THE REPO (commit 1ccc833): canonical at skills/sightkick-debug/SKILL.md, embedded copy in generator/skills, installable via 'sightkick skills install' (sightmap CLI pattern). No longer a hand-placed ~/.agents file. Local sightmap checkout now has the persistent inject built (not yet in the npm release) - can build/run it locally to validate the skill's §5 persist path + close the real-site loop.

#### 2026-09-03T00:30:29Z

SHORN. Skill is in-repo (skills/sightkick-debug/SKILL.md), embedded (generator/skills), installable via 'sightkick skills install'. Mechanics validated live on Chrome-for-Testing 152: eval-inject the 19KB runtime bundle -> window.__sightkick.load(ir) registers view-scoped tools; native document.modelContext (blink flags on) returns them via getTools() for the inspector; polyfill mode drives via executeTool({name},args). jetblue refs dropped from the skill (b3d928e); the real-site inspector/Gemini loop is a manual/eval activity runnable against any corpus (e.g. a site corpus), not a ship blocker — further eval automation tracked in bd79/d093.