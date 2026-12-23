---
id: sightkick-c60b
title: 'Design: WebMCP as an environment, so signals can become tools'
status: shorn
type: feature
priority: 2
created: '2026-12-23T15:16:06Z'
parent: sightkick-3abf
tags:
- webmcp
---

Prerequisite for [sightkick-dec9](/sightkick/yaks/de/sightkick-dec9.md) (export performable signals as tools). A WebMCP tool runs inside the page, so it cannot span a document load. Decide how the environment says so (cap a procedure at every navigation, or only at ones that load a new document), whether the corpus or the signals must record which URL changes reload the document, and where an in-page procedure executor comes from (today only the Go driver runs procedures).

#### 2026-12-23T15:20:16Z

*yak-tidy-2212*

Research written up in [the WebMCP environment dok](/sightkick/doks/webmcp-environment.md). The August constraint holds, with a sharper line: a call ends when the document running the tool unloads; same-document (SPA) navigations are fine. Chrome's own agent already follows a navigation the tool started, and continuation tokens are prototyped (experimental, off).

#### 2026-12-23T15:20:16Z

*yak-tidy-2212 · kind: ask · needs: human*

asked: needs human

Four decisions for modelling WebMCP as an environment (detail in the dok), each with my lean:

1. **Where a tool ends:** at every navigation, or only at a document load? Lean: only at a document load. That is the real line, and the tool layer already relies on SPA navigations inside one tool (on Tack, `open_issue_row` changes route and the issue view's tools register).
2. **How sightkick knows which navigations load a document:** I'd not record "URL A to URL B reloads" in the corpus. Whether a navigation loads a document belongs to the transition (router push or hard link), not to the URL pair, and the same URL change can be either. Lean: the environment states an assumption (`documents: single`, meaning in-app navigations are same-document, with named exceptions), and export checks it against driven traces. The driver already sees document replacement, so a performable signal whose run replaced the document mid-way is split there, or refused, rather than exported as one tool. Where nothing is known, treat the navigation conservatively.
3. **The in-page executor:** compile the inverted plan into IR the runtime runs. The runtime gains request observation (wrapping `fetch`/XHR) for `response:` conditions and results, plus timed waits for `within:`. Lean: yes. The alternative is a second executor, and the IR firewall argues against that.
4. **One hop later:** let the environment say `crosses_documents: none | once` per harness (Chrome's agent follows a tool-started same-origin navigation today, and continuation tokens may land). Lean: model `none` now and leave the field, so `once` is a value rather than a redesign.

#### 2026-12-23T15:52:05Z

*Joel Webber · kind: answer · needs: agent*

1. Agreed -- that will make tools *much* more effective on modern SPAs.
2. (see below)
3. Yup, I think that's worth a shot. Maybe a little too intrusive, but let's get everything going first, then decide whether to pare back some of these bits.
4. I'm a little hazy on the SotA here -- do we think this cross-load problem is getting solved through some combination of browser support, and continuation tokens? If so, we should skate towards the puck, if it helps us avoid extra complexity in tool evaluation.

#### 2026-12-23T16:09:59Z

*yak-tidy-2212 · kind: pickup*

picked up

Answers 1 and 3 taken. Joel asked for a clearer picture of where the cross-load problem stands before deciding 2 and 4; measured it with a probe page (branch `webmcp-nav-probe`, `examples/webmcp-nav/`).

#### 2026-12-23T16:10:00Z

*yak-tidy-2212*

Measured in Chrome 159 with the probe (results table in [the dok](/sightkick/doks/webmcp-environment.md)): same-document navigations and return-before-load work for every caller; a load inside a tool aborts the call (`AbortError` in ~5 ms for a caller that survives, nothing for one in the page); with `--enable-features=WebMCPContinuations` a token-carrying tool is finished by page B and the caller gets page B's result.

What this suggests for 4: continuations fit sightkick unusually well, because the runtime boots on every document of an app that ships it. A tool whose plan reaches a load could request a token, keep `{token, remaining plan, captures}` in sessionStorage, act, and the runtime on the next document resumes the call and finishes the plan. One hop per call (the explainer has no chaining yet), same origin, about 30 s.

#### 2026-12-23T17:12:07Z

*yak-tidy-2212*

Measured a fourth caller: Chrome's WebMCP DevTools domain (`WebMCP.invokeTool`), which `sightmap browser mcp call` now uses (sightmap#638). It follows a same-origin load the tool caused and answers with page B's JSON-LD, like the built-in agent; cross-origin is an error; continuation tokens are refused (only the built-in agent registers for them). So for any browser-side caller, a tool may end in a same-origin load, but its result is then whatever JSON-LD page B carries, not the rest of the tool.

#### 2026-12-23T19:02:11Z

*yak-tidy-2212*

Decision (2026-12-23, Joel: build on what is deployed, keep watching): WebMCP is `crosses_documents: none`.

Real harnesses agree. ChatGPT desktop loses a call mid-load with CDP's "Inspected target navigated or closed" (its client evaluates script in the page) and offers no continuation token. Claude desktop has WebMCP switched off; Claude in Chrome has no WebMCP tools. Three things work everywhere, and the model rests on them:

- same-document navigations inside a tool
- answering first, then starting a load
- re-reading tools on the new page

So:

1. A tool ends at a document load, not at a navigation (answer 1).
2. The load may be the tool's last step if the tool answers first. Which caused events load a document comes from an environment assumption (`documents: single` for an SPA, with named exceptions), checked against driven traces; unknown means a load.
3. The in-page executor compiles the plan into IR (answer 3).
4. `crosses_documents` keeps room for `once`; [sightkick-077b](/sightkick/yaks/07/sightkick-077b.md) re-checks monthly.

Detail and the per-caller table are in [the dok](/sightkick/doks/webmcp-environment.md).

#### 2026-12-23T19:02:24Z

*yak-tidy-2212 · kind: move · from: hairy · to: shorn · thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shorn

#### 2026-12-23T19:02:24Z

*yak-tidy-2212 · kind: change · section: none*

No user-facing change.
