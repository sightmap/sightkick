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

| Tool | Caller in the page | Caller in a host page | Host, with `WebMCPContinuations` |
|---|---|---|---|
| `spa_push`, `hash_change` | result | result | result |
| `load_and_return`, `return_then_load` | result (page B loads after) | result | result |
| `load_and_wait`, `submit_form` | caller destroyed, no answer | `AbortError: Tool execution aborted.` within ~5 ms | same |
| `load_cross_origin` | caller destroyed | `AbortError` | same |
| `continue_to_b` | "no continuation token" | "no continuation token" | **page B's result** (`resumed: true`) |

`WebMCPv2` (the explainer's `window.toolManager`) exposes nothing in Chrome 159. Chrome's built-in agent is
not covered here: its source follows a same-origin navigation a tool started and returns page B's JSON-LD,
which only a run in that agent can confirm.
