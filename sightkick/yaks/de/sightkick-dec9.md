---
id: sightkick-dec9
title: 'Signal-derived WebMCP tools: tools: definitions, compiled signals, result envelope, gating'
status: shaving
type: feature
priority: 2
created: '2026-12-14T20:42:31Z'
parent: sightkick-3abf
depends_on:
- sightkick-147e
- sightkick-c60b
---

Turn signals into the tools an agent calls, replacing the hand-written `.sightkick/` tool layer. Settled with Joel on 2026-12-24 (the notes below hold the discussion and the worked Tack examples).

**The design**

1. **Tool definitions.** A top-level `tools:` section beside the signals it exports (e.g. in Tack's `issue.yaml`), shaped like `checks:`: environment-independent, with an optional `env:`. Each entry: `name`, `signal`, `description`, exposed reads, `offered:`, and hints such as "not safe to retry". An environment that offers tools says `offers: tools` and states its limits (`causes`, `crosses_documents: none`, `documents: single`). Lint reports a tool an offering environment can't perform.
2. **Parameters.** A tool takes the signal's parameters, plus only the reads its definition lists, each named, described, and `required` or `optional` ("the page's first choice is acceptable"). Unlisted reads are picked by the default policy and never become parameters. The result reports every value picked, supplied or not.
3. **Results.** Three outcomes: *done* (with captured values), *not done* (failed before anything was sent; safe to retry), *unknown* (sent, no answer in time). Check the end state first when the supplied reads define it, and answer "already done". Failed constraints say what was found. A call that changes the tools on offer says so in its result (try it; be ready to change course; watch `toolchange` support as the general answer). Expect a lot of iteration on this shape.
4. **Where a tool is offered.** `offered:` names a precondition, by default the route-anchored one derived from the signal's leading `{at:}` (OnIssuePage). The signal's other leading states are call-time requirements with clear errors. A gate on a lasting state an action causes (OnArchivedIssuePage, OnNewIssueDialog) is opt-in only: **the first time Tack wants one, pause and review the design with Joel.** Never gate on server-driven, passing or parameter-bound states. Registration changes only the tools that come or go, after the page settles.
5. **The old tool layer goes.** Nobody uses it; delete the generator's tool/journey path, `ensure_view`, the meta tools and Tack's `tools.yaml` once Tack runs on signal tools.

WebMCP can't carry a call across a document load (`crosses_documents: none`; see the dok webmcp-environment.md), so a tool answers before it loads a new page.

**Slices** are the child yaks. The first target is `PostComment`, `SetProperty` and `SetPropertyInRow` as tools on Tack, checked in ChatGPT.

#### 2026-12-24T13:54:18Z

*yak-tidy-2212*

Picking this up as the next step of the WebMCP epic (Joel, 2026-12-24), now that Tack runs the hand-written tool layer end to end in ChatGPT.

What a dry run shows: with a `webmcp` environment added to a copy of Tack's `environments.yaml` (`causes: [click, hover, focus, blur, input, key, submit]`, `observes:` as test-cli without history and storage), lint is clean. The signals already say what a tool needs:

- `SetProperty(property) → {property (param), label (read)}`
- `PostComment(text) → {text (param), id (result)}`

One wrinkle: `label` is a read (the policy picks the first unchecked option), so the value to set isn't a parameter. A call can supply a read ("a call carries reads back"), so a tool can expose reads as optional parameters that constrain the pick.

Plan, as slices:

1. `webmcp` environment, and an exports list choosing which signals become tools (with descriptions).
2. Compile an exported signal's inverted plan into IR, with symbolic parameters, so the runtime runs it in the page. New runtime pieces: timed waits on states (`within:`), request observation (wrap `fetch`/XHR, match corpus requests compiled into the IR) for `response:` conditions and results, and reads bound from states.
3. Cut at document loads (`crosses_documents: none`, `documents: single`): answer, then act.
4. Register a tool on pages where it can start (its leading `{at: View}` and gating states), which replaces `ensure_view`.
5. Tack's tools from signals; retire its `tools.yaml`; deprecate the tool layer.

#### 2026-12-24T13:54:18Z

*yak-tidy-2212 · kind: ask · needs: human*

asked: needs human

Five decisions before building, each with my lean:

1. **Which signals become tools.** Lean: an explicit list on the `webmcp` environment, each entry naming a signal with a tool name and description (`exports: [{signal: SetProperty, name: set_issue_property, description: ...}]`). The tool budget is per harness, and Tack has hundreds of signals with no descriptions. The alternative, every performable signal, is far too many.
2. **Reads as parameters.** Lean: a tool's parameters are the signal's params plus its reads, the reads optional. A supplied read constrains the pick (`label: "High"` chooses that option); an omitted one is the policy's. Without this, `SetProperty` can't set a chosen value.
3. **What a tool returns.** Lean: its yields and results (`{id}` for PostComment), plus where the page went if it navigated, plus the tools offered next. The tool layer's journey guidance becomes "signals that can start here", per [sightkick-147e](/sightkick/yaks/14/sightkick-147e.md).
4. **Where a tool is offered.** Lean: on pages where it can start, compiled from its leading `{at: View}` and gating states. That replaces `ensure_view`: route match first, the full can-start check later.
5. **The old tool layer.** Lean: keep it working, deprecated, until Tack runs on signal tools. Then remove Tack's `tools.yaml`, and decide the layer's fate with any other users (a downstream product has a `.sightkick/` tool layer of its own).

First slice once agreed: `SetProperty`, `SetPropertyInRow` and `PostComment` as tools on Tack, through the new IR, verified in ChatGPT.

#### 2026-12-24T14:41:20Z

*Joel Webber · kind: answer · needs: agent*

1. While it's currently in its own top-level `tools:` list, I do like the idea of putting it on the webmcp environment. This does helpfully open the door to other tool environments in the future, and if it gets unwieldy at some point, I'm sure we can find a way to refactor it.
2. Still under discussion.
3. Ditto.
4. Agreed, though we have to think carefully through the "gating states" cases. The main concern being that we need to ensure that an agent picks up on changes to the available tools. I can't recall whether that's something we can signal to the page, or if it's only on URL change or whatnot.
5. Nah, you can toss the old tool layer. No one uses this stuff actively, so we're free to change it at will for the time being. Let's take advantage of that before it changes.

#### 2026-12-24T14:47:57Z

*yak-tidy-2212*

Follow-up discussion (2026-12-24), on placement and gating. Decisions 2/3 still open.

**Placement.** Recommend tool definitions as a top-level `tools:` section beside the signals they export (issue.yaml etc.), shaped like `checks:`: environment-independent, with an optional `env:`. An environment that offers tools says so (`offers: tools`) and states its constraints (`causes`, `crosses_documents`, `documents`). Lint reports a tool an offering environment cannot perform. Reasons: a definition now carries name, description, exposed reads, results, retry safety and its gate, which is the app's API rather than a fact about a channel; several tool environments (WebMCP, an MCP server, computer use) would otherwise copy it; and environments.yaml stays capabilities plus bindings. This revisits Joel's answer to 1; asked.

**Gating.** What a page can do: register/abort a tool (Chrome fires `toolchange`). Whether an agent notices is the harness's business. Evidence: ChatGPT picked up Tack's per-route tool swaps and late registrations, and re-fetched when a held registration went stale. No harness is known to react to `toolchange` mid-turn. The one channel every agent reads is a tool result.

Tiers, with Tack's preconditions as the vocabulary (they are already named, stable, route-anchored states with `extends:` and captures):
1. Route-anchored (OnIssuePage, OnTeamIssues, OnCycle): safe; changes with the URL. Default gate, derived from the signal's leading `{at:}`.
2. Changed only by a deliberate action and persisting (OnArchivedIssuePage, OnNewIssueDialog): usable when opted in, if the tool that changes it reports the new tool set in its result.
3. Changed by the server on its own clock (OnAwaitingSessionPage): not a gate; a call-time requirement with a structured error.
4. Transient or parameter-bound (OnOpenPicker, focus, busy, `within:` states, IssueRow[issue=$issue]): never a gate; steps or call-time checks.

So two levels: `offered:` (registration; a precondition, default the route one) and call-time requirements (the rest of the signal's leading states), failing with what was found. Runtime defect found: refresh() re-registers every tool on each path change, filed as [sightkick-bacb](/sightkick/yaks/ba/sightkick-bacb.md).

#### 2026-12-28T14:50:09Z

*yak-tidy-2212*

Joel, 2026-12-24: (a) tool definitions go in a top-level `tools:` section beside the signals they export, shaped like `checks:` (optional `env:`); an environment declares `offers: tools` and its constraints. Supersedes the earlier answer to 1. (b) Gating: route-anchored preconditions by default. Tier 2 (a lasting state an action causes, e.g. OnArchivedIssuePage, OnNewIssueDialog) is allowed only by opt-in, and **the first time a Tack tool wants a tier-2 gate, stop and review the design with Joel before committing to it.** Decisions 2 (reads as parameters) and 3 (results) remain open.

#### 2026-12-28T18:23:06Z

*yak-tidy-2212 · kind: pickup*

picked up

#### 2026-12-28T18:23:07Z

*yak-tidy-2212*

Joel, 2026-12-24: decisions 2 and 3 accepted as restated in the thread (now in the description). On announcing tool-list changes in results: try it, be prepared to shift gears, and hope to rely on `toolchange` eventually. Split into child slices.

#### 2026-12-28T19:34:12Z

*yak-tidy-2212 · kind: move · from: hairy · to: shaving · child: sightkick-2473 · thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shaving
