---
type: note
title: WebMCP as an environment
created: '2026-12-23T15:20:03Z'
description: What a WebMCP tool can do across a navigation (research, Dec 2026) and the open design for modelling WebMCP as a sightkick environment; read before exporting signals as tools.
---

# WebMCP as an environment

**Status: research done, design open (2026-12-23); decisions asked on sightkick-c60b.** What WebMCP lets a tool do across a navigation, and how a sightkick environment should say it, so that performable signals can be exported as tools (sightkick-dec9).

## What holds today

**A tool call ends when the document running the tool unloads.** That covers a full-page link, a form submit that isn't prevented, `location` assignment, reload, and back/forward into another document; bfcache doesn't save it. Same-document navigations don't end it: `pushState`/`replaceState`, hash changes, Navigation API intercepts, and navigations in other frames.

- The spec's unloading-cleanup steps fail a pending call with "target document unloaded" (an `AbortError` to the caller). It says nothing about results delivered after a navigation. [spec](https://webmachinelearning.github.io/webmcp/)
- The cross-document question is still open: [webmcp#135](https://github.com/webmachinelearning/webmcp/issues/135). Continuation tokens were merged as an explainer ([PR #327](https://github.com/webmachinelearning/webmcp/pull/327), [continuations-explainer.md](https://github.com/webmachinelearning/webmcp/blob/main/continuations-explainer.md)): `execute` requests a token, and a same-origin page in the same tab resumes it within about 30 s, one hop only. On 27 Oct the group agreed to review a Service Worker alternative too. In Chromium continuations sit behind `WebMCPContinuations` (experimental, off).
- A page script calling `executeTool()` (sightkick's runtime path, the inspector, `sightmap browser mcp`) gets `null` or nothing when the tool navigates; when the caller is the navigating document, its own context is gone ([imperative API docs](https://developer.chrome.com/docs/ai/webmcp/imperative-api), `model_context.cc`).
- **Chrome's built-in agent is the exception.** It follows a same-origin navigation *the tool started* (imperative or declarative), waits for the new document, and returns that page's `application/ld+json` as the result; any other cross-document navigation cancels the call (`chrome/browser/actor/tools/script_tool_host.cc` and its browser tests: `ToolSelfNavigates`, `SameDocumentNavigationDoesNotCancelTool`, `UnrelatedNavigationCancelsTool`).
- `toolactivated` / `toolcancel` are UI hooks (a call started, a call was cancelled), not navigation signals.
- The spec now registers with `window.toolManager` and calls `Tool.execute()`; Chrome 159 ships `document.modelContext` (the new names are behind `WebMCPv2`).
- Guidance: name a tool that navigates as initiating, not completing (`start-event-creation` vs `create-event`), and keep the tool budget small ([best practices](https://developer.chrome.com/docs/ai/webmcp/best-practices)).

## Measured in Google Chrome 159 (2026-12-23)

With the probe in sightkick `examples/webmcp-nav/` (branch `webmcp-nav-probe`):

| Tool | Caller in the page | Caller in a host page | Host, with `WebMCPContinuations` |
|---|---|---|---|
| pushState, hash change | result | result | result |
| return before the load commits, or return then load | result | result | result |
| link-like load, form submit | caller destroyed | `AbortError: Tool execution aborted.` in ~5 ms | same |
| cross-origin load | caller destroyed | `AbortError` | same |
| continuation token | none offered | none offered | **page B's result** |

- With the flag, `requestToken()` is on the tool's `options.invocation` and `resumeTool` on `document.modelContext`; `WebMCPv2` (`window.toolManager`) exposes nothing in 159.
- Chrome's WebMCP DevTools domain (`WebMCP.invokeTool`, what `sightmap browser mcp call` uses from sightmap#638) behaves like the built-in agent: a same-origin load the tool caused answers with page B's JSON-LD; a cross-origin load is an error ("Cannot return tool results after a cross-origin navigation"). It can't mint continuation tokens (`InvalidStateError`): in Chromium only the built-in agent registers its calls for continuations (`RegisterExternalScriptToolExecution`).
- The built-in agent itself is read from source, not measured.

## What sightkick has now

- The tool layer's tools are "a single point in time"; a tool that navigates returns guidance toward the next view's tools (`after_navigation`). On an SPA this already spans a route change: on Tack, `open_issue_row` clicks a row, the route changes in the same document, and the issue view's tools register.
- The CLI driver already knows whether a navigation replaced the document: the history watcher records loads, pushes, replaces and traversals, and `{history: ...}` states read it (dok signals-and-procedures §2 and §13).
- Only the Go driver runs procedures. The runtime executes IR steps (click, fill, wait_for, guards, returns) but can't observe requests, so captures on responses, `response:` conditions and timing aren't expressible in the page today.

## The design questions

1. **Where a tool must end.** At every navigation (conservative, simple, but it splits SPA flows the tool layer already runs as one tool), or only at a document load (the real line)?
2. **How sightkick knows which is which.** Whether a navigation loads a document is a property of the transition (how the app navigates: router push or hard link), not of the URL pair; the same URL change can be either. So a table of "URL A to URL B reloads" in the corpus records the wrong thing. Alternatives: an assumption on the environment or app ("in-app navigations are same-document, except ...") checked against driven traces, which already see document replacement; or evidence gathered from traces alone, with "unknown" treated conservatively.
3. **Where an in-page procedure executor comes from.** Compile the inverted plan into IR the runtime runs (with the runtime gaining request observation by wrapping `fetch`/XHR, and timed waits), or run procedures some other way.
4. **Whether to plan for one hop.** Chrome's agent follows a tool-started same-origin navigation today, and continuation tokens may become standard. An environment could say `crosses_documents: none | once` per harness, rather than baking in "never".
