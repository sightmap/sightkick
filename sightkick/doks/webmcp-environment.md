---
type: note
title: WebMCP as an environment
created: '2026-12-23T15:20:03Z'
description: What a WebMCP tool can do across a navigation (research, Dec 2026) and the open design for modelling WebMCP as a sightkick environment; read before exporting signals as tools.
---

# WebMCP as an environment

**Status (2026-12-23): decided for now, to be re-checked as harnesses move (sightkick-c60b; the recurring re-check is its sibling under sightkick-3abf).** What a WebMCP tool can do across a navigation in what is deployed, and how sightkick models it.

## Where it lands

**In deployed harnesses, a tool call does not survive a document load, and nothing hands a call to the next page.** Model WebMCP as `crosses_documents: none`. Three things do work everywhere we measured, and the model is built on them:

- **A same-document navigation inside a tool** (`pushState`, a hash, a router push) is fine. On an SPA a tool can span route changes.
- **A tool that answers first and then starts a load** gets its answer through: return the result, then navigate (`return_then_load`), or start the load and return before it commits (`load_and_return`).
- **After a load, the agent re-reads the new page's tools** and calls them, on another origin too.

What doesn't work deployed: a tool that is still running when its page unloads (a link-like click, a form submit, a cross-origin load) loses its answer, and continuation tokens aren't offered.

## By caller, measured with the probe (sightkick `examples/webmcp-nav/`)

| Caller | Same-document nav | Answer, then load | Load mid-call | Continuation token |
|---|---|---|---|---|
| **ChatGPT desktop** (Joel, 2026-12-23) | result | result | lost: "Inspected target navigated or closed" | not offered |
| **Claude desktop** | no WebMCP: the pane (Chrome 156) has no `document.modelContext`; the app ships WebMCP support behind a remote flag | | | |
| **Claude in Chrome** (page JS, no WebMCP tools) | result | result | lost | not offered |
| **Page script in the page** (inspector, content scripts, `mcp call` before sightmap#638) | result | result | caller destroyed | not offered |
| **Page script in a surviving frame** (an agent embedded in a page) | result | result | `AbortError` in ~5 ms | works with `WebMCPContinuations` (off by default) |
| **Chrome DevTools domain** (`WebMCP.invokeTool`; `mcp call` from sightmap#638) | result | result | same-origin: the new page's JSON-LD; cross-origin: error | refused (only the built-in agent registers for continuations) |
| **Chrome's built-in agent** (from Chromium source, not measured) | result | result | same-origin: the new page's JSON-LD | supported with `WebMCPContinuations` |

ChatGPT's error text is CDP's own ("Inspected target navigated or closed"), so its WebMCP client evidently calls tools by evaluating script in the page: the in-page caller row.

## The spec and the browsers

- The spec ends a call when the target document unloads (`AbortError`, "target document unloaded") and says nothing about a result from the next page. The question is [webmcp#135](https://github.com/webmachinelearning/webmcp/issues/135), still open. Continuation tokens ([explainer](https://github.com/webmachinelearning/webmcp/blob/main/continuations-explainer.md), merged as an explainer in October) and a Service Worker alternative (agreed for review, 27 Oct) are the candidates.
- Chromium: `WebMCPContinuations` (tokens; experimental, off, no `chrome://flags` entry) works in 159; `WebMCPv2` (the spec's `window.toolManager`) exposes nothing in 159.
- Argument shape: Chrome before 159 hands `inputSchema` over as a JSON string and wants string arguments; Chrome 159 uses objects for both. A caller picks by `typeof tool.inputSchema`.
- Guidance: name a tool that navigates as initiating (`start-…`), not completing ([best practices](https://developer.chrome.com/docs/ai/webmcp/best-practices)).

## How sightkick models it

- **A WebMCP environment declares `crosses_documents: none`** (the field takes `once` later, for a harness that honours continuation tokens).
- **A tool ends at a document load, not at a navigation** (Joel, c60b answer 1). A procedure exported as a tool is cut at the first caused event that may load a document. That event may be the tool's last step if the tool answers first and then performs it. The answer says what it started ("navigating to `IssuePage`; the next page has its own tools"), and what the next page shows is the next tool's business.
- **Which events load a document** is not a property of URL pairs (the same URL change can be a router push or a hard link). The environment states an assumption (`documents: single` for an SPA: in-app navigations are same-document, with named exceptions), and export checks it against driven traces, which already see document replacement. Unknown means a load.
- **The in-page executor** compiles the inverted plan into IR the runtime runs, with request observation and timed waits added to the runtime (c60b answer 3).

## Watching the target

These would let a tool span a load, so the cut could move or go:

- continuation tokens on by default in Chrome, or in the spec;
- ChatGPT (or another harness) calling tools from the browser's side, or honouring tokens;
- Claude's WebMCP support switched on, and how it handles a load;
- the spec's resolution of #135.

Re-run the probe in each harness when one of these moves; the recurring yak under sightkick-3abf is the reminder.
