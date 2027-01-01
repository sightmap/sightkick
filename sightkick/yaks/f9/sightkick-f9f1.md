---
id: sightkick-f9f1
title: 'Decision: where the live-browser dev surface for signals and tools lives (extension panels fed by a local sightkick server, or its own extension)'
status: hairy
type: decision
priority: 2
created: '2027-01-01T22:01:59Z'
parent: sightkick-3abf
tags:
- webmcp
- extension
needs: human
---

Joel, 2027-01-01: the sightmap extension's side panel shows a fairly arbitrary interaction log; would sightkick sprout its own extension, or would the sightmap extension learn about signals, tools and WebMCP, kept out of the way when no definitions exist? Could the extension work outside `sightmap browser` (the daemon serves the corpus; local files are a pain)? Should it be a DevTools extension?

What the code says (survey of `go/cmd/sightmap/extension`, 2027-01-01):

- MV3, plain JS, about 3,800 lines, embedded in the sightmap binary and extracted to `~/.sightmap/extension`. Content script on every page and frame (overlay, hover, click and input capture), a service worker that brokers messages, a side panel, and a DevTools panel page that exists but is an older event log. Permissions: storage, activeTab, tabs, scripting, devtools, sidePanel; host access only to `http://localhost:*`. No `debugger`, `webRequest` or `webNavigation`.
- The "signal stream" is an interaction log: capture-phase `click` and `input` events, resolved against the corpus's components in the browser (`resolver.js`). It knows nothing of the corpus's `signals:`, of sightkick, of network, console or WebMCP.
- Data comes from the session daemon over HTTP (`/sightmap`, `/sightmap/version`, `POST /capture`), CORS `*`, found through `chrome.storage` (the daemon injects its port over CDP) or by probing ports 7891–7900. No daemon, nothing shown. The same daemon also serves `/devtools/console|network|navigations`, which the extension does not use.
- Google Chrome 159 blocks `--load-extension` on branded builds, so in a normal profile it is Load Unpacked from `~/.sightmap/extension`.
- sightkick already ships a second extension: the vendored Model Context Tool Inspector (loaded by `sightkick browser --webmcp`), and its runtime has a separate job as an injected MAIN-world script for sites that don't cooperate ([sightkick-b60e](/sightkick/yaks/b6/sightkick-b60e.md), [sightkick-36c3](/sightkick/yaks/36/sightkick-36c3.md)).

Recognising signals, linting, inverting them into procedures and judging checks are Go (`internal/signals`); the runtime's JS only executes tools.

#### 2027-01-01T22:02:16Z

*poppy-design · kind: ask · needs: human*

asked: needs human

My leans, as one numbered ask (the survey above is the evidence):

1. **One extension, not two.** Extend the sightmap extension; don't add a sightkick one. A second extension means a second Load Unpacked, a second copy of the corpus fetch, port discovery and resolver (a signal is rendered as `TodoItem[id=3]`, which needs the resolver), and a version to keep in step. But **sightmap must not learn what a signal is** (sightkick depends on sightmap, not the reverse; see [the boundary dok](/sightkick/doks/sightmap-boundary.md)). So sightkick-awareness is a capability the local servers advertise, not code in the extension: the sightmap daemon keeps a small registry of UI providers (`GET /panels`, `POST /panels {id, title, url}`), a `sightkick serve` process registers `signals` and `tools`, and the extension shows a tab for each provider listed and nothing otherwise. No `.sightkick/`, nothing registered, nothing on screen.
2. **A DevTools panel is the primary surface; the side panel stays for the overlay.** It is the right home for a dev tool: no content script or `<all_urls>` needed to reach the page (`inspectedWindow.eval` runs `document.modelContext.getTools()` and `executeTool` for native and polyfilled tools alike), response bodies and navigations through `devtools.network` without the `debugger` infobar, and a "Sightmap" sidebar in the Elements panel that shows the component under `$0`. It only exists while DevTools is open, which is the out-of-the-way behaviour you asked for. The cost: no CDP `WebMCP` domain (that needs `chrome.debugger`), and nothing when DevTools is closed.
3. **Recognition stays in Go, behind HTTP.** Recognising signals, linting, inverting them into procedures and judging checks are `internal/signals`; the browser side is a viewer. `sightkick serve` (HTTP + SSE) offers the outline and IR, a live recognition stream over the session's record (from the daemon's `/devtools/*` logs, including the new navigation log), and run/check endpoints. The panel renders. A WASM build of the engine is possible later; I would not start there.
4. **Outside `sightmap browser`: the obstacle is loading, not files.** No local files from the extension at all: everything is HTTP to `localhost` (host access and CORS are already set up), so `sightmap serve-sightmap` or the daemon is the only requirement. What is missing is (a) a stable extension id (a manifest `key`), so the daemon can allow-list it instead of answering CORS `*`, (b) a `sightmap extension path` command that prints `~/.sightmap/extension` for Load Unpacked, since branded Chrome ignores `--load-extension`, and (c) an event source when no daemon owns the browser: the panel itself posts what it sees (`devtools.network` HAR, `onNavigated`, content-script DOM events) to `sightkick serve` in the capture format sightkick already recognises (`docs/capture-format.md`). No native messaging: a host manifest per OS and a pinned id is a lot of friction for little.
5. **Rename and re-scope what exists.** Call the side panel's log "Interactions" (it is clicks and inputs resolved to components) and leave it; the new Signals tab is a different feed.
6. **Order.** Not ahead of the tests: first [sightkick-b8fd](/sightkick/yaks/b8/sightkick-b8fd.md) (tools tested in Tack), then [sightkick-1978](/sightkick/yaks/19/sightkick-1978.md), then a `sightkick serve` plus Signals tab prototype. A Tools tab last: Chrome may already show WebMCP tools in DevTools (I have not checked), and the vendored Model Context Tool Inspector already lists and calls them; what only sightkick can add is *why a tool is or isn't offered on this route* and the rendered result envelope.

Do you want to go that way, or a separate sightkick extension?

#### 2027-01-01T22:38:54Z

*poppy-design*

Decision (Joel, in chat, 2027-01-01): one extension, not two; a DevTools extension is the right shape and the primary surface; the Go daemon stays the primary way to load and interact with sightmaps (it already exists), and recognition stays in Go behind HTTP; **no WASM** ("avoid if at all humanly possible"); the extension should reach the daemon easily from a running browser profile (attach to an existing browser is known to exist, he was not sure whether it is "attach" or "run with a profile"). Everything else in the ask was fine.

Facts checked afterwards, for the open questions: `sightmap browser start` has both. `--profile DIR` (default `~/.sightmap/profiles/default`) is the user data dir of the Chrome for Testing it launches; `--attach host:port` attaches to a Chrome the caller started with remote debugging and is a deliberately degraded mode (the browser is left running on `stop`, capture is live only from attach onward). The FSTA flow (the `fsta-sightmap-browser` skill) is the second: real Google Chrome with `--remote-debugging-port=9999 --user-data-dir=~/.sightmap/profiles/work-debug` (a dedicated, non-default data dir that holds the SSO login), then `sightmap browser start --attach localhost:9999 --port 8391`. The corp-enrolled default profile itself cannot be used this way: as far as I know (not verified here) Chrome ignores `--remote-debugging-port` on its default data dir.
