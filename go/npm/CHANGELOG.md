# @sightmap/sightkick

## 0.10.0

### Minor Changes

- 153a674: An app can keep its design anywhere. A `sightkick.yaml` at the app directory names the tool layer
  and, optionally, the corpus (`sightkick: design/sightkick`, `sightmap: design/sightmap`, paths relative
  to the file), and every command that takes an app directory (`signals lint|run|check|recognize`,
  `build`, `call`, `browser`) reads it. Without the file nothing changes: the `.sightkick/` beside the
  app and the `.sightmap/` beside it are still the default, and a layer's own `corpus:` key still wins.
  The tools that take a corpus directly (`sightmap browser|device`) are handed the resolved directory.
- e2e2464: Read corpora written for sightmap v0.40: the generator now depends on `github.com/sightmap/sightmap/go` v0.40.0 (was v0.32.0).

  Component properties may use the SEP-0017 object form — `extract: { from: dom.text }`, `{ from: dom.attr, path: NAME }`, `{ from: dom.raw_text }`, `{ from: component, path: Child.prop }`, `{ from: component.exists, path: Child }` — as well as the deprecated string forms (`text`, `attr=NAME`, `exists:PATH`, `PATH.prop`, raw CSS descendant selectors), which still compile exactly as before. Both are read through the sightmap library; the IR is unchanged. A directive the IR cannot express yet (`pattern`, `join`, `Name[]` paths, `from: dom.state`) is now a compile error instead of being silently ignored.

- 32de0df: Move the Go module from `generator/` to `go/`, and the `main` package to
  `go/cmd/sightkick/`, so the tree says what it builds: a `sightkick` CLI, not just
  a generator. Building from source changes: `cd generator && go build .` is now
  `cd go && go build ./cmd/sightkick`, and `go run . build <app>` is
  `go run ./cmd/sightkick build <app>`. The Go module is now `sightkick` (was
  `sightkick/generator`). The release archives, binary name and npm packages are
  unchanged.
- ab63cc0: `sightkick signals check APP --capture FILE [--capture FILE ...] [--json]` judges an app's checks
  over **captured sessions** where a person did the driving: a natural experiment. For every check
  it finds each occurrence of what the person did, judges the `given:` where it started, requires
  the `condition:` to have occurred, and judges the drive, `expect:` and `without:`; it reports per
  check the instances found across the captures, how many passed, failed or couldn't be judged and
  why, what each `given:` bound, a failure's evidence, and "no natural instance" (not a failure)
  for a check whose drive or condition never occurred. Exits non-zero only when an instance fails.

  A capture may now carry `coverage`, the intervals in which its `samples` are a complete
  change-driven timeline (what `sightmap browser watch` produces). Over such a capture the
  recognizer reads a state as held from its sample to the next, recognizes `appear:` and `vanish:`
  as transitions between consecutive samples, judges a negated state and a state inside `without:`
  over an interval, and enforces `hold:`. A state the timeline never covered is _unobserved_, never
  a pass, and no edge is inferred across a gap or a replaced document. A capture without
  `coverage` is judged as before. See `docs/capture-format.md`.

