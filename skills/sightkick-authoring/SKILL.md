---
name: sightkick-authoring
description: Author a .sightkick/ tool layer — the sightkick manifest that turns a sightmap corpus into named WebMCP tools (atomic view-scoped actions + guidance journeys), then compile it to IR with `sightkick build`. Use when you have (or are building) a `.sightmap/` corpus and want to define the tools an agent can call on that app. Pairs with sightmap-authoring (writes the corpus this reads) and sightkick-debug (runs the compiled tools on a live page).
activation:
  - writing or editing signals, preconditions, conditions, checks or environments in `.sightkick/`
  - a `.sightmap/` corpus exists (or is being authored) and you want to define WebMCP tools over it
  - writing or editing a `.sightkick/` tool layer
  - a `sightkick build` reports unresolved component/property/view references
---

# sightkick-authoring: write a .sightkick/ tool layer

sightkick compiles two inputs into a self-contained **IR**: a `.sightmap/` corpus
(the app's component map — authored with the **`sightmap-authoring`** skill) and a
**`.sightkick/`** tool layer (authored here). `sightkick build` resolves every
reference against the corpus and reports unresolved ones with candidate lists.
Once it compiles, drive the tools on a live page with the **`sightkick-debug`**
skill.

The two sit side by side in the app directory:

```
<app>/
  .sightmap/     # the corpus (components + views), read by sightkick
  .sightkick/    # the tool layer, authored here
    *.yaml       # any number of files — all merged into one manifest
```

`.sightkick/` mirrors `.sightmap/`: every `*.yaml` file inside is **merged** into
one manifest (tools and journeys concatenated), with **no dependencies** between
files — the whole directory is the manifest. Split a large tool layer however
helps (e.g. one file per view, plus a `journeys.yaml`); keep a tiny one in a
single `tools.yaml`.

**Prerequisite:** the corpus must exist first — tools reference corpus
**component names** and **declared properties**, so if a name/property isn't in
the corpus, author it there (sightmap-authoring) before referencing it here.

## Mental model

- A **tool** is one atomic action at a single point in time — no navigation
  crossing mid-tool. It bundles ordered `steps` (fill/click/…) and/or a
  `returns` read, and yields a structured result.
- Multi-step flows are **not executed** by a runtime. A **journey** is a
  compile-time ordering over tools that compiles into **guidance breadcrumbs**
  ("after `add_task`, consider `list_tasks`") attached to each tool's result. The
  agent sequences; you hand it the map.
- Tools address elements by **component query** (component identity + extracted
  properties + descendant scope), never raw CSS.

## File shape

Each `.sightkick/*.yaml` file may set any of these top-level keys; they're merged
across the directory:

```yaml
version: 1                 # optional (defaults to 1); set it once
name: myapp                # optional — the IR name; defaults to the app dir's name
corpus: ../.sightmap       # optional — path to the corpus, relative to .sightkick/;
                           #   defaults to the sibling ../.sightmap
tools: [ ... ]             # the tools (at least one across the whole directory)
journeys: [ ... ]          # optional
```

The singular fields (`version`/`name`/`corpus`) are taken from whichever file
sets them (a conflict warns); `tools` and `journeys` accumulate. Most apps set
`version`/`name` in the first file and never touch `corpus`.

**Design anywhere: `sightkick.yaml`.** By default an app directory holds `.sightkick/` and `.sightmap/`
side by side. An app that keeps its design under visible names puts a `sightkick.yaml` at its root
instead, and every command that takes the app directory reads it:

```yaml
sightkick: design/sightkick   # the tool layer (and signals, checks, environments), relative to this file
sightmap: design/sightmap     # the corpus; optional. A layer's own `corpus:` key still wins.
```

`sightmap browser|device` take the corpus directly: pass the same directory as `--sightmap-dir`.

## Tools

```yaml
- name: add_task           # required, unique
  description: Add a task. # shown in getTools(); a result-shape hint is appended automatically
  mode: live               # live (default) drives the DOM; api is opt-in reads-only
  ensure_view: Home        # OPTIONAL: a corpus VIEW name. Omit it and component
                           #   names resolve against the WHOLE corpus (every view +
                           #   globals). Set it to scope resolution to one view
                           #   (+ globals) — disambiguating same-named components —
                           #   AND to view-scope the tool at runtime (it then only
                           #   registers on pages whose route matches).
  params:                  # become the tool's input schema; referenced as {{name}}
    - name: title
      type: string         # string | number | boolean | enum
      required: true       # false ⇒ optional: a step using {{title}} auto-skips when it's omitted
      description: The task title.
      # values: [A, B, C]  # required when type: enum
  guard:                   # optional idempotency guard — exactly one of present/absent
    present: { query: 'TaskItem[title="{{title}}"]' }   # SKIP the steps when this exists
    # absent: { query: ... }                            # SKIP when it does NOT exist
  steps: [ ... ]           # ordered actions (below)
  returns: { ... }         # the structured result (below)
```

A `live` tool needs **at least one `step` or a `returns`**. `ensure_view` is
genuinely **optional**: omit it and a tool resolves its component names against
the whole corpus (every view's components plus globals). Set it when you want to
**scope** resolution to a single view — to disambiguate a component name that
recurs across views — and to **route-scope** the tool so it only registers on
pages whose route matches. It is a scoping/routing hint, not a prerequisite for
resolution: a component validly declared on a view resolves with or without it.

### Steps (each is a single-key mapping: the op)

| Step | Body | Does |
|------|------|------|
| `fill` | `query`, `value` | Type `value` (supports `{{param}}`) into the matched input. |
| `click` | `query` | Click the matched element, the way a user does — it scrolls the target into view and hit-tests to the topmost element at its centre, so it drives custom widgets whose handler sits on an inner child (e.g. a custom-dropdown option). |
| `wait_for` | `query`, `timeout_ms` (default 5000) | Wait until the query matches — use after a mutating action to confirm the visible result. |
| `keypress` | `key` | Dispatch one discrete key (e.g. `Enter`) at whatever a preceding fill/click left focused — no query of its own. For a gate a fill's own per-character keys can't stand in for. |
| `navigate` | `view` | Client-navigate to a corpus **view** by name. |
| `goto` | `url` | Navigate to a URL template (`{{param}}` interpolated). |

Any step may also carry **`when: "{{param}}"`** — it is skipped when `when`
interpolates to empty. And a step **auto-skips** when any `{{param}}` it
interpolates is an *omitted optional* param (see [grouping](#grouping-optional-fields--custom-dropdowns)).
Reads are **not** steps — declare them with `returns`. A tool that ends with a
mutation should `wait_for` its own visible feedback before returning.

### Returns (exactly one of `value` or `list`, or description-only)

```yaml
returns:
  description: One task title.        # optional; also folded into the tool description
  value:                             # a single scalar
    query: 'TaskItem[title="{{title}}"]'
    property: title                  # a DECLARED corpus property of the matched component
```

```yaml
returns:
  description: The current task rows.
  list:                              # an array of objects, one per match
    rows: TaskItem                   # a compquery; every match is a row
    fields:                          # outputName: <declared property of the row>
      title: title                   # scalar shorthand, or: title: { property: title }
      done: done
```

## Grouping, optional fields & custom dropdowns

**Group tools by meaning, not by field.** Prefer one tool per meaningful unit a
user or schema would name — a passenger, a date of birth, a contact block — with
**typed params** (`enum`/`number`/`string`) whose steps reference **named
components**. Avoid a generic "set any field by its on-screen label" tool: it
pushes label-guessing onto the agent, throws away the typed contract that is a
tool's whole value over raw DOM access, and forces brittle `Component[label*=…]`
matching that degrades into special-casing exactly when it hits a hard field. A
grouped tool freely mixes step ops — `fill` for text inputs, click-to-open +
click-the-option for custom dropdowns — since each field's interaction is authored
explicitly (so "can't generalize across input types" never arises).

**Optional fields → optional params + skippable steps.** Mark non-required params
`required: false`; a step **auto-skips** when a `{{param}}` it interpolates is
omitted (required params are guaranteed present by the input schema). *Omitted ≠
empty string* — an explicit `""` is a real value and does not skip. Use an explicit
`when: "{{param}}"` only for a step that gates on a param it doesn't otherwise
reference. This also lets a grouped tool double as a **partial setter**:
`set_passenger(firstName="Joel")` sets just that field.

**Custom dropdowns are two clicks, not a special op.** A `<select>`-like custom
widget (typically an ARIA `button[aria-haspopup=listbox]` + a `[role=option]`
list) is driven by `click`-ing the trigger to open, then `click`-ing the option —
the `click` step hits the option the way a user does. Map the trigger and the
options as corpus components so steps can address `GenderSelect` then
`GenderSelect Option[label="{{gender}}"]`. No keyboard, no bespoke `select_option`.

**Encode order for dependent fields.** When one field changes another's options
(e.g. country → state/phone), author the steps in order and `wait_for` the
dependent control before setting it:

```yaml
steps:
  - click: { query: 'CountrySelect' }
  - click: { query: 'CountrySelect Option[label="{{country}}"]' }
  - wait_for: { query: 'StateSelect' }        # the re-render has landed
  - click: { query: 'StateSelect' }
  - click: { query: 'StateSelect Option[label="{{state}}"]' }
```

**Reach for a generic `fill_field(field, value)` only** as an escape hatch for a
large, flat, independent block of homogeneous **text** inputs where typing and
ordering add nothing — and expect to special-case the structured fields anyway.

## Component queries (CSS-shaped, over corpus components)

- `Component` — by corpus component name.
- `Component[prop="v"]` — filter on an **extracted property** (not a raw DOM
  attribute). Operators: `=` exact, `^=` prefix, `*=` substring; append ` i` for
  case-insensitive (e.g. `[label="done" i]`).
- `A B` — descendant; the **last** component is the target, an ancestor predicate
  scopes it (`TaskItem[title="{{title}}"] TaskToggle`). There is **no `>`** child
  combinator — use whitespace.
- `Component#N` — 0-based occurrence when several match (weak fallback; prefer a
  distinguishing property).
- `{{param}}` interpolates a tool param into any query/value/url.

Every property you filter on or read must be **declared in the corpus**. If a
label is CSS-uppercased on screen but lowercase in the DOM text, match
case-insensitively with ` i`.

## Journeys → guidance (not execution)

```yaml
journeys:
  - name: add_and_review
    description: Add a task, then review the list.
    steps:
      - add_task                                   # bare tool name
      - tool: list_tasks                           # or a mapping with a reason
        reason: see the task you just added
```

Each journey needs **≥2 steps** to produce guidance edges. A tool shared across
journeys accumulates the union of its successors. Journeys never navigate or run
anything — they only shape the breadcrumbs in results.

## Worked example (a task-list app)

One file, `.sightkick/tools.yaml` (no `corpus:` — it defaults to the sibling
`../.sightmap`). Split it across several `.sightkick/*.yaml` files once it grows.

```yaml
version: 1
name: tasks
tools:
  - name: list_tasks
    description: List the current tasks and whether each is done.
    ensure_view: Home
    returns:
      description: The task rows (title + done-state).
      list:
        rows: TaskItem
        fields:
          title: title
          done: done

  - name: add_task
    description: Add a task to the list.
    ensure_view: Home
    params:
      - name: title
        type: string
        required: true
        description: The task title.
    steps:
      - fill:  { query: NewTaskInput, value: "{{title}}" }
      - click: { query: AddTaskButton }
      - wait_for: { query: 'TaskItem[title="{{title}}"]' }
    returns:
      description: The title of the new task.
      value: { query: 'TaskItem[title="{{title}}"]', property: title }

  - name: complete_task
    description: Mark a task done by clicking its toggle.
    ensure_view: Home
    params:
      - name: title
        type: string
        required: true
        description: The task to complete.
    steps:
      - click: { query: 'TaskItem[title="{{title}}"] TaskToggle' }
      - wait_for: { query: 'TaskItem[title="{{title}}"] TaskToggle[label="Undo"]' }
    returns:
      value: { query: 'TaskItem[title="{{title}}"]', property: done }

journeys:
  - name: add_and_review
    description: Add a task, then review the list.
    steps:
      - add_task
      - tool: list_tasks
        reason: confirm the task you just added
```

A journey's `description` isn't decoration — it's the one-line gloss `sightkick outline` prints
for that journey (see "Plan time" below), the thing a plan-time reader uses to decide "is this the
flow I want" before reading a single tool's detail. Write it for that reader: name the outcome, one
sentence, no jargon a first-time reader of this app wouldn't already have.

## Signals, checks and environments (the testing layer)

The same `.sightkick/` directory also holds the **signals layer**: what the app does (signals), and
how it is tested (preconditions, conditions, checks, environments). `sightkick signals lint <app>
--strict --coverage` resolves it against the corpus and prints what every environment can do with
every check. The notation is in the sightkick farm's `signals-and-procedures` dok (§19 for what
follows).

**Split the files by purpose, not by name.** Nothing depends on a file's name; lint loads every
`*.yaml`. The convention, so a reader knows where to look:

| File | Holds | Who reads it |
|---|---|---|
| `signals.yaml` | `signals:` — the behaviour vocabulary: named patterns over events and states | recognition in captured sessions and WebMCP need only this; so does anyone learning what the app does |
| `checks.yaml` | `preconditions:`, `conditions:`, `checks:`, `out-of-scope:` — what must hold, what is caused, what is asserted | whoever tests the app |
| `environments.yaml` | `environments:` and their `establish:` / `condition:` bindings — what each can cause and observe, and how it reaches a state | whoever runs checks somewhere new |

The line is *signals versus testing*: a signal says what the app does and could be recognized in a
recording; nothing in it names a seed value, a hook or a fault. The look of an app is not a layer of
its own: it is checks like any other, over computed-style predicates (below).

**Hover** is an event like `click`: `hover: QUERY` moves the pointer over the matched component
and leaves it there, for what a page shows only while something is hovered (a card's quick-add
button, a row's delete icon, a menu that opens on hover). It takes the same modifiers as `click`
(`gate:`, `within:`, `after:`, `as:`), a capture in its query binds a parameter, and the CLI driver
performs it with `sightmap browser hover` once the target is actionable. An environment that
drives it lists `hover` in `causes:`; an iOS environment (`platform: ios`) can't, since a
touch screen has no pointer to rest over anything.

```yaml
- name: QuickAdd
  match:
    seq:
      - hover: 'ProductCard[product_slug=$slug]'
      - click: 'ProductCard[product_slug=$slug] QuickAddButton'
      - state: 'CartButton[item_count=$before]'
        negate: true
        within: 3s
```

Recognized from a capture's `hover` actions (`docs/capture-format.md`), which `sightmap browser
watch` does not record: it samples state, not the pointer. A recorder that logs hovers can add
them; one that doesn't leaves a hover-led signal with no natural instance, never a failure. A
hover a pattern doesn't name doesn't interrupt a drive the way another click does.

**Click at a point** is `click: QUERY` with `at: {x, y}`, for an element whose center is covered (a
full-window backdrop under a centred card). `x` and `y` are fractions of the element's box from its
top left, 0 to 1, so `at: {x: 0.05, y: 0.95}` is near its bottom left corner; without `at:` a click
lands on the center. This `at:` sits on a `click:` step and is a point, not the `{at: VIEW}` state
form (which says which view a state holds in). The CLI driver reads the box (`sightmap browser get
--props left,top,width,height`, sightmap CLI v0.41.0 or newer), picks a whole pixel inside it, and
clicks it with `sightmap browser click --x --y`; an iOS environment can't, since lint says a device
has no point to click. The box is read just before the click, so a target still animating in can
move in between: give the step a `gate:` on a state that holds once the page has settled.

```yaml
- name: DismissModal
  match:
    seq:
      - click: Backdrop
        at: {x: 0.05, y: 0.95}
        gate: 'CheckoutDialog[open=true]'
```

**Focus and blur** are events like `click`: `focus: QUERY` gives the matched element keyboard focus
without clicking it, and `blur: QUERY` moves focus off it, for what a page does only on focus (a
field that opens its suggestions) or on blur (a field's validation message). They take the same
modifiers as `click`, and the CLI driver performs them with `sightmap browser focus` and
`sightmap browser blur` once the target is actionable. An environment that drives them lists
`focus` and `blur` in `causes:`; an iOS environment (`platform: ios`) can't move focus, so
listing them there is an error. Unlike a hover, a focus or blur is a person's action: it ends the
drive before it, as a click does. Where focus *is* is a component property, `dom.state: focused`,
so a state reads it as `Field[focused=true]`.

```yaml
- name: NewTodoValidatedOnBlur
  match:
    seq:
      - focus: NewTodoField
      - blur: NewTodoField
      - state: 'FieldError[field=new-todo]'
        within: 1s
```

**A precondition** is a state a check starts from, in the signal grammar. It may capture and extend
another:

```yaml
preconditions:
  - name: OnList
    holds:
      - at: TodoList                          # `at:` is the view; `negate: true` flips a state
      - state: 'ListStatus[status=loading]'
        negate: true
      - state: FilterBar
  - name: HasOpenTodo
    extends: OnList                           # OnList's states hold first
    holds:
      - state: 'TodoItem[completed=false][id=$id][text=$text]'   # first match binds
      - state: 'TodoItem[id=$other]'
        where: $other != $id                  # a `where:` over the captures bound so far
    yields: {id: $id, text: $text}            # what a check may read
```

A check says `given: HasOpenTodo` and uses `$id` in its drive (`with: {id: $id}`) and in `expect:`.
Seed values never appear: the check acts on whatever row the page shows. Data belongs to the app.

**A condition** is a named, parameterized signal over events the user can't cause (a fault, slowness):

```yaml
conditions:
  - name: fail
    params: [request]                         # a corpus request name, not a URL path
    observed: {response: '{{request}}[status>=500]'}    # any match pattern; ranges survive substitution
checks:
  - name: add-fails-keeps-the-text
    given: OnList
    condition: {fail: {request: AddTodo}}     # or `{fail: AddTodo}` for a one-parameter condition
    drive: {signal: AddFails, with: {text: Will fail}}
```

**A binding** says how an environment reaches a precondition or causes a condition. The names on the
left are sightkick's; everything on the right is the app's (or a generic driver's):

```yaml
environments:
  test-cli:
    viewport: {width: 1280, height: 800}      # optional: the browser size this environment runs at
    causes: [click, focus, blur, hover, input, key, submit, navigate, reload, end]
    observes: [click, focus, blur, hover, input, key, submit, navigate, request, response, message, appear, vanish, end, state]
    establish:
      OnList:    {url: '/?fixture=seed'}      # load a URL (an app hook)
      EmptyList: {http: {method: POST, path: '/api/__fixture__?name=empty'}}   # call an endpoint
      Seeded:    {launch: {fixture: seed}}    # device launch parameters (native)
      HasOpenTodo: {procedure: AddTodo, from: OnList, with: {text: A row}}   # through the UI
    condition:
      fail:    {url: '?fail={{path(request)}}'}                  # {{path(request)}}: the request's route
      latency: {driver: {intercept: '{{request}}', delay: '{{ms}}'}}   # request interception (sightmap)
      retry-fails: {driver: {intercept: '{{request}}', status: 500, nth: 2}}   # only the 2nd matching request (`nth` counts from 1)
```

`{{method(request)}}` is the request's HTTP method. An unbound name means the check isn't runnable
as a test there; lint's table says `-`.

**An environment can extend another** (`extends: base`) instead of copying its bindings:

```yaml
environments:
  base:
    causes: [click, input]
    observes: [click, response, state]
    viewport: {width: 1280, height: 800}
    establish:
      OnList:    {url: '/?fixture=seed'}
      EmptyList: {url: '/?fixture=empty'}
  mobile:
    extends: base
    viewport: {width: 390, height: 844}         # replaces the parent's viewport
    establish:
      EmptyList: {url: '/?fixture=empty&mobile=1'}   # replaces the parent's binding of that name
```

`establish:` and `condition:` merge by name: the child keeps the parent's bindings, adds its own, and a
name it binds again replaces the parent's. `causes:`, `observes:`, `viewport:` and `platform:` are
inherited unless the child sets them, and then the child's value replaces the parent's whole (`causes: []`
causes nothing). Environments chain; lint and the runner see the resolved environment. An unknown parent
is `env.extends-unknown`, a cycle is `env.extends-cycle`, and `extends: ""` is `env.extends-empty`; an
environment whose parent chain fails inherits nothing.

**sightkick runs a binding, then verifies it.** A broken hook can't make a check pass:

- `given:` is verified after the binding and before driving. Not holding is an **error**,
  "precondition not met", naming the state that failed.
- `condition:`'s `observed:` pattern must be recognized in the drive's record; if not, an **error**,
  "condition not met".
- A `driver:` binding needs a sightmap with `browser intercept`; an older one reports "not supported
  by this sightmap" as an error.

**Inline `expect:` and `without:`.** Both take a signal name or any match element (`state:`,
`where:`, `seq:`, `within:`, `response:`, ...), so a predicate used once need not become a signal:

```yaml
expect:
  state: {list: TodoItem, field: id, as: $ids}
  where: before($ids, $older, $newer)         # $older/$newer: `yields: {id: $older}` on a drive step
without: [UncaughtError, {request: 'ListTodos[status>=500]'}]
```

A pattern earns a signal name when it is worth recognizing on its own or is used in several places.

**Computed predicates, viewports and look checks.** What a page *looks like* is observed the way
anything else is: a component query may filter on what the browser computed for the element, not on
an extracted corpus property.

```yaml
state: 'TodoApp[style:border-radius=8px][box:width>=480][box:width<=560]'
state: 'TodoItem[completed=true] TodoText[style:text-decoration-line=line-through]'
```

- `style:PROP` is a computed CSS property (kebab-case; `style:--accent` reads a custom property);
  `box:FIELD` is the element's box in viewport pixels (`x y left top right bottom width height`).
  Neither is declared in the corpus. They take `=`, `!=`, `>=`, `<=`, `>`, `<`; a range is two
  predicates. A property the page doesn't report is never equal, so only `!=` holds.
- Values compare **by meaning**: `#e2e8f0` equals `rgb(226, 232, 240)`, `16` equals `16px`, `bold`
  equals `700`. The orderings read lengths and numbers (`16px` is 16) and fail on anything else.
  Colours are read as hex, `rgb()`/`rgba()`, `hsl()` and `transparent`.
- They are read from the settled page, in a check's `expect:`. A precondition's
  `holds:` or a drive step is waited for by the CLI driver, which has no wait on computed style: it
  reports that as an error rather than guessing. A computed predicate may carry a capture (`$x`).
- A check with a `given:` and an `expect:` and **no `drive:`** judges the page as its precondition
  leaves it. That is how a look is checked, one check per component. For "this OR that" (a hairline
  that may be the bottom border of the upper section or the top border of the lower one) use
  `any:` of states; `where:` takes the captures a state read.
- An environment may name the browser size it runs at: `viewport: {width: 390, height: 844}`.
  Every check run in it (a check's `env:`, or `--on`) resizes the browser before loading the page,
  which persists across navigation and storage clears. A native (`platform: ios`) environment names
  none.

Where the values come from (a design's tokens and per-component constraints) is the app's business:
sightkick has no style file. An app's build tooling can compile its design data into a generated
`.sightkick/*.yaml` of such checks, so the look runs, reports and scores like behaviour.

**Lint's runnability table** has one row per check, one column per environment: `test` (given
established and condition caused), `test (procedure)`, `test (driver)`, `recognize` (the environment
only observes: the check is found in captured sessions, its `given:` recognized where the drive
starts), or `-`. Coverage adds `unused` for a precondition or condition no check uses. A binding for a
name that doesn't exist is an error with a did-you-mean.

**Natural experiments.** The same checks judge a *recorded* session where a person did the
driving: `sightkick signals check APP --capture FILE [--capture FILE ...] [--json]`. It finds
every occurrence of what the person did (the drive's clicks, typed values, keys), judges the
`given:` where it started, requires the `condition:` to have occurred, and judges the drive,
`expect:` and `without:`. Per check it reports the instances found across the captures, passed,
failed and can't-judge (with reasons), what each `given:` bound, a failure's evidence, and
**"no natural instance"** (not a failure) when the drive or condition never occurred. A state
the capture never covered is *unobserved*, never a pass. A capture carrying `coverage` (a
change-driven state timeline, from `sightmap browser watch`) also lets `appear:`, `vanish:` and
negated states over an interval be judged, and `hold:` over a window it covers. Without
coverage a `hold:` is judged only where the reads are at most 500 ms apart across its window
(a driven check polls to that end), else it is unobserved; `sightkick signals recognize APP
--watches` lists what a recorder must watch. The format is `docs/capture-format.md`.

Not here any more: `fixtures:`, `$fixture.` references, a check's `fixture:`, and `scenarios:` (their
use is an error that says what replaced it).

## Build & fix

```sh
sightkick build <APP_DIR> -o /tmp/x.ir.json  # <APP_DIR> holds .sightkick/ + .sightmap/
sightkick build <APP_DIR> --verify           # also checks returns extractors against captured
                                             #   view snapshots; warns on fields empty on every row
sightkick outline <APP_DIR>                  # read-back check: what a plan-time agent will see
```

The compiler is your validator. Common diagnostics and fixes:

- **unresolved component / property / view** — the name isn't in the corpus
  (within the tool's scope: the whole corpus, or one view when `ensure_view` is
  set). `build` prints candidates; fix the query, declare the component/property
  in the corpus (sightmap-authoring), or drop/adjust `ensure_view` if it's
  scoping the name out. Remember property refs resolve against the
  **row/target** component.
- **`returns has both value and list`** — pick one.
- **`live tool needs at least one step or a returns`** — add a step or a read.
- **`unrecognized step op`** / **`not a single-key mapping`** — each step is one
  op key (`fill`/`click`/`wait_for`/`navigate`/`goto`) with its body.
- **`--verify` says a field resolves empty on every row** — the declared property
  extracts nothing on the live DOM; fix the property's extractor in the corpus.

For `--verify` you need a captured snapshot of the view (`sightmap capture` /
`snapshot` in the sightmap-browser skill). Once `build` is clean, run the tools
on a live page with the **sightkick-debug** skill.

`build` proves the tool layer compiles; `outline` shows what an agent will actually see when it
tries to use it. Read your new tool's one-liner in the output — if it doesn't identify what the
tool does on its own, that's an authoring gap (a description that assumes context an agent
resolving a scenario won't have), not an implementation gap `build` would ever catch.

## Plan time

Once the tool layer builds clean, a plan-time reader (an agent resolving a `.feature` scenario
into a plan, or you checking what one would see) never needs the full IR or the raw YAML — see
`docs/scenario-testing.md` §6/§6.1:

```sh
sightkick outline <APP_DIR>                                    # journeys + every tool's one-liner
sightkick explain <APP_DIR> --journey add_and_review           # full detail for that journey's tools
sightkick explain <APP_DIR> --view TaskList                    # or for a view's tools
sightkick explain <APP_DIR> add_task                           # or for named tools directly
```

`outline` is the orientation pass (~3 KB on a 16-tool corpus, about an eighth of the IR); `explain`
fills in description/params/`ensure_view`/returns for a selected subset. Neither carries `steps`,
`guard`, or a compiled query — that's runtime DOM-addressing detail, not plan-time information.
