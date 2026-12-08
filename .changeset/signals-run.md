---
"@sightmap/sightkick": minor
---

Add `sightkick signals run <app-dir> <signal> [--param k=v ...] [--env test-cli] [--url BASE] [--scenario NAME[:args]] [--sightmap BIN] [--json]`. It derives the procedure that performs a signal (parameters from `--param`, reads pinned the same way, policy `first`) and runs it step by step against a running `sightmap browser` session for the app's corpus, as `sightkick call --via cli` does. Caused events go out as `browser click`, `fill`, `keys` and navigations; states are checked with `browser expect` (`within` → `--timeout-ms`, `hold` → `--for`, `after` → `--not-before`) and read with `browser get`; responses, requests and console messages are read from the session daemon's logs, so a response has to come after the step that should cause it. Captures bind from the page and the network and substitute into later queries; scenarios arm through their `arm:` template. It prints a trace (`--json` for the structured one), exits non-zero on failure, and says which element failed and what the page and the network showed.

The sightmap binary is `--sightmap BIN`, else `$SIGHTMAP_BIN`, else `sightmap` on PATH; it needs `browser expect --for/--not-before` and `browser get` (current main, not v0.40). `Load` now holds what `Lint` did first, so lint and the interpreter share one path. A `where:` expression evaluator joins the parser.