- 0df9bf9: Add `sightkick signals check <app-dir> [names...] [--url BASE] [--sightmap BIN] [--json] [--keep-going]`. It runs the checks declared in `.sightkick/*.yaml`: each one clears storage and reloads the app, drives its `drive:` (a signal or a `seq:` of signals, with the check's `with:` and `scenario:`) exactly as `signals run` does, and judges the trace. The driven signals' own expectations are judged by the driver; `expect:` is **recognized** in what the drive did and showed (the actions taken, the network and console logs, and samples of the page), not driven again; and no `without:` signal may match anywhere in the drive. It prints one line per check (`pass`, `fail`, `error`, `xfail`, `xpass`) with the failing element and what was seen, and exits non-zero on a failure or a check it can't judge.

  The matcher is separate from the drive: `Judge` and `Recognize` take a `Record` (events plus samples of the page) and know nothing of where it came from, so a recognizer over a Fullstory capture can build its own record and reuse them. A state is judged only on samples; a state the trace never observed makes the check report `error: can't judge`, never `pass`, and so does anything the matcher doesn't cover yet (`rep:`, `appear:`/`vanish:`, `hold:`, `storage`/`history` states). A check may carry `xfail: WHY` for a known app bug: it reports `xfail` when it fails and `xpass`, which fails the run, when it passes. The rules are in the signals dok (§14).

- cd46cbf: Add `sightkick signals lint <app-dir> --coverage`: a report of what the design leaves unsaid, over the corpus, the signals and the checks. The spec is open-world, so where it is silent a builder invents; each finding names a silence. Findings are warnings (exit zero); `--strict` implies `--coverage` and exits non-zero while any is open. Plain `lint` is unchanged.

  - `unchecked`: a signal no check drives, judges, or reaches through a signal one does.
  - `unpinned`: an `any:` branch the policy never takes and no check performs with an observable effect after it (a planted "Enter doesn't submit" bug passes while the policy clicks), or a `one:` arm no check names through the signal's `branch` yield.
  - `no-failure`: a corpus request no signal observes with a failing status (`response: R[status=500]`, `>=400`, `^=5`, `!=200`).
  - `unordered`: a component read as a list by a checked signal where no checked signal reads its order (`seq`, `before`, `sorted_by`, `same_relative_order`).
  - `unread`: a corpus component, request, view or message, or a property of one, that no signal or check reads. A property read through another's (`TodoItem.text` is `TodoText.text`) counts.

  A finding is excused in the signals file with one top-level list, `out-of-scope:`. An entry names the kind it excuses, one subject or a list, and a required `why:`:

  ```yaml
  out-of-scope:
    - no-failure: [UpdateTodo, DeleteTodo]
      why: a failed toggle or delete is not specified
    - unread: [AddButton.label, TodoListBody]
      why: static copy and a wrapper
  ```

  Entries are resolved like any name (unknown subjects get "did you mean"), and an entry that excuses nothing is itself reported (`stale-scope`). `--json` carries `coverage.findings` and `coverage.outOfScope`. Declared value sets (sightmap-2ff2) have a marked seam in `internal/signals/coverage.go`.

- 2e15ced: Run signals and checks against a native iOS app through `sightmap device`. An environment says
  `platform: ios`; `sightkick signals run --env test-ios` performs a signal in it, and `sightkick signals
check --on test-ios` runs the checks of any environment there, with the same corpus names and the same
  signals. The backend drives with `click`/`fill`/`key`, reads the screen from `snapshot --json` (waiting
  for a state and reading properties are done over the tree, as `device` has no `expect` or `get`), reads
  the app's requests and console from `network list` and `console list` (classifying log lines against the
  corpus's `messages:`), and loads by relaunching the app with its launch query (`fixture`, `fail`,
  `latency`, `scenario`) written to the app's `potemkinParams` default. A check the iOS environment can't
  perform (it names an event the environment doesn't `causes:`, or a scenario it doesn't arm) is reported
  `skip` and never fails the run; so is every style check. An iOS environment that names a viewport is a
  lint error. `device` needs a session started with `sightmap device start --app X.app --probe --detach
--sightmap-dir <corpus>` and an app built with the `get-task-allow` entitlement.
- e7a0966: The signal notation has a `hover:` event: `hover: QUERY` moves the pointer over a component and leaves it there, for what a page shows only while something is hovered (a card's quick-add button). It is a caused event like `click:` (same modifiers, a capture in its query is a parameter, an environment drives it when `hover` is in `causes:`, which an iOS environment may not list), the CLI driver performs it with `sightmap browser hover`, and a capture may carry `hover` actions for recognition. A hover a pattern doesn't name doesn't interrupt a drive or end a span the way another click does. `sightmap browser watch` records no actions, so a recorder adds hovers itself; without them a hover-led signal has no natural instance, never a failure.
- 35ba0d5: Add `sightkick signals lint <app-dir> [--json]`, which reads the signal notation: the `signals:`, `scenarios:`, `environments:` and `checks:` in every `.sightkick/*.yaml`. Nothing runs signals yet; lint parses them into a typed AST, resolves every name (components, properties, views, requests, request properties, signals, scenarios, environments) against the sightmap corpus with "did you mean" hints, and reports reference cycles, unknown keys and malformed shapes with file, line and path. For each signal it lists the captures (parameter, result, read or list) and its yields, and for each environment whether the signal can be recognized and inverted, and why not. It also checks that each check's `drive:` binds only parameters and that its signals, environment and scenarios are declared. It needs no `tools:`, and `build` is unchanged; the tool manifest and the signals can share a `.sightkick/` directory.

  `where:` has a fixed, total set of built-ins: `trim`, `lower`, `len`, `==`, `!=`, `<`, `<=`, `>`, `>=`, `and`, `or`, `not`, and the list predicates `seq`, `set`, `count`, `sorted_by`, `before`, `same_relative_order`. A negated state is `state: QUERY` with `negate: true`.

- 5f48a0d: Signals checks gain **preconditions**, **conditions** and per-environment **bindings**, and lose
  fixtures and scenarios. sightkick says what must hold before a check drives and which fault it runs
  under; the app says how to get there, and sightkick verifies the binding did its job.

  ```yaml
  preconditions:
    - name: HasOpenTodo
      extends: OnList
      holds: [{ state: "TodoItem[completed=false][id=$id]" }] # `at:` for a view, `negate: true`
      yields: { id: $id }
  conditions:
    - name: fail
      params: [request]
      observed: { response: "{{request}}[status>=500]" }
  checks:
    - name: toggle-fails
      given: HasOpenTodo # its captures are in scope below
      condition: { fail: { request: UpdateTodo } }
      drive: { signal: ToggleFails, with: { id: $id } }
      expect: { state: "TodoItem[id=$id]" } # `expect:` and `without:` take inline patterns
  environments:
    test-cli:
      establish: { HasOpenTodo: { url: "/?fixture=seed" } }
      condition: { fail: { url: "?fail={{path(request)}}" } } # url, http, launch, procedure, driver
  ```

  - A test runs the environment's binding, then **verifies** `holds:` ("precondition not met") and,
    after the drive, that the condition's `observed:` is in the record ("condition not met"). Both are
    errors, never fails, so a hook that silently stopped working can't make a check pass.
  - Bindings: `url:`, `http:`, `launch:` (device launch parameters), `procedure:` (signals through the
    app's own UI, from another precondition) and `driver:` (request interception through
    `sightmap browser intercept`; an older sightmap reports "not supported by this sightmap").
    `{{path(request)}}` is the corpus route of a request, `{{method(request)}}` its method.
  - Recognition: `given:` is recognized at the start of the drive's span, and a span counts only if the
    condition's `observed:` occurs in it. `signals recognize` reports each check as a natural
    experiment.
  - Lint prints a per-check, per-environment runnability table (`test`, `test (procedure)`,
    `test (driver)`, `recognize`, `-`), and coverage reports a precondition or condition nothing uses.
  - **Removed:** `fixtures:`, `$fixture.` references, a check's `fixture:`, the fixture coverage
    findings and classification, `scenarios:` and a check's `scenario:`. Using one is an error that
    says what replaced it. `signals run` takes `--given` and `--condition` instead of `--scenario` and
    `--fixture`. Seed data is the app's.
  - The authoring skill documents the file convention: `signals.yaml` (behaviour), `checks.yaml`
    (preconditions, conditions, checks), `environments.yaml` (environments and bindings).

- 8a72b49: Add `sightkick signals recognize <app-dir> (--record FILE | --capture FILE) [signals...] [--json]`: find the app's signals in a recorded session, with no browser and no driving. It reports each signal's matches (the events each spans, its time span, what it yielded) or, for a signal the matcher doesn't cover (`rep:`, `appear:`/`vanish:`, `hold:`, ...), that it is not recognizable and why, never a loose match; a signal whose states the record never sampled is reported as unobserved.

  The input is either a `Record` (the matcher's own input) or a capture: the actions a person took, the session daemon's network and console logs as it returned them, and samples of the page. `signals recognize --watches` prints the reads a recorder must sample. `signals check --json` now includes each check's `record` (drive steps' events, network and console entries, samples, with real timestamps), so a check's run can be recognized again later or replayed.

- 0c975d0: `sightkick signals run --human [--seed N]` acts like a person. It puts a short, varied pause (median 600 ms, 150 ms to 3 s) before every act after the first, and passes `--human --seed N` to each `sightmap browser` input command, so sightmap moves the pointer, scrolls and types like a person within each act. One seed drives both, so a run can be repeated. Web environments only. It needs a sightmap with `browser --human`.
- 881dbfc: Add `sightkick signals run <app-dir> <signal> [--param k=v ...] [--env test-cli] [--url BASE] [--scenario NAME[:args]] [--sightmap BIN] [--json]`. It derives the procedure that performs a signal (parameters from `--param`, reads pinned the same way, policy `first`) and runs it step by step against a running `sightmap browser` session for the app's corpus, as `sightkick call --via cli` does. Caused events go out as `browser click`, `fill`, `keys` and navigations; states are checked with `browser expect` (`within` → `--timeout-ms`, `hold` → `--for`, `after` → `--not-before`) and read with `browser get`; responses, requests and console messages are read from the session daemon's logs, so a response has to come after the step that should cause it. Captures bind from the page and the network and substitute into later queries; scenarios arm through their `arm:` template. It prints a trace (`--json` for the structured one), exits non-zero on failure, and says which element failed and what the page and the network showed.

  The sightmap binary is `--sightmap BIN`, else `$SIGHTMAP_BIN`, else `sightmap` on PATH; it needs `browser expect --for/--not-before` and `browser get` (current main, not v0.40). `Load` now holds what `Lint` did first, so lint and the interpreter share one path. A `where:` expression evaluator joins the parser.

- 146f70d: Signals gain a **style layer**: the look of an app as data, keyed by corpus component names, and
  **viewport environments** to judge it at.

  `.sightkick/style.yaml` (any `.sightkick/*.yaml` works) declares tokens once, the viewports the app
  is judged at, and constraints on components' computed style that refer to the tokens:

  ```yaml
  tokens:
    color: { border: "#e2e8f0", primary: "#2563eb" }
    space: { lg: 24px }
    radius: { lg: 8px }
  viewports:
    desktop:
      { width: 1280, height: 800, style: { TodoApp: { width: 480..560 } } }
    mobile:
      {
        width: 390,
        height: 844,
        style: { TodoApp: { width: "<=$viewport.width" } },
      }
  style:
    TodoApp: { border-radius: $radius.lg, box-shadow: "!=none" }
    TodoInput: { padding-left: $space.lg }
    "FilterButton[pressed=true]": { color: $color.primary }
    ListStatus: { fixture: empty, color: "#94a3b8" } # judged on a named fixture
  rules:
    section-hairlines:
      between: [TodoHeader, TodoInput, TodoListBody, FilterBar]
      width: 1px
      color: $color.border
  ```

  ```yaml
  environments:
    test-mobile: { viewport: mobile, causes: [...], observes: [...] }
  ```

  - A value is compared as the page computes it (colours and lengths by meaning), through
    `sightmap browser expect --prop style:...`; this needs a sightmap with computed-style reads.
    Forms: `V`, `!=V`, `>=N`, `<=N`, `>N`, `<N`, `A..B`, `V~T`. A box field (`width`, `right`, ...) is
    read the same way. `$group.name` is a token, `$viewport.width` / `.height` the viewport's.
  - Each viewport's constraints compile to checks named `style/QUERY@VIEWPORT` (and
    `style/RULE@VIEWPORT`), one per component, that `signals check` runs and reports like any check:
    `--env` selects a viewport's, and a failure says what was wanted and what the page computed. A
    `rules:` hairline between sections passes with the bottom border of the one above or the top
    border of the one below.
  - An environment's `viewport:` is the size `signals check` and `signals run --reset` resize to
    (`sightmap browser tabs resize`, which persists) before loading the page, for its behaviour
    checks too.
  - Lint reads the layer against the corpus (unknown component, token, fixture or viewport, with
    did-you-mean; a non-number in a bound; a viewport no environment runs) and lists the style checks
    in its table. A component the layer doesn't mention is not a finding; a component it constrains
    counts as read for `unread`.
  - A design with no style layer behaves as before.

