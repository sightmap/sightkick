# WebMCP navigation probe

What does an agent get back from a WebMCP tool whose run navigates? Page A registers one tool per way a UI
navigates, plus `where_am_i`. Point a harness at it, call each tool in turn, and compare what the agent
reports with the log on the page. The log is kept in `sessionStorage`, one line per tool start, tool return
and page arrival, each tagged with an id for the document it ran in.

```sh
node examples/webmcp-nav/serve.mjs          # page A at http://localhost:8711/, page B at /b, and B again on :8712
```

| Tool | What it does |
|---|---|
| `spa_push` | `history.pushState`, the same document |
| `hash_change` | a hash change, the same document |
| `load_and_wait` | loads page B the way a link click does; never returns on its own |
| `load_and_return` | starts loading page B and returns before the load commits |
| `return_then_load` | returns, then loads page B 50 ms later |
| `submit_form` | submits a GET form to page B; never returns on its own |
| `load_cross_origin` | loads page B on the other origin; never returns on its own |
| `continue_to_b` | asks for a continuation token, loads page B, and page B finishes the call |
| `where_am_i` | the page, its document id, the browser's WebMCP surface and the log |
| `registered_at_load`, `registered_after_3s` | registered late (at the load event, and 3 s in): does the harness see tools that arrive after the page has loaded? |

`/schemas` registers one tool per input-schema feature (a required string, an optional one, an enum, an array, an
object with no properties of its own, annotations); `/schemas?only=a,b` registers just those, to find a
schema a harness refuses.

Page B carries a JSON-LD block, because Chrome's built-in agent returns the arrival page's JSON-LD as the
result of a tool that navigated there.

## Callers

- **An agent built into the browser** (Chrome's, ChatGPT's, Opera's): open page A in it and ask it to call
  the tools.
- **A caller in the page** (`sightmap browser mcp call`, the WebMCP inspector, an extension's content
  script) runs in the document the tool navigates away from, so its own context goes with it.
- **A caller that outlives the page**: `/host` loads page A in a frame and calls its tools from the host
  page, as an agent embedded in a page would. Each button shows what the call resolved or rejected with.

## Chrome switches

- `--enable-features=WebMCP` turns native WebMCP on (`chrome://flags/#enable-webmcp-testing`). `sightmap
  browser start` passes it by default.
- `--enable-features=WebMCP,WebMCPContinuations` adds continuation tokens
  (`options.invocation.requestToken()` in a tool, `document.modelContext.resumeTool(token, cb)` on the next
  page). Experimental; there is no `chrome://flags` entry for it.

## Results in Google Chrome 159 (2026-12-23)

Four callers: page script in the navigating page (`sightmap browser mcp call` before sightmap#638, the
inspector, a content script); page script in a host page; the same host with `WebMCPContinuations`; and
Chrome's WebMCP DevTools domain (`WebMCP.invokeTool`, which `sightmap browser mcp call` uses from #638 on).

| Tool | In the page | Host page | Host + continuations | DevTools (`mcp call`) |
|---|---|---|---|---|
| `spa_push`, `hash_change` | result | result | result | result |
| `load_and_return`, `return_then_load` | result | result | result | result |
| `load_and_wait`, `submit_form` | caller destroyed | `AbortError` in ~5 ms | same | **page B's JSON-LD** |
| `load_cross_origin` | caller destroyed | `AbortError` | same | error: "Cannot return tool results after a cross-origin navigation" |
| `continue_to_b` | no token offered | no token offered | **page B's result** | `InvalidStateError: Failed to create continuation token.` |

- The DevTools domain follows a same-origin load the tool caused, as Chrome's built-in agent does (its source
  says so; this probe doesn't drive that agent). It can't mint continuation tokens: in Chromium only the
  built-in agent registers its calls for continuations (`RegisterExternalScriptToolExecution`).
- `WebMCPv2` (the explainer's `window.toolManager`) exposes nothing in Chrome 159.

## Results in desktop harnesses (2026-12-23)

- **ChatGPT desktop:** same-document tools and the answer-first tools return; `load_and_wait`, `submit_form`
  and `load_cross_origin` lose the call ("Inspected target navigated or closed", CDP's own text, so its
  client evaluates script in the page); `continue_to_b` gets no token. After a load it re-reads the new
  page's tools and calls them, on the other origin too.
- **Claude desktop:** no WebMCP in its browser pane (Chrome 156, no `document.modelContext`); the app ships
  support behind a remote flag.
- **Claude in Chrome:** no WebMCP tools; calling the page's tools through page JavaScript behaves like the
  in-page column above.
