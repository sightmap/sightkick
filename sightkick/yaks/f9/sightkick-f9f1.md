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
---

Joel, 2027-01-01: the sightmap extension's side panel shows a fairly arbitrary interaction log; would sightkick sprout its own extension, or would the sightmap extension learn about signals, tools and WebMCP, kept out of the way when no definitions exist? Could the extension work outside `sightmap browser` (the daemon serves the corpus; local files are a pain)? Should it be a DevTools extension?

What the code says (survey of `go/cmd/sightmap/extension`, 2027-01-01):

- MV3, plain JS, about 3,800 lines, embedded in the sightmap binary and extracted to `~/.sightmap/extension`. Content script on every page and frame (overlay, hover, click and input capture), a service worker that brokers messages, a side panel, and a DevTools panel page that exists but is an older event log. Permissions: storage, activeTab, tabs, scripting, devtools, sidePanel; host access only to `http://localhost:*`. No `debugger`, `webRequest` or `webNavigation`.
- The "signal stream" is an interaction log: capture-phase `click` and `input` events, resolved against the corpus's components in the browser (`resolver.js`). It knows nothing of the corpus's `signals:`, of sightkick, of network, console or WebMCP.
- Data comes from the session daemon over HTTP (`/sightmap`, `/sightmap/version`, `POST /capture`), CORS `*`, found through `chrome.storage` (the daemon injects its port over CDP) or by probing ports 7891–7900. No daemon, nothing shown. The same daemon also serves `/devtools/console|network|navigations`, which the extension does not use.
- Google Chrome 159 blocks `--load-extension` on branded builds, so in a normal profile it is Load Unpacked from `~/.sightmap/extension`.
- sightkick already ships a second extension: the vendored Model Context Tool Inspector (loaded by `sightkick browser --webmcp`), and its runtime has a separate job as an injected MAIN-world script for sites that don't cooperate ([sightkick-b60e](/sightkick/yaks/b6/sightkick-b60e.md), [sightkick-36c3](/sightkick/yaks/36/sightkick-36c3.md)).

Recognising signals, linting, inverting them into procedures and judging checks are Go (`internal/signals`); the runtime's JS only executes tools.