- 14933de: The style layer can live outside `.sightkick/`. A `style-file:` key in any `.sightkick/*.yaml`
  names the file (a path relative to the `.sightkick/` directory) and `signals lint|check|run` read it
  as one more file of the layer, so an app can keep its look with the rest of its design material
  (`style-file: ../design/style.yaml`) while signals, fixtures and environments stay in the tool layer.
  Without the key nothing changes. An unreadable path is an error (`style.file-missing`).
- 7b066f1: **Removed:** the style layer. `style-file:`, `tokens:`, `viewports:`, `style:` and `rules:` are no
  longer read (using one is an error that says what replaced it), `signals check` no longer
  generates `style/QUERY@viewport` checks, and an environment's `viewport:` no longer names a
  viewport declared in a style file. The look of an app is the app's: its build tooling compiles its
  design data into ordinary checks.

  **Added**, so those checks need nothing special:

  - **Computed predicates** on a component query: `TodoApp[style:border-radius=8px]` (computed CSS) and
    `TodoApp[box:width>=480]` (the element's box). They take `= != >= <= > <`, compare colours, lengths
    and font weights by meaning (`#e2e8f0` is `rgb(226, 232, 240)`, `16` is `16px`), and are judged on
    the settled page in a check's `expect:`.
  - A check with `given:` and `expect:` and **no `drive:`** judges the page as its precondition leaves
    it. Lint's runnability table covers it (`test` in an environment that causes things, `-` in a
    recognition-only one).
  - An environment's `viewport:` is now a size, `{width: 390, height: 844}`; every check run in it
    resizes the browser first.

