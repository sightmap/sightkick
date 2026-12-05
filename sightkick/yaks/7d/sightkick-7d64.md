---
id: sightkick-7d64
title: 'call --via webmcp: delegate to ''sightmap browser mcp call'' instead of a baked-in executeTool'
status: shorn
type: feature
priority: 2
created: '2026-09-03T15:55:26Z'
tags:
- call
- webmcp
---

Now that sightmap 0.31.x has 'browser mcp call' (standard document.modelContext driver handling native/polyfill arg+result shapes, with the native-args fix from sightmap#364), harmonize sightkick's --via webmcp to delegate to it rather than re-implementing executeTool (probeJS/callJS + private window.__sightkick.call fast-path + stash-poll). Keeps sightkick's typed ToolResult parsing (unwrap the CallToolResult envelope -> parseWebMCPResult). Bonus: makes --via webmcp actually exercise the standard WebMCP contract it claims to, instead of the private global. BLOCKED ON: sightmap release including #364 (sightkick shells to the installed sightmap CLI). Draft PR until then; e2e (behind e2e tag) needs re-run against the fixed sightmap.

#### 2026-09-03T15:58:20Z

Drafted as PR #11 (feat/call-webmcp-delegate). runWebMCP now delegates to 'sightmap browser mcp call --json' (stdout captured regardless of exit so ok:false is still parsed), unwraps the envelope via parseEnvelopeResult -> parseWebMCPResult; probeJS/callJS/private-global path removed; browser hint list-tools -> 'sightmap browser mcp list'. build/vet/vet-e2e/unit tests green. LEFT SHAVING (not shorn): blocked on the sightmap release incl. sightmap#364; e2e (e2e tag, real browser) must be re-run against the fixed sightmap before merge. Skill Mode A note is a deliberate follow-up.

#### 2026-09-03T16:22:53Z

Reviewed while doing e166. Confirmed PR #11 (feat/call-webmcp-delegate, draft, MERGEABLE) is the vehicle: runCall --via webmcp delegates to 'sightmap browser mcp call --json' + parseEnvelopeResult. Still blocked on a sightmap release including #364 (native-args fix) since sightkick shells to the installed sightmap CLI; e2e (e2e tag) needs a re-run against the fixed sightmap before merge. Leaving shaving (blocked on external dep), per user: 'dealt with when PR #11 lands'.

#### 2026-09-06T23:07:38Z

Shorn: PR #11 (feat/call-webmcp-delegate) merged to main 2026-09-03. --via webmcp now delegates to 'sightmap browser mcp call --json' + parseEnvelopeResult; the sightmap #364 native-args fix it depended on is in the merged/released sightmap the CLI shells to.