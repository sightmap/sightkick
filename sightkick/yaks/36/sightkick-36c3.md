---
id: sightkick-36c3
title: Inject at document_start for timing robustness (MAIN world + isolated IR bridge)
status: shorn
type: task
priority: 2
created: '2026-08-30T22:48:56Z'
parent: sightkick-03cb
tags:
- extension
- webmcp
---

Atlas: extension-injected tools reach the agent, but our tabs.onUpdated 'complete' injection is too late when the agent enumerates at load (first attempt saw no tools; retry worked). Harden: register the runtime at runAt:document_start in world:MAIN via chrome.scripting.registerContentScripts (persisted, dynamic per enabled origin), so tools are on document.modelContext before the agent's first enumeration. IR delivery problem: a MAIN-world content script can't read chrome.storage. Solve with a companion ISOLATED-world content script that reads the corpus IR from chrome.storage and hands it to MAIN via a DOM channel (a <script type=application/json> payload or a CustomEvent on a shared node = data not code, so no CSP issue), which the MAIN runtime reads before boot. Keep the current executeScript-on-complete as a fallback/injectNow path. Verify in Atlas: fresh load -> agent sees tools on first ask (no retry).

#### 2026-08-31T00:10:50Z

DONE + live-verified (fresh profile). document_start injection works: background registers TWO content scripts via chrome.scripting.registerContentScripts at runAt:document_start — sightkick-main (world:MAIN = the runtime bundle) + sightkick-bridge (world:ISOLATED). The bridge reads corpora/index.json + enabled from chrome.storage, precisely re-matches the URL (matchUrl), and hands the IR to MAIN over a DOM channel: data-sightkick-ir/data-sightkick-host attrs on <html> + a 'sightkick:ir' event (data not code => CSP-safe). Runtime (channel.ts installIrChannel, wired in index.ts when window.__sightkick_ir is absent) reads+consumes them and boots. Verified: runtime entry __sightkick_ir=undefined -> bridge posts -> channel loads -> tools before first getTools(); full flow search->select_flight->book=BK-F2 with DOM feedback; view-scoped re-registration across SPA nav.

KEY BUG (the timing work's actual fix): onInstalled/onStartup must RETURN the syncContentScripts promise (not void it) so MV3 keeps the SW alive until registerContentScripts completes; a top-level  gets dropped when the SW idles. Also: persistAcrossSessions:true; serialized sync (syncChain) to avoid duplicate-ID races; toChromeMatchPattern broadens our port/path-glob patterns to valid Chrome match patterns (bridge re-checks precisely). Fallback executeScript-on-complete retained (gated by contentScriptsSupported) for browsers w/o registerContentScripts + injectNow; no double-inject.

TOOLING LESSON (big time sink): stale sightmap CfT profile state (persisted content scripts + cached SW) across rebuild/restart cycles gave misleading __sightkick_ir=object reads for ~an hour. Must nuke ~/.sightmap/profiles/<name> between extension-code changes; start with --url so a fresh profile gets a tab. Chrome 149. runtime 23 tests + extension 6 green (added channel.test + toChromeMatchPattern test).