### Patch Changes

- e7a0966: `sightkick version` (also `--version`, `-v`) prints the version the binary was built with, as `sightmap version` does, so a script can check which sightkick it is running.
- c616a82: `sightkick signals run` and `signals check` accept a relative `--sightmap` path (or `$SIGHTMAP_BIN`), such as `.tools/sightmap`. The driver runs the binary from the app's directory, so a relative path used to fail every check with "fork/exec: no such file or directory"; it is now resolved against the directory the command was run from.
- c52cf33: Pin how a signal says what an uncaught error is. The browser reports an uncaught exception or an
  unhandled rejection at level `exception` and a `console.error` at level `error`, so a signal that
  matched `level == error or level == exception` counted a failure the page had caught and logged as
  a defect. The fix is in the corpus, not the generator: declare the defect once as a `messages:`
  entry (`name: UncaughtException`, `level: EXCEPTION`) and let the signal say
  `match: {message: UncaughtException}`. A test now checks that such a signal trips `without:` on an
  exception and stays quiet over a handled `console.error`. No change to the generator's behaviour.
- d053c05: Fix `sightkick signals check` (and `signals run`) flaking under load. A state with no `within:` that followed a response, a click or a key was read once, so on a busy machine the read could beat the app's render (the footer still showed the old count). Every state is now waited for, bounded by the driver's default wait (5 s, `--wait-ms`), and passes the moment it holds; an explicit `within:` still bounds it, `after:` and `hold:` keep their meaning, and a negated state waits for the negation. A state that never holds still fails when the bound runs out. The recognizer gives an untimed state the same 5 s window over the samples instead of judging it on the first sample, and a check's record is now sealed only once the app has stopped talking (no unanswered request the corpus names, 250 ms of quiet) as well as stopped changing, so a drive that ends on a response no longer records the page before the reload that follows it. The rule is in the signals dok (§13, §14).

