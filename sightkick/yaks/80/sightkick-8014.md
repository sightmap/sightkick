---
id: sightkick-8014
title: 'Spike: can an extension-injected MAIN-world modelContext reach a native agent (Atlas)?'
status: shorn
type: spike
priority: 1
created: '2026-08-30T22:23:46Z'
parent: sightkick-ce11
tags:
- spike
- webmcp
- extension
---

Atlas run: extension injected our runtime into the ?noboot page; page-context document.modelContext works, but the agent got NO registration notification and its ISOLATED eval context could not see document.modelContext. Hypothesis: our polyfill is a MAIN-world expando (Object.defineProperty on document) -> invisible across the isolate boundary AND emits only a DOM toolchange, not a native registration notification. Decisive test: open the DIRECT demo (localhost:5174, no ?noboot) in Atlas + check document.modelContext?.__sightkickPolyfill: undefined => native present (extension fails only on timing/world; fixable via document_start MAIN-world registerContentScripts + isolated bridge to hand over IR); true => Atlas exposes no native binding to page code (a MAIN-world polyfill is fundamentally invisible to its agent -> need Atlas real discovery path or pivot). Also: all our 'verified live' used MAIN-world reads (our client / sightmap eval) => proves runtime, NOT agent-visibility. Only prior agent success was direct-install on Chrome+flags where a native binding existed.

#### 2026-08-30T22:48:43Z

ANSWERED. Atlas exposes a NATIVE document.modelContext (no polyfill tag in either mode) and our runtime registers onto it in BOTH direct and extension-injected modes. Extension-injected path CONFIRMED working with ChatGPT in Atlas: search->/results->(agent re-enumerated view-scoped tools: list_results,set_sort,select_flight,book)->select_flight f2->book=BK-F2. => Provenance hypothesis RULED OUT (extension-initiated native registrations DO reach the agent). => The earlier blank was TIMING: agent enumerated before our tabs.onUpdated 'complete' injection landed. 'isolated world' was only the agent's own diagnostic-eval tool, not its discovery path. executeScript world:MAIN == page main-world realm; a <script>-tag/eval swap would NOT change the world and is more CSP-fragile, so it's not the lever. Also added error-surfacing (src/errors.ts describeError + boot registerTool .catch + client getTools/executeTool wrap) so the direct-mode 'Uncaught (in promise) {}' will print its real reason next run. Two follow-ups spun off: document_start injection (timing robustness); return-shape legibility (agent guessed results/flights, had to correct to items).