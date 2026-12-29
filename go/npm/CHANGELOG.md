# @sightmap/sightkick

## 0.11.0

### Minor Changes

- f58128e: Recognition judges a state or list whose query has a **capture on a component above the last**
  (`{list: 'TodoItem[group=$group] TodoIcon', field: name}`) once an earlier step has bound it. The
  sample holds every `TodoIcon` with the properties of the row it is in (sightmap's
  `Component.property` field, `TodoItem.group`), and the matcher applies the ancestor's predicates,
  literal ones too, with the captures bound by then, binding the unbound ones. Needs a sightmap with
  `browser get --props Row.prop`; a sample that carries no such property says so instead of listing
  nothing. Still refused, with the reason named: an index (`#N`) with a capture above the last, a
  computed read (`style:`, `box:`) on such a component, and two components of one name above the last.
- 1cf5e6c: `at: View[prop=…]` on a view property the page's URL doesn't hold is a lint error at load (`resolve.at-property`). The URL holds a route parameter (unless a `url.path` property renames it), a `url.path` property and a `url.query` property; anything else (such as a route parameter that a `url.path` property renamed) was never compared or waited for, so `at: 'Item[id=a]'` passed on any page of the view and `at: 'Item[id=$x]'` left `$x` unbound. That is a static fact about the corpus, so it is refused where the state is written, in a signal, a drive, an `expect:` and a precondition's `holds:`. The driver fails such a state, should one get past lint, instead of skipping the property.
- 2957269: Lint checks a call-site `yields:` the way it checks a `with:`: every key must be a yield of the callee (`yields.unknown`, with a did-you-mean from the callee's yields). `signal: ClickWithCount, yields: {nn: $n}` is an error naming the nearest yield; a key that is a parameter or a read the callee's own `yields:` leaves out says what it is instead. It covers a signal's calls and a check's `drive:` steps; `with:` is unchanged.

  In a check's drive, a step's `yields:` is judged as the runner treats it: what the callee yields (a result, an explicit yield, a read nothing has bound) binds the capture, but a parameter the callee's `yields:` doesn't list (or a name it points at a different capture), or a read the capture already has a value for, is an input the call is pinned by, so the capture must be in scope (an unbound `$x` no longer slips into scope). A literal in a drive's `yields:` is held to the same rule as `with:`: a result can't be set to one (the expectation belongs in `expect:`).

- 86f291f: `sightkick signals check` can run part of an app's checks: `--file todo.yaml` (the checks declared in that `.sightkick/` file), `--match 'style/*on lists*'` (a name pattern; `*` matches any run of characters), both repeatable, and `--shard I/N` (every N-th of the selection, so N runs cover it once between them, for judging in parallel browser sessions). They narrow together with `--env` and the `[names...]`; a selection that the filters leave empty is an error rather than a pass (a valid shard of a small selection can be empty, and succeeds without starting a browser or device session). `--shard` takes exactly `I/N`; trailing text such as `1/2/3` is rejected.
- bcea01e: `click: QUERY` takes `at: {x: 0.05, y: 0.95}`, a point in the element's box as fractions of its width and height from the top left (0 to 1), for an element whose center is covered: a full-window backdrop under a centred card. The CLI driver reads the element's box (`browser get --props left,top,width,height`) and clicks the point with `sightmap browser click --x --y`, which are absolute viewport pixels, whatever is there. Recognition treats the click as a click on the element, wherever it landed. A device environment can't run it (lint says so).

  The point is a whole pixel inside the element's box: a box that begins part-way into a pixel (a flex layout, a transform) is clicked at its first whole pixel, not on the neighbour, and a box with no whole pixel in it fails the step saying so. Point clicks need sightmap CLI v0.41.0 or newer (it reports `left`, `top`, `width` and `height`); an older one fails with that said.

  The box is read just before the click, so a target that is still animating in can move in between and the click lands on its old position (a plain `click:` finds the element at click time). Give a step that uses `at:` a `gate:` on a state that holds once the page has settled.

- 9098d4b: Component predicates take `!=`, `>=`, `<=`, `>` and `<` as well as `=`, `^=` and `*=`, as response predicates already did (`TodoItem[state_type!=canceled]`, `ItemCount[count>=2]`), in states, list states, clicks and the other component queries a signal writes, and in recognition over a record. A missing property satisfies only `!=` (and not `!=""`: sightmap omits an empty property); `!=` is the negation of `=`, and the orderings compare as numbers when both sides are plain decimal numbers (integers exactly) and as strings otherwise, so ISO dates order. Recognition asks sightmap's own query, so a recorded run and the live page read a predicate the same way. A capture under one of them reads (including one bound by an earlier click) and can't bind. sightkick's own tool manifests refuse them (the in-page runtime knows only `=`, `^=`, `*=`). Needs a sightmap whose query grammar has them.
- e7bd87b: A `driver:` condition binding takes `nth: N` (from 1): only the Nth matching request is intercepted, the earlier ones go through untouched. `driver: {intercept: '{{request}}', status: 500, nth: 2}` refuses the second call, so a check can let a save through and refuse its retry, which is the same request. It runs as `sightmap browser intercept add REQUEST --skip N-1 --times 1` (needs a sightmap with `--skip`); lint checks `nth` is a whole number from 1, and a templated `nth` is checked when the check is set up.
- 4a28579: An environment can `extends: OTHER`. It inherits the parent's `establish:` and `condition:` bindings, adds its own, and a binding it writes under the same name replaces the parent's. `causes:`, `observes:`, `viewport:` and `platform:` are inherited unless the child sets them, and then the child's value replaces the parent's whole. Environments chain, and lint and the runner see the resolved environment. An unknown parent (with a did-you-mean) or a cycle is a lint error (`env.extends-unknown`, `env.extends-cycle`); an inherited binding is checked once, not again in each child, except where the child changes the platform it is read on (a procedure binding is read again in each child, since its `from:` chain runs in the child's bindings, but what is wrong with it in itself is still reported once).

  `extends: ""` is a lint error (`env.extends-empty`) rather than a silent "no parent", and an environment whose parent chain fails (a cycle, or a parent that isn't declared) inherits nothing from it, so the fields it ends up with don't depend on declaration order and no secondary errors follow from a half-merge.

- 34788ab: An `establish:` binding may carry `yields:`, values the app knows and no page state shows: `HasItem: {url: '/items/ITEM-77?fixture=seed', yields: {id: ITEM-77}}`. A precondition yields it like any capture (`yields: {id: $id}`) when no state binds `$id`; every environment that establishes the precondition must then say it, and a check given the precondition reads `$id` as usual. A yield a state shows can't also be supplied. A check that reads a supplied value can't be recognized in a captured session (lint says so under the table, and `signals recognize` refuses it).

  Only the given precondition's own binding-supplied yields reach the check: a procedure's source binding can carry yields of its own, and those neither replace a value the target's states read off the page nor hand the check a name the target never declared. Lint counts the chain's yields by the same rule.

- f39fe1c: A check's `expect:` is **watched for as long as it says the app may take**. The settle that ends a drive stops at two equal reads and 250 ms of network quiet, which can fall between two things the app does (it asks the server five times, a second apart, and shows its answer after the fifth). The checker now goes on sampling, counted from the end of the drive, until the time the expectation allows has run out or the expectation already holds in what it has recorded, whichever is first. That time is the sum of a sequence's `within:` windows (each runs from the element before it), the longest arm of a `one:` or `any:`, and the last poll lands on the deadline instead of stopping short of it. A check with no `within:` settles as before.

  A pattern with **no events whose states carry `within:` or `after:`** is a sequence in time and is read as one: from the first instant every query it watches has been read, each state waited for from the one before. It used to be a conjunction on the settled page (`loading` within 1s, then `none` within 8s asked for both at once), which no page satisfies. For a check, that sequence starts at the end of the drive, not at the first read the sampler took while the drive ran; a standalone recognition (a capture) keeps starting at the first read. A state-only pattern with no timing is unchanged.

- d5c7308: `focus: QUERY` and `blur: QUERY` are caused events: the driver gives the element keyboard focus (`sightmap browser focus`), or moves focus off it (`browser blur`), after the usual wait for it to be actionable. A record carries them as actions, so they are recognized like a click, and a capture (`docs/capture-format.md`) may carry `focus` and `blur` actions. An environment lists them under `causes:` / `observes:`; a device environment can't move focus. Where the focus _is_ is a component property: sightmap's `dom.state: focused` (a corpus declares `focused` and a state says `Field[focused=true]`). A state written right before one is read at the instant of the action, as before a click, and a navigation the page made on its own just before it is recorded before it.
- 1425674: The CLI driver observes **history state**. `{history: replaced}` / `{history: pushed}` is checked while
  driving: before a signal that reads one, the driver registers a script with the session
  (`sightmap browser inject --persist`) that, from the start of every document, keeps the Navigation
  API's account of the most recent navigation (`push`, `replace`, `reload`, `traverse`). A redirect
  after a load is therefore the most recent navigation, and a signal can say that Back never returns to
  the page that redirected. An environment that drives through `sightmap browser` lists `history` in
  `observes:` and lint stops reporting the state as unobservable there.

  The watcher is registered once per browser session, not once per run: the daemon keeps a persisted script, so every `signals check` against a long-lived session would otherwise add another copy that runs at every document. A run registers the watcher unless the session lists a persisted script and the page shows the watcher's marker (the variable it keeps the last navigation in); a page that kept the marker after `sightkick browser` cleared the session's scripts is not taken for a registration. The watcher is idempotent, so a probe that can't tell costs one more no-op run per document, never a missing observation.

  A page the watcher never saw has no navigation to report, and a history check fails on it in either polarity: `negate: true` does not pass for want of an observation. That includes a page the watcher joined late (loaded before the driver began watching, without a `navigate:` first): only a document the watcher runs in from its start is read as a push, however it was loaded.

  `hold:` and `after:` work on a history state: `{history: replaced, negate: true}` with `hold: 1s` says the entry stays unreplaced for a second. Without `hold:`, a negated history check asserts the state at the first read, which is the page as loaded, so a redirect that comes later does not fail it. A read that fails while a redirect replaces the document is tried again, and its error is reported only if the wait ends on it.

- e22fb17: A precondition's `holds:` items take a `where:`, like any state: `- state: 'Team[id=$team]'` with `where: $team != $primary`, or `- {list: Project, field: team, as: $teams}` with `where: count($teams) > 1`. The state holds when some match satisfies its captures and the `where:` together (the first such match binds, as for a capture without one); a precondition whose `where:` nothing satisfies is "precondition not met", and `given:` is recognized the same way at the start of a span. Lint checks the `where:` against what the states before it bind.

  A negated state (`negate: true`) holds when nothing matches, so it can't carry a `where:`: lint refuses the combination (`state.negate-where`) instead of the live check and the recorded check each reading it their own way.

  A `where:` on an `at:` item is judged too, in a precondition, a drive or an `expect:`: the live check used to skip it, so it passed where a recorded session would be rejected.

- 1cf5e6c: An iOS environment (`platform: ios`) that lists `focus` or `blur` in `causes:` is a resolve error (`resolve.platform-focus`, `resolve.platform-blur`), as listing `hover` already is: a device can't move keyboard focus. The environment used to be accepted and each check that drove focus was flagged as unable to run, one report at a time. The authoring skill says so.
- c971662: **The page a record begins on is a navigation for `{at: VIEW}`.** A check whose `given:` a `url:` binding set up has no navigation of the drive's to say where the page was, so a signal opening with `{at: 'MyList[tab=$tab]'}` couldn't be judged. The record now begins with the page the setup left (`Page().URL`, resolved to a view by the corpus), as a navigate event nobody made: `{at:}` reads it, no `navigate:` matches it and it is not an action of the person's. A capture says the same with a top-level `url`. Navigations the page made itself no longer count as a document being replaced in the coverage rules.
- 1cf5e6c: A signal's `results`, on the signature line of `signals lint` and in `--json`, is now built from its yields whose captures are observed (what a procedure returns, under the names a caller binds them), not from all of its captures. With an explicit `yields:` the old line named captures a caller can't use: `ToggleTodo` yields `{id: $id, completed: $now}`, and `results` said `now`; it now says `completed`. A list of observed values is `name[]`. `params` and `reads` are unchanged.
- f9b80e6: A caused `navigate:` can come at any point of a flow, not only first. The driver loads that view's URL in the running session (carrying the conditions' query, as the first load does), so `navigate: A`, a state, `navigate: B`, a state is driven as written; before, the second navigate was only observed and the run timed out waiting for a URL nobody visited. A `navigate:` is still the page's answer, and only observed, when an action (a click, key, input, `back:`...) was the last thing done before it: `click: Link` then `navigate: View` reads as before. Lint, the planner and the parameter analysis share the one rule (`causedNow`), so the view's route parameters of a later load are parameters, and recognition matches a person's loads against the same elements.

  Lint reads a call from the state the caller is in, as the planner does (a callee's ending state is a transition from each incoming state, not its standalone ending merged by taking the larger): after a click, a signal that reloads leaves the procedure at a load, so a later `navigate:` is the driver's own and its route parameters are parameters. Lint, parameter analysis and the report agree with what the driver performs.

- 1cf5e6c: A negated state (`negate: true`) can't carry a `where:` anywhere a state is written: the parser refuses it (`state.negate-where`) in a signal pattern, a drive and an `expect:` as it already did in a precondition's `holds:`. A negated state holds when nothing matches and binds nothing, so there is no capture for the `where:` to judge, and the driver, recognition and lint would each have read it their own way. A corpus with such a `where:` now fails to load; put the `where:` on a state that holds.
- 1cf5e6c: Recognition refuses a negated state it judged over a sample that never read the bound ancestor's properties, as unobserved (the signal is unjudged), where it used to hold. For `state: 'TodoItem[id=$id] TodoDeleteButton'` with `negate: true`, rows that carry no `TodoItem.id` (a recording from a sightmap that can't read an ancestor's properties) select nothing, which a plain state treats as no match and a negation read as a pass. "Nothing matches" can't be shown by a sample that never read what it would match on, as for any other part of a record the capture doesn't cover. A sample with no rows at all still shows the negation holding.
- 84a97cd: **`hold:` is judged over a record of reads.** It was refused unless the record carried coverage (a `browser watch` timeline), so a driven check could never use it. A driven record is polled, so a hold (positive, or a negated state "not there for 500ms") is judged where the reads over its window are close enough to stand for it. Fewer or sparser reads are _unobserved_, never a pass. Dense records are judged as before.
- c971662: A check's record holds every **navigation the page makes itself**, not only the driver's loads.
  While a check drives, the CLI driver reads the persisted Navigation API watcher's log (`push`,
  `replace`, `traverse`) before it replaces the page and when the drive is over, and records each as
  a `navigate` event with its URL and how the page navigated. `{at: VIEW}` therefore sees an app's
  redirect (`replaceState` after `navigate: Root`) and a tab link's `pushState`: it holds if the page
  was at the view where the state is reached or went there within its wait, and it reads and binds the
  view's route parameters off the URL (`{at: 'ItemList[tab=$tab]'}`), choosing the view by the
  corpus's most-specific-route rule. A navigation the page made is the app's doing, not a person's
  action. A driver's load is stamped when it began, so the redirect during it comes after it. A capture's `navigate` may carry `url` and `history` the same way (`docs/capture-format.md`); one with only a URL is at the view the corpus gives that URL, so `navigate: VIEW` matches it as it does a driven record, and one without a URL says which view, and a state that reads a route parameter is unobserved on it.

  The watcher that keeps the log is registered once per browser session; a session that already holds the previous watcher gets the new one beside it. With a sightmap that has no `browser inject --persist`, a check that keeps a record still runs: the record holds the driver's own loads and acts, with a note that the page's own navigations aren't recorded.

- 91d0e2f: A check's `expect:` can judge **web storage** (`{storage: KEY, path: P, equals: V}`, `absent: true`,
  negated) when its record comes from driving. The checker samples the value with
  `sightmap browser storage get` while the drive runs and once the page has settled (a sample is one
  row, `{value}`, or none for an absence), and the recognizer judges those samples like any state:
  within the state's wait, binding a capture `equals:` names, absence as an observed no-row. The
  driver also waits for a storage state in a signal it drives. A pattern that reads storage is still
  refused for captured sessions (`signals check --capture`): a capture can't see storage, so the check
  has no natural instance there, and a record that holds no read of storage can't judge one.

  The storage name goes to `storage get` after a `--` (so a key that starts with a dash is a key, not a flag), and a drive is settled only when every watched read succeeded in two rounds in a row: a storage that can't be read yet (a navigation) is not an absence.

  When a driven record holds no read of storage, the report says why: a sightmap older than v0.42.0 has no `browser storage get`, a driver such as the device one can't read storage, and the last failed read's error is shown. `hold:` and `after:` work on a storage state in a signal the driver performs, and a read that fails while the page is navigating is tried again rather than ending the wait. A long non-ASCII stored value is shortened between characters, so reports stay valid UTF-8.

- fcbb236: `where:` learns arithmetic (`+`, `-` on numbers: `$after == $before + 1`) and four functions: `contains($s, $t)` (substring, case sensitive; with a list as the first argument, membership), `first($xs)` (the first member, `''` for an empty list) and `disjoint($xs, $ys)` (no member in common; true when either list is empty; the second list may be written out: `disjoint($ids, ['z'])`). All stay total: an operand that isn't a number makes the arithmetic result "not a number", which no comparison holds for, `!=` included. Lint checks the operand types.

  A `-` after `and`, `or` or `not` is a sign, not a subtraction (`$on and -1 < $limit`), and lint refuses an arithmetic string literal that is not a finite number at run time (`'Inf' + 1`, `'NaN' + 1`), by the same check evaluation uses.

  Not a number holds for nothing, as a condition (`$on and $a + 1`) or negated (`not ($a - 1)`) too. Lint refuses `contains()` with a list as its second argument, since it looks for one value and a list would match every string.

### Patch Changes

- c276414: Signal tools: the already check keeps a state and its negation on the same query as two checks.
- c773c9a: `sightkick browser --webmcp` turns native WebMCP on in Google Chrome again: it passes `--enable-features=WebMCP`, the switch current Chrome honours, instead of `WebMCPTesting`, which Chrome 159 ignores. The `sightkick-debug` skill and the inspector's notes say the same.
- 2bfa1f8: The runtime's click works on a button whose centre is an SVG icon. It dispatched the press sequence on the deepest element at the target's centre and then called `.click()` on it, which an SVG node doesn't have, so the tool failed with `target.click is not a function`. It now dispatches a click event there instead, which bubbles to the button.
- e52b411: Signal tools run in the page: `sightkick build` compiles each `tools:` entry that exports a signal into a procedure (acts, states with binding predicates, URL and network steps, `where:`, lists, `without:` spans) offered on its precondition's route, and the runtime runs it, reporting done/not_done/unknown, every value supplied or chosen, what a failed step wanted and what the page showed, and which tools came or went. Registration no longer re-registers unchanged tools on SPA navigation. Extracts gain `dom.state`, `dom.has` and `pattern`.
- e215417: Signal tools: `requires:` names a precondition judged before the tool acts (a call without it does nothing and says which); a tool whose end state already holds reports `already` instead of failing; a call that fails after acting, with nothing written, presses Escape to close what it opened.
- c5207ec: Signal tools: the already check judges every end state, so a fixed state still pending prevents a skip; tidying after a failure waits out the settle so a debounced save isn't discarded; aliased signal tools never reach the hand-written layer's decoder.
- 0813078: A signal that causes nothing (a state, or a response it waits for) is an assertion when a procedure embeds it, not a reason the procedure can't run: after a click, `signal: ListShowsItems` needs nothing caused, so a check driving the procedure runs as a test instead of `check.cannot-run`. The signal on its own still reports "nothing to cause", and an embedded signal that does act and can't be performed is still named in the reasons. The planner reads the embedded signal as observations. What the embedded signal could not check in the environment is still reported as a note on the procedure.
- 195f651: `{at: 'Search[term=$term]'}` reads a view property declared `extract: {from: url.query, path: term}` off
  the page's URL, in the driver as in recognition. The driver (`Runner.at`) read route parameters only: a
  precondition bound the capture to `""`, and a literal or bound value was never compared with the URL. It now
  waits for the query value as it waits for the route (the daemon's URL match is of the path alone), binds an
  unbound capture to it ("" when the URL has no such key), and compares a literal or bound one. The driver and
  recognition (`viewProps`) take a property's source from one function, so they can't disagree about it.

  The driver judges the route and the query on one sampled URL: a page that moved to another route carrying the same query value has not reached the view, a capture binds from the URL that satisfied the state, `after:` and `hold:` are measured against the combined condition (not the route alone), and two predicates on one property (`[term!=old][term=new]`) each keep their own value. A state about the route alone is still waited for by the daemon.

  A comparison other than `=` on a route parameter (`Issue[id!=WEB-1]`) is judged on the page's URL, as it is in recognition; the driver used to wait for the path with that value in it.

- df21b93: The CLI driver performs `back:` and `forward:` through `sightmap browser back` and `forward` (sightmap v0.42.0), which wait for the page to settle and fail when the history has no entry to go to. A check that does `back:` on an empty history used to pass silently and now fails. With a sightmap that lacks the verbs, the driver falls back to `history.back()` and `history.forward()` over `eval`, as before. An environment must list `back` and `forward` under `causes:` to run a check that uses them.
- e0f4a81: A call's `with:`/`yields:` of a **read** the part takes off the page now brings the value back to the caller. `signal: PickReminder, with: {label: Tomorrow}, yields: {until: $until}` names `until`, which the part reads from a state; the driver counted any read as an input the caller supplies, so nothing came back, `$until` stayed unbound, and the next step (`response: ...[remind_at=$until]`) bound it from the response instead of comparing. The driver now returns a read when the caller's capture has no value yet, and always when the signal's own `yields:` names it; a capture the caller already had is still passed in and compared. Recognition already compared (it binds the caller's capture from the part and compares a bound one). When the path the driver took never read the value the caller asked for (a read inside an `any:` arm it didn't take), the call now fails with `yielded no "n" to bind` instead of leaving the capture unbound.

  A part whose `yields:` gives a name to a different capture than the one it reads under that name (`yields: {n: $m}` beside a read of `$n`) keeps a caller's `with: {n: 3}` a pin of `$n`: the driver no longer compares `$m` with 3 when the call ends, and recognition binds the same capture, both resolving the name capture-first as the part's other lookups do.

- 3654b20: `signals lint` prints each signal's derived signature as one line under its name, `params: … reads: … results: …` (`-` for none; a list capture is `name[]`, in the header too; a signal with no captures prints `(no captures)` instead), and `--json` carries the same three lists on every signal (`params`, `reads`, `results`). A reader sees what a caller supplies, what the procedure reads off the page before acting, and what the app decides, without reading the capture list. Exit codes are unchanged.
- 923d03a: Recognition judges a list state on the rows its query selects. A list state's sample holds every row of the last component, and the recognizer took the field off all of them, ignoring the query's predicates, so `{list: 'TodoItem[group=$group]'}` listed every row. It now keeps the rows the predicates select, with the captures bound by then substituted (as the driver's query does), and a capture nothing bound can't select.

  Each predicate's value is resolved once before the rows are read, so an unbound capture, or a list used as a value, is refused whatever the page showed.

  An empty-string predicate in a list state (`{list: 'TodoItem[completed=""]'}`) selects the rows whose property is empty or absent, as it does in a query state. sightmap omits an empty property, so the driver used to select no row at all; it now reads the rows and judges the predicate on them, and recognition judges it the same way. A computed property (`[style:...]`, `[box:...]`) in a list state's predicate is refused in recognition as the driver refuses it.

- c971662: The record of a drive keeps more of what the page did to its own URL. The page a record begins on is read in the same browser call that clears the pre-drive navigation log, so a route change right after the setup is no longer dropped with the log while `{at: VIEW}` reads the older URL. And the driver reads the page's log before every action, not only before a load, so a router push the page made before a click that replaces the document (a link, a form submit) is still in the record; what the page logs during the replacing action itself goes with the old document.
- cbe1f36: A state holds when some match satisfies its captures and its `where:` together. The CLI driver read only the first row of a state's last component, so a `where:` that rejected it failed the step though a later row satisfied it, and a capture on an ancestor compound never bound. A state now searches the rows (and, outside in, the ancestors) for the first match, in document order, whose captures and `where:` hold together, polling until the state's wait runs out; a row lacking a captured property is no candidate. (Ancestors that carry the same captured values are one candidate: what binds is a complete match, and the document order holds among ancestors whose values differ.) A property predicate on the last compound with an empty value (`[completed=""]`) is judged on the row the captures bind from, not on some other row.
- b6252ac: signals lint reads `tools:` entries that export a signal (`signal:`, `description:`, `params:` with `required:`/`as:` for reads, `offered:`, `env:`) and an environment's `offers: [tools]`, checks each tool is performable where it is offered, and reports the tools as an agent will see them.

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