## 0.9.1

### Patch Changes

- f96b44a: runtime: dispatch a faithful pointer-click sequence so press-gated widgets actually actuate.

  The lean click (bare `pointerdown`/`mousedown`/`pointerup`/`mouseup` + `target.click()`, with a virtual-looking zero-size pointer) could not drive widgets that arm their press on a real cursor arriving — notably react-aria `usePress` controls like JetBlue's fare calendar and the checkout `jb-select` dropdowns. `dispatchPointerClick` now emits the full sequence a real click produces: the cursor arrives (`pointerover`/`enter`/`move`), the element is pressed, **focused**, then released, and every pointer event carries real geometry (`width`/`height`/`pressure`) so react-aria treats it as a genuine (not assistive/virtual) pointer. The `focus()` is also the actual trigger for focus-gated overlays once the page holds focus (paired with the sightmap-side focus emulation). Verified end-to-end on JetBlue: `select_fare`, `set_passenger` (Title/Gender), and `set_dob` (three dropdowns) all commit via the runtime.

- f96b44a: runtime: interrupt/timeout/no-element messages now interpolate params, so an agent sees the RESOLVED selector it actually searched for (e.g. `code="JFK"`, `tier="ZZZ"`) instead of the raw authored placeholder (`code="{{origin}}"`). A raw placeholder in a timeout reason misled agents into permuting the argument value when the argument was never the problem. `exec_actions` and `get_fragments` also now return a structured error envelope for any unexpected throw (e.g. a step racing a navigation teardown) instead of a null result + surfaced TypeError. And view-scoped tools are registered against the live `document.modelContext` (the same context the always-on meta tools use) rather than the boot-captured reference, so a WebMCP client resolving a tool from `getTools()` and passing it back to `executeTool` sees one consistent registration context.

## 0.9.0

### Minor Changes

- 436b57a: Expose the resumable executor as always-on WebMCP tools, and carry corpus vocabulary into fragments.

  **exec_actions + get_fragments (fallback surface).** Two always-on WebMCP tools now register alongside the view-scoped tools. `get_fragments` lists the action fragments available on the current view — each a pluckable `{id, tool, op, label, uses}`. `exec_actions` runs an agent-composed list of those fragment ids resumably: it consumes fragment **references** (not raw compiled steps), so raw selectors/URLs never cross the tool boundary; on an interruption (an unexpected modal, a missing field) it stops instead of hanging and returns the reason plus the **remaining fragment refs**, which the agent re-submits to resume. Registration dedups against the shared native registry (`getTools()`) so the tools appear exactly once even when the bundle boots in several execution contexts (Angular/Zone SPAs).

  **Semantic fragment targets.** The generator now carries each step's corpus-vocabulary target into the IR (`Step.target`): the source compquery for a query step (`FormField[label*="First" i] FieldInput`), the destination view name for navigate/goto/waitFor-view (a `goto` deep link resolves to its view), the key for keypress. Fragment labels and the execActions tail/interrupt projection render this instead of reconstructing raw locators, so an agent composes and reads in component/view names. It is label/provenance only — the runtime still selects via the compiled query, so the IR firewall holds.

