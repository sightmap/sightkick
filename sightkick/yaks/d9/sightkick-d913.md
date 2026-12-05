---
id: sightkick-d913
title: 'Demo panel: shape-agnostic result render + drop double-boot (native modelContext)'
status: shorn
type: task
priority: 2
created: '2026-08-30T19:53:27Z'
parent: sightkick-b60e
tags:
- runtime
---

User hit 'Cannot read properties of undefined (reading map)' calling list_results/set_sort in their flag-enabled Chrome: native document.modelContext.executeTool returns a different shape than our polyfill, and the demo panel assumed env.content. Fix: panels render env.content when it's an array else JSON.stringify(env) (also reveals native's shape). Also stopped importing ../src/index.js in demos (avoids the entry auto-boot = a second boot).

#### 2026-08-30T19:53:33Z

DONE. demo/search.js + demo/demo.js: show() renders Array.isArray(env?.content) ? content-text : JSON.stringify(env); imports switched to ../src/boot.js + ../src/client.js (no index auto-boot). Verified polyfill path still renders; 19 tests + typecheck green. Awaiting user's native-Chrome retest to learn native executeTool's exact shape (panel now prints it) so we can align the polyfill.