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

#### 2027-01-01T22:38:54Z

*poppy-design · kind: ask · needs: human*

asked: needs human

What is left, with my leans:

1. **Fresh DevTools extension that replaces the old one, or evolve the old?** Lean: fresh and thin. The old one's weight is the in-page overlay and a JS resolver (`resolver.js`, 669 lines plus 697 of tests and a sync script) that re-implements component matching, which is the duplicate implementation we want less of. A DevTools panel has no matching logic: it asks the daemon what the page matches. So: a new extension directory, embedded and extracted beside the old one, a Connect screen instead of an overlay, named "Sightmap (beta)" while both exist; the old one keeps shipping untouched until the new one covers what gets used (interaction log, capture, hover path), then it goes. The overlay moves to the daemon side (CDP's `Overlay` domain can highlight a node with no content script) or is injected on demand from the panel.
2. **One daemon or several?** Lean: **two processes, one front door, and the daemon grows a read API.** sightmap's daemon stays sightmap's; `sightkick serve` is a separate process (sightkick already imports sightmap, never the reverse, and the two release separately). The extension knows one address, the sightmap daemon. The daemon gets (a) a provider registry, `POST /panels {id, title, upstream}` and `GET /panels`, with a reverse proxy at `/p/<id>/…` so the extension needs one origin and one allow-list, SSE passing through; and (b) a JSON read API, `GET /v1/match` (the page matched against the corpus: components, properties, text, visibility, box, focus), `/v1/watch` (SSE, what `browser watch` prints), beside the `/devtools/*` logs it already serves. Today `get` and `expect` open their own CDP connection per CLI command and only the log collectors live in the daemon; this is [sightmap-85a4](https://github.com/sightmap/sightmap/blob/yaks/sightmap/yaks/85/sightmap-85a4.md) in its smallest useful slice, and it is what lets both the panel and `sightkick serve` read the page without a process per call (about 70 ms each today). Matching a page against the corpus is sightmap's (daemon); matching signals against the record is sightkick's (`serve`), which reads the record from the daemon's API and the definitions from `.sightkick/` next to `.sightmap/`. Not one process: that needs the daemon, now `package main`, turned into a library that sightkick embeds, so sightkick releases carry a daemon and the boundary goes.
3. **Reaching the daemon from a running profile.** Two layers. Now: the panel probes 7891–7900 and remembers the last address, with a manual "Connect to…" field; it does not depend on the daemon injecting its port (that injection times out on an attached Chrome that lacks the extension, and the FSTA recipe uses port 8391, outside the probe range, so today the extension would not find it). Later, as a spike: **the extension as the CDP bridge** (`chrome.debugger`, a WebSocket out to the daemon, the daemon serving an emulated CDP endpoint): then the daemon can drive your ordinary corp profile with no `--remote-debugging-port`, no separate data dir and no SSO dance. The price is Chrome's "is debugging this browser" bar, one debugger per tab, and an emulated `Target` API, so I would prove it on a page first. It is how Playwright's MCP extension attaches to a normal browser.
4. **Incremental recognition.** The engine takes a whole record (`RecognizeAll(rec)`); a live Signals stream re-runs it over the growing record, which is fine for dev sessions. Not a question, a note.

Go ahead with 1 and 2 as leans, or do you want to change either? If yes, the first slices are: the daemon's `/panels` + proxy + `/v1/match` (sightmap), then `sightkick serve`, then the panel. I'd still put [sightkick-b8fd](/sightkick/yaks/b8/sightkick-b8fd.md) (tools tested in Tack) ahead of all three.

#### 2027-01-01T23:01:43Z

*poppy-design*

Joel asked (chat, 2027-01-01) whether the DevTools extension should live in its own repo as a generic WebMCP / sightmap / sightkick debugger with a provider interface, or whether `sightmap browser` (daemon, CDP driver, later `device`) should move to its own repo that pulls sightmap and sightkick in as libraries, with `sightmap browser` exec'ing it. My lean, for the record:

**Facts.** Inside the sightmap module the layering is already right: `sightmap`, `compquery`, `match`, `extract`, `coverage`, … import nothing live; `browser` imports only `extract`, `probe` and `sightmap`; `device` does not import `browser`; only `cmd/sightmap` (15.5k lines of `package main`, the daemon and the live commands among them), `observe` and `authoring` sit on top. sightkick and every downstream Go consumer I could find (surveyor, the fs monorepo) import only `sightmap`, `compquery`, `match`, `render`, `coverage`, `viewset`. What is tangled is packaging: one repo holds the spec, the site, the skills, the library, both drivers, the daemon and the extension, on one release train, and the daemon cannot be imported.

**Not now, for a host repo.** (1) It is runtime-coupled, not library-coupled: the `sightmap browser …` CLI contract stays, so a shim, host discovery and a version-compat rule stay too. (2) `snapshot`, `capture`, `gap` and coverage on a live page are sightmap's main authoring workflow, so nearly every sightmap user needs the host and a split gives no light product. (3) It is a third repo to move in lockstep on every cross-cutting change (the `expect` change needed three repos and five stacked PRs and a version gate), and a second release pipeline (goreleaser, seven npm packages with a trusted publisher each). (4) Linking sightkick into the host makes two copies of the recognizer (the `sightkick` binary and the host) with version skew: a panel that says a signal fired where `signals check` says not, the same paper cut as a duplicate implementation.

**What to do instead.** The HTTP protocol is the contract and the process topology is a deployment detail. Define the provider protocol (`/panels`, `/p/<id>/…`, `/v1/*`); make the daemon an importable package (carve it and the live commands out of `package main`: no regret, it keeps both topologies open, and it is what would make a later split mechanical); then `sightkick serve` registers over HTTP, or `sightkick browser` embeds the daemon and mounts the same handlers in process, and the extension cannot tell. Revisit a host repo if the spec wants a stability promise the tool's churn breaks, or release churn hurts spec-only users, or the registry proves insufficient.

**The extension is the one thing worth its own repo**, later: different language and toolchain, different distribution, and a generic core. Design it separable now (own directory and build, HTTP only, no Go coupling): a shell with discovery, provider tabs and a page bridge (providers serve their own UI into an iframe and reach the page through postMessage: `getTools()`, `executeTool`, HAR, navigations), plus a built-in WebMCP tab that needs no daemon. Extract it when the protocol has survived two providers and a release. Unverified: whether the extension-pages CSP allows `frame-src` to localhost (`connect-src` is already set); a short spike.