### Patch Changes

- cbd35bf: get_fragments: return the current view's base set plus a 1-hop guidance horizon, tiered by distance.

  Previously get_fragments returned only the tools offered on the current view. It now also includes the immediate next step — the tools one navigation away, reached via the current view's tools' guidance graph — so an agent can pre-compose across a navigation instead of hitting a hard cut at the view boundary. Each fragment is tagged with `view` (its owning tool's view) and `distance` (0 = current view, 1 = one hop away). Reachability rides the per-tool `guidance` (Suggestion[]) only and stops at one hop deliberately; deeper is journey territory.

- a73dbb5: Fix persisted (document_start) runtime injection so tools survive a full page reload on an SPA.

  The persisted runtime script re-fires at `document_start` on every navigation, before the SPA has bootstrapped and before the WebMCP native surface (`document.modelContext`) exists. Booting there either polyfilled `document.modelContext` and registered tools onto the polyfill — so a reloaded page had a native surface but no tools — or, once it waited for the native surface, registered mid-bootstrap and crashed the renderer (`RESULT_CODE_KILLED_BAD_MESSAGE`) on Angular/Zone pages like JetBlue.

  A new readiness gate (`whenBootable`) defers auto-boot: a live inject or a direct install into an already-loaded document boots synchronously (the known-safe timing, unchanged), while a `document_start` re-injection waits for the document to finish loading and, on a native page, for the native surface to appear, then a short settle before registering. The launcher now sets `window.__sightkick_ir` before the bundle instead of appending `window.__sightkick.load(ir)`, since the deferred boot means the global isn't defined yet when a trailing line would run.

## 0.8.0

### Minor Changes

- b80c5e5: Desugar signal completion predicates into IR waits.

  Add a `wait_for {signal: name}` form and a step-level `then:` post-condition. Both reference a corpus signal (the SEP-0007 state-signal subset — a named boolean over a component's presence or a view's route) and desugar into an ordinary `waitFor` step: a component ref becomes a present-wait on the component's selectors, a view ref a route-wait. Resolution runs against the whole corpus (`Corpus.ResolveSignal`), so a post-condition may name a subject in the destination view, outside the tool's `ensure_view` scope (the common click-continue → wait-for-next-view case). A step with `then:` completes only once the named signal holds, not merely when the action dispatched. The runtime is unchanged — these desugar to query/route waits it already runs.

## 0.7.0

### Minor Changes

- 2c10d22: Support the `raw_text` extract mode (SEP-0013).

  The generator now compiles `extract: raw_text` to a first-class extractor kind — previously it fell through to a bogus raw-CSS fallback (`within: "raw_text"`), so `--via webmcp` silently failed. The runtime reads `raw_text` as the node's **own literal text** (the concatenation of its direct text-node children, whitespace-normalized) — never the accessibility name and never `innerText`. This mirrors the sightmap lib's offline `node.RawText`, so a `raw_text` predicate matches identically offline and at runtime.

  Verified live on jetblue.com: `select_fare` now resolves `SubFare[tier="Main"]` — a fare-tile heading whose accessibility name welds in a CSS `::after` "Most popular" badge — and commits the leg (was a silent timeout).

### Patch Changes

- 5112839: Fix the runtime click hanging forever when `requestAnimationFrame` is starved.

  `clickElement`'s hit-test settle loop (added to commit below-the-fold dropdown options) awaited the next animation frame, and its 300ms wall-clock deadline was only checked _between_ frames. So when rAF stops firing — a backgrounded/throttled tab, or a wedged SPA renderer that has stopped painting — the `await` never resolved and the whole tool promise hung indefinitely (every other step is bounded, so this was the sole unbounded path).

  `nextFrame()` now races rAF against a short timer, so the settle loop keeps turning and honors its deadline (falling back to node dispatch) even when no frame ever fires. When rAF is healthy it still wins the race, so the settle fast-path is unchanged.

  Surfaced driving jetblue checkout: `set_passenger` hung in the Title option click while `requestAnimationFrame` fired 0× in 2s.

- 5112839: Fix `sightkick browser --webmcp` naming Chrome flags that aren't real. It forced
  `--enable-blink-features=ModelContext,ModelContextTesting` and
  `--enable-features=DevToolsWebMCPSupport`; neither is a Chromium feature, so Chrome
  silently ignores them. The path still reached native WebMCP in practice because the
  managed Chrome for Testing enables the feature by default — which is exactly why the
  bogus flags went unnoticed. `--webmcp` now passes the real switch,
  `--enable-features=WebMCPTesting` (the command-line form of
  `chrome://flags/#enable-webmcp-testing`): correct on its own, and required if the
  session runs against Google Chrome stable rather than the managed CfT. The
  `sightkick-debug` skill and the vendored inspector `NOTES.md` are corrected to
  match. See sightmap/sightmap#413.

## 0.6.0

### Minor Changes

- 373da18: Optional/skippable tool steps, so a grouped tool can carry optional fields
  (e.g. `set_passenger(title?, middleName?, …)`). A step is **auto-skipped** when
  any `{{param}}` it interpolates is absent from the call args (an omitted optional
  param — required params are guaranteed present by the tool's input schema). An
  omitted param is distinct from an explicit empty string, which is a real value
  and does not skip. An explicit step-level `when: "{{param}}"` guard skips the
  step when the interpolated value is empty, for a step that gates on a param it
  doesn't otherwise reference. Spans the generator (`when` on `StepBody`/`Step`,
  compiled + validated into the IR) and the runtime (skip logic in the executor).
  The `sightkick-authoring` skill gains guidance on grouping tools by meaning with
  typed, optionally-required params, two-click custom dropdowns, and ordering
  dependent fields.
- e45f9b3: `sightkick outline`/`sightkick explain` — a cheap, offline discovery surface for resolving a
  Gherkin scenario into a plan, so an agent no longer reads the full compiled IR (mostly runtime
  DOM-addressing detail) or the raw YAML corpus just to see what tools and journeys exist. `outline`
  prints journeys (name, description, ordered tool names — the first artifact that surfaces a
  journey's `description` at all) plus every tool's one-line summary, grouped by view; `explain`
  fills in full plan-time detail (description, params, `ensure_view`, returns shape) for a subset
  named by tool name and/or repeatable `--journey`/`--view` flags, which union rather than
  intersect. Both support `--json` with a stable, tiered field shape. Neither adds an IR field or
  changes `build`'s output — stored plans hash `sightkick build`'s stdout, so that stays untouched.
  Aligned to sightmap's own CLI conventions: tiering by separate command (not a `--detail` flag),
  `--json` as a boolean opt-in, unresolvable names erroring with a candidate list. See
  `docs/scenario-testing.md` §6.1.

### Patch Changes

- 61c5d51: `sightkick browser` now clears any script it previously persisted before
  injecting the runtime + IR, so a rebuilt runtime **replaces** the old one
  instead of stacking on top of it. Previously each run (especially with
  `--no-start`) added another persisted injection; on the next reload the daemon
  re-fired them all in document order, so an older runtime generation could
  re-register _after_ the freshly built one and silently clobber it — a
  convincing false negative while iterating on the runtime. Clearing is
  best-effort: with no session (or if inject is unsupported) it is a no-op.
- 92aa823: Fix `compile.query-ref` failing with `Available: (none)` for a tool that omits
  `ensure_view` (sightkick#9). An ensure_view-less tool is not scoped to a route,
  so it now resolves component names against the **whole corpus** — every view's
  components plus globals — instead of globals only. Previously `view == nil`
  dropped every view-scoped component from the candidate set, so a query over a
  component that `sightmap validate` accepted still failed to compile unless you
  added a redundant `ensure_view`. `ensure_view` is now genuinely optional: set it
  to scope resolution to one view (disambiguating same-named components) and to
  route-scope the tool at runtime; omit it to resolve corpus-wide. Behavior when a
  view IS named is unchanged. The `sightkick-authoring` skill doc is updated to
  match.
- eed1049: Runtime `clickElement` now dispatches at the hit-tested element rather than the
  resolved node. A real click lands on the topmost element at the target's
  coordinates — often an inner child (e.g. `jb-select-option > div.body`) where the
  handler lives — so a synthetic sequence dispatched on the resolved ancestor
  never reached it and silently no-opped. `clickElement` now scrolls the target
  into view and is `async`: it retries across animation frames until
  `document.elementFromPoint` at the target's center resolves into the target's own
  subtree, then dispatches there (falling back to the node on budget expiry). This
  fixes custom dropdown options that failed to commit, including below-the-fold
  options where an immediate hit-test raced the post-scroll paint. Unblocks driving
  custom `<select>`-style components with the same two clicks a user makes.

## 0.5.0

### Minor Changes

- 1eecdfd: `sightkick browser --webmcp` now auto-loads the WebMCP inspector extension (an
  in-browser client that reads the tools sightkick registers on
  `document.modelContext`), alongside sightmap's overlay — no more manual
  `--extensions`. The inspector is vendored from its upstream source
  (`beaufortfrancois/model-context-tool-inspector`, Apache-2.0) via
  `npm run vendor-inspector` and embedded in the CLI. Pass `--no-inspector` for the
  native surface without it; any explicit `--extensions` are merged in.

## 0.4.0

### Minor Changes

- 9ebad83: Add `sightkick browser <corpus-dir>` — a one-command wrapper for the debug/drive
  loop. It builds the IR, starts a sightmap browser session (auto-opening the
  corpus's home-view URL unless `--url`; `--webmcp` adds the native-modelContext
  blink flags; `--profile`/`--cdp-port`/`--extensions`/`--chrome-flag` pass through
  to sightmap), and persist-injects the runtime + IR so the tools register on the
  page and survive navigations. Runs sightmap from the corpus dir so the session
  lands in its `.sightmap/` (discoverable + avoids the sessionless-fallback
  footgun); `--no-start` injects into an already-running session. The
  `sightkick-debug` skill documents it as the quick-start path. Requires the
  `sightmap` CLI on PATH.
- 6c9a46d: `sightkick call --via webmcp` now drives the tool through the sightmap CLI's own
  WebMCP driver (`sightmap browser mcp call`) instead of a baked-in `executeTool`
  implementation. That CLI command speaks the standard `document.modelContext`
  surface and owns the native-vs-polyfill argument and result differences, so
  sightkick no longer duplicates that handling (and no longer reaches for the
  runtime's private `window.__sightkick.call` global) — `--via webmcp` now genuinely
  exercises the standard-surface contract a real WebMCP client depends on.
  sightkick still unwraps the returned `CallToolResult` envelope into the runtime's
  typed `ToolResult`.

  Requires the sightmap CLI to provide `browser mcp call` with native-argument
  serialization (sightmap >= 0.31.x including that fix).

- bca9553: The tool layer moves from a single `webmcp.tools.yaml` file to a `.sightkick/`
  directory (a sibling of the corpus's `.sightmap/`). Every `*.yaml` file inside is
  merged into one manifest — tools and journeys concatenated, no dependencies
  between files — so a large tool layer can be split however helps (e.g. one file
  per view). `corpus:` now defaults to the sibling `../.sightmap` and `name:` to the
  app dir's name, so both are usually omitted. `sightkick build/browser/call` accept
  an app dir (or a `.sightkick` dir) as before. No migration path: rename your
  `webmcp.tools.yaml` to `.sightkick/tools.yaml` and drop the `corpus:` line.

## 0.3.0

### Minor Changes

- 39c6c0e: Add the `sightkick-authoring` skill, which documents the `webmcp.tools.yaml`
  grammar (tools, steps, `returns` value/list, guards, params, component queries,
  and journeys) with a worked example — so the manifest is authorable from the
  installed skills alone, without reading the repo's examples. Also: `sightkick
build --help` (and `-h`/top-level help) now print usage instead of erroring on a
  missing file, and the `sightkick-debug` skill documents `window.__sightkick.call`
  as the reliable scripted drive path (with the native-`document.modelContext`
  caveat) and cross-links the new authoring skill.

## 0.2.0

### Minor Changes

- ad1e7ce: Add `sightkick runtime [-o file.js]`, which emits the runtime bundle embedded in
  the binary — the payload injected into a live page (`window.__sightkick.load(ir)`)
  to register the compiled tools. This makes the debug/inject loop work from the
  installed CLI alone, with no repo checkout: `sightkick runtime -o rt.js` +
  `sightkick build <corpus> -o ir.json`, then inject both via `sightmap browser`.
  The `sightkick-debug` skill is updated to use it.

## 0.1.0

### Minor Changes

- b3d928e: First public release. Ships the sightkick generator CLI (compile a
  `webmcp.tools.yaml` + `.sightmap` corpus into WebMCP tool IR) and the
  `sightkick-debug` agent skill, installable via `sightkick skills install`
  (which also pulls in the supporting sightmap skills). The runtime is injected
  into a live page for debugging via `sightmap browser` — no bespoke browser
  extension.
