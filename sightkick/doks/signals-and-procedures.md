---
type: note
title: Signals and procedures
created: '2026-12-06T15:34:08Z'
description: One notation for recognizing behaviour in event streams, performing it as tools, and judging it as checks; design in progress
---

# Signals and procedures

**Status: design in progress. The parser and `sightkick signals lint` exist (sightkick-2538), `sightkick signals run` performs a signal against a live `sightmap browser` session (sightkick-f700, §13), and `sightkick signals check` runs checks, judging `expect:` by recognition over the drive's own trace (sightkick-2793, §14). Both also run against a native iOS app through `sightmap device` (sightkick-084c, §17). Recognition over captured sessions is built (`signals recognize`, and `signals check --capture`, §20: natural experiments); an adapter from a Fullstory capture is not, and §20's capture format is what it targets.** One notation for three jobs: *recognizing*
behaviour in an event stream (analytics), *performing* it (tools, test drivers), and *judging* it
(checks). It must not become a general-purpose language. The examples use the Burrito app: the
corpus in `sightkick-persona-demo/burrito/.sightmap` and potemkin's `village/burrito` service worker,
with its `?scenario=` faults. Names follow that corpus where it has them; a few are assumed
(`AddToCartButton`, `PaymentDeclinedBanner`, `MenuLoadFailedBanner`, request `status` filters).

**Where it lives:** sightkick, as a layer over a sightmap corpus. Signals, scenarios and
environments are sightkick constructs, not sightmap spec, so this work isn't constrained by what the
sightmap spec takes on, and the separation keeps near-term Fullstory integration simple. The draft
SEP-0007 state-predicate signals are prior art, not a constraint.

**Out of scope for now:** personas. §9 keeps notes on how they'd fit.

## 1. The idea

- **One alphabet.** Patterns are written over typed **events** (a click, a response, a navigation)
  and **states** (true or false at a moment: "this option is selected"). Both name corpus entities.
  Nothing redeclares a selector, route or body pattern.
- **A signal is a pattern** over that alphabet: sequence, any order, alternatives, optional,
  repetition, timing, bounded absence, and captured values compared with each other.
- **Signals nest,** lifting raw events into semantic ones (`click OptionButton` → `ChooseOption` →
  `CustomizeItem` → `OrderOne`). The same layering, read downward, is how a semantic step is
  performed.
- **An environment says what it can cause and what it can see.** Analytics causes nothing. A test
  driver causes user input and, through scenarios, some faults. WebMCP causes synthetic input only.
- **A procedure is a signal read backwards** in an environment that can cause its controllable
  events. Captures on caused events become parameters; captures on observed events become results;
  conditions on observed events become expectations; interchangeable choices are settled by a
  **policy**.
- **A check is drive plus judge:** run a procedure, then require that the trace contains a signal.
- **The signal is the canonical form.** Forgetting a procedure's policy gives its signal back; a
  signal gives a class of procedures, one per policy.

## 2. The alphabet

### States

A state is a component query, true while it matches: `'OptionGroup[name=protein]
OptionButton[label=steak][selected]'`, `PaymentDeclinedBanner`. `{at: Checkout}` is true while the
route matches the view. In a pattern a state is a **zero-width assertion**, like regex `^`: it
consumes no event; it must hold at that point, or within a stated time.

A component predicate compares with `=`, `^=`, `*=`, `!=`, `>=`, `<=`, `>` and `<`
(`IssueRow[state_type!=canceled]`, `ItemCount[count>=2]`). The orderings compare as numbers when
both sides are numbers and as strings otherwise, so ISO dates order. A missing property satisfies
only `!=` (and not `!=""`: sightmap omits an empty property). A capture under anything but `=`
reads a value and can't bind one.

A state holds when **some match satisfies its captures and its `where:` together**, and its
captures bind from the first such match. A capture on a component above the last binds too
(`IssueRow[group=$group] StatusIcon`): the driver reads each row's ancestors' properties, and a
record carries them (sightmap's `Component.property` sample fields). Recognition judges one once
an earlier step has bound the capture; it refuses an index (`#N`) with a capture above the last, a
computed read (`style:`, `box:`) on such a component, and two components of one name above the
last.

**A negated state** is written `state: QUERY` with `negate: true`: a level that is false now
("`ListStatus[status=loading]` no longer matches", "no `TodoItem[completed=true]` remains"). It is
distinct from `vanish:`, which is an event (the query *went* from matching to not matching, at a
moment). Use `negate: true` to assert absence at a point or within a time, `vanish:` when the edge
itself is the thing that happened. A list state can't be negated.

Other state forms:

- **A view with route parameters:** `{at: 'Triage[issue=$sel]'}` holds while the route matches the
  view, binding or comparing its parameters. A view property the corpus reads from the query
  string (`extract: {from: url.query, path: issue}`) is read the same way, `{at:
  'Inbox[issue=$issue]'}`, by the driver and by recognition from one function. Where the page was
  is read from the record's navigations: the loads the driver or a person made, the navigations
  the page made itself (a redirect's `replaceState`, a router's push), and the page the record
  began on (§14).
- **Browser storage:** `{storage: plumb.draft, path: values.title, equals: Half}`, or `absent: true`.
  A driven record samples it (`sightmap browser storage get`), so `expect:` can judge it; a
  captured session can't see storage.
- **History:** `{history: replaced}` / `{history: pushed}`, about the most recent navigation: the
  last one that committed in the current document, whether the driver's load, an app's redirect or
  push, or Back and Forward. A new document starts from how it was loaded (a load or a link reads
  `pushed`, a reload `reloaded`, Back or Forward `traversed`; `location.replace` looks like a push
  there). A redirect after a load is therefore the most recent navigation, which is how a signal
  says that Back never returns to the page that redirected. The CLI driver reads it from a script
  persisted with the session (§13).
- **A list:** `{list: QUERY, field: F, as: $xs}` reads a property from every match, in document
  order, as a list. Lists are judged with a small fixed set of total predicates in `where:`:
  `seq($xs, [..])` (exactly, in order), `set($xs, [..])` (same members), `count($xs)`,
  `sorted_by($xs, KEY)`, `before($xs, a, b)` and `same_relative_order($xs, $ys)`. A list predicate
  is an aggregate over one state, so it never steers matching (§8). **`set()` on an empty list is
  vacuously true** (every member of nothing is in the set), so a filter that shows no rows
  satisfies `set($flags, ['false'])`; a signal that cares about the empty case says it separately
  (`count($xs) == 0`).
  The query may name an ancestor an earlier step bound, and its predicates, with the captures
  bound so far substituted, select the rows, in the driver and in recognition; a capture the query
  uses that nothing has bound is an error.

A state that reads storage or history is visible to a test driver but not in a Fullstory capture;
lint reports it as unrecognizable there (§5.7).
(Storage is sampled in a driven record, so a check's `expect:` can judge it; history is read while
driving only.)

### Events

| Kind | Written | Notes |
|---|---|---|
| `click` | `click: QUERY`, optional `at: {x, y}` | `at` is a point in the element's box (fractions, 0 to 1), for an element whose centre is covered |
| `hover` | `hover: QUERY` | the pointer rests over a component, for what shows only while it does; caused like a click; a device has no pointer |
| `focus` / `blur` | `focus: QUERY` | keyboard focus given to an element, or taken off it; where focus *is* is the component property `focused` (sightmap's `dom.state: focused`); a device can't move focus |
| `input` | `input: QUERY`, `value:` | a field's value changes |
| `key` | `key: Enter`, optional `in: QUERY` | |
| `submit` | `submit: QUERY` | the browser's form submit |
| `navigate` | `navigate: VIEW` | the driver loads the view's URL when nothing but a load came before it, and only observes it after an action (the page's answer, §13); in a record, a person's load or the page's own push, replace or back/forward (§14) |
| `request` / `response` | `response: REQUEST[props]` | props are the request's declared properties |
| `message` | `message: MESSAGE` | console output and exceptions |
| `appear` / `vanish` | `appear: QUERY` | a query starts or stops matching (§2.1) |
| `reload` / `back` / `forward` | `reload:` | browser navigation that isn't a link; `back:` and `forward:` go one step through the history, and an environment lists them under `causes:` |
| `end` | `end: session` | |
| `scenario` | `scenario: {NAME: ARGS}`, `scenario: {clear: NAME}` | arm or clear a scenario (§5.7) |

The kinds are fixed and implemented in Go. A corpus adds entities, not kinds.

#### 2.1 `appear` and `vanish`: a state's edges

A state is a level; `appear`/`vanish` are its edges, as events. `appear: Q` happens at the moment
`Q` goes from no match to at least one match: an element is inserted, or an existing element's
properties change so the predicate now holds (`[selected]` turns on), or it becomes visible if
the query requires visibility. It is defined on the query, so "visible" only matters when the
query says so. A driver gets edges from DOM mutation; a recorder from its DOM diffs.

### Captures

A `$name` in a query predicate, a `value:` or a request property **binds** on its first occurrence
in a match and **must be equal** on every later one. There is no assignment. On a request,
`response: 'AddToCart[cart_total=$total]'` reads the property `requests.yaml` already declares;
the bracket syntax is the same predicate syntax components use. Types come from the corpus
property.

There is no `captures:` declaration. Every `$name` is a capture. `yields:` is optional: it names the
signal's outputs, and may rename, project or aggregate; by default a signal yields every capture
in its top-level pattern. Yields are what a parent sees through `signal: X with: {...}`, and what a
procedure returns as results. Parameters are not declared either: they're derived (§6).

Where a capture binds decides what it becomes in a procedure (§7):

- on a **caused** event (the text typed): a **parameter**;
- on an **observed** event (a response's id): a **result**;
- on a **state** the procedure reaches before acting (`PriorityIcon[priority=$was]`): a **read**,
  taken from the page when driving and available to later elements. A read is neither supplied by
  the caller nor returned, unless `yields:` says so.

**A call carries reads back.** `signal: PickSnoozeOption` with `yields: {until: $until}` names
`until`, which the part reads off a state: the caller's `$until` takes that value if it had none,
and if it already had one the value is passed in and compared. Either way a later step that says
`$until` is compared with what the page showed (a response that sent something else fails). A
call-site `yields:` names only yields of the callee (a parameter is a `with:`): lint refuses any
other key (`yields.unknown`), with the callee's own yields as the hint (§19, Lint).

**Repetition rebinds.** Inside `rep:`, a capture binds afresh on each iteration; equality holds
within one iteration, and outside the `rep:` the capture is the list of its values.

**Naming elements.** Any element can carry `as: NAME`. Besides labelling `one:` branches for
`branch`, a name is a **timing anchor**: a later `within:`, `after:` or `hold:` can say `from:
NAME` to measure from that element instead of the previous one ("read 0.8 to 1.5 s after the key
press"). Each anchor is one clock, so this stays a timed regular expression.

## 3. Operators

| Operator | Meaning | Regex analogue |
|---|---|---|
| `seq: [p, …]` | in order, other events allowed between | `p.*?q` |
| `next: [p, …]` | in order, nothing between | `pq` |
| `each: [p, …]` | all, in any order | shuffle |
| `one: [p, …]` | exactly one, and **which one matters**; `as:` names each branch | `p\|q` |
| `any: [p, …]` | exactly one, and the branches are **interchangeable** | `p\|q` |
| `opt: p` | zero or one | `p?` |
| `rep: p`, `min:` / `max:` | repetition; captures inside become lists | `p{m,n}` |
| `signal: NAME`, `with: {k: $v}` | another signal; its yields unified with captures | subroutine |
| `without: p` | no match of `p` during this pattern's span | bounded negative lookahead |
| `where: EXPR` | a total expression over captures (see below) | backreference test |
| `within: T` | at most T after the previous element, or after `from: NAME` (on a composite: total span) | |
| `after: T` | at least T after the previous element, or after `from: NAME` | |
| `hold: T` | a state keeps holding for T | |
| `as: NAME` | names an element: a `one:` branch label, and a timing anchor for `from:` | |
| `gate: STATE` | on a caused event: must hold before acting; not part of recognition (§5.2) | |

**`where:` expressions** are straight-line and total: every function is defined for every input and
nothing loops. The built-ins are a fixed set, and a call to anything else is an error:

- scalar functions: `trim($s)`, `lower($s)`, `len($s)`, `contains($s, $t)` (substring, case
  sensitive; with a list as the first argument, membership);
- arithmetic: `+` and `-` on numbers (`$after == $before + 1`). An operand that isn't a number
  makes the result "not a number", which no comparison holds for, `!=` included; lint checks the
  operand types;
- comparisons: `==`, `!=`, `<`, `<=`, `>`, `>=` (numbers compare as numbers, anything else as
  strings);
- connectives: `and`, `or`, `not`;
- list predicates, over a list capture (`$xs` from `rep:` or a `{list: …}` state): `seq`, `set`,
  `count`, `sorted_by`, `before`, `same_relative_order`, `first($xs)` (the first member, `''` for
  an empty list) and `disjoint($xs, $ys)` (no member in common; true when either list is empty;
  the second list may be written out, `disjoint($ids, ['z'])`) (§2, States).

A bare word is a field of the element the `where:` sits on when it is one (`level` of a message,
`status` of a response) and otherwise a string (`level == error`). Extension is by Go (§8).

`one:` and `any:` recognize the same traces. They differ only under inversion: a `one:` over
caused branches becomes an enum parameter, while an `any:` is the policy's choice and never
reaches the caller. `any:` is how a semantic step lists the actions that perform it:

```yaml
  - name: SubmitCheckout
    match:
      any:
        - click: SummaryCta
        - key: Enter
          in: FieldInput
```

**Timing is part of the meaning.** Every state in a procedure is checked at once, within T, after
T, or holding for T. That replaces `--settle`, retries and sleeps.

**Absence is bounded.** `without:` applies over a span that ends, and `hold:` over a stated time.
"X never happens" can't be decided on a running app, so it can't be said; "not before the session
ends" or "not within 2 s" can.

## 4. Matching

- **Gaps are the default.** `seq:` lets any other events occur between its elements: network
  traffic, logs, unrelated UI. There's no choice here, because an app emits events no pattern
  controls. `next:` is the exception, for "immediately". `without:` forbids specific events in a
  gap. When driving, gaps mean the app may emit anything between steps, but the driver causes
  only the pattern's caused events.
- **Different signals match independently,** including on overlapping or identical spans. Signals
  serve different purposes, so one event can belong to any number of matches.
- **A signal may match overlapping spans of itself.** Each event can **start** a match, and from a
  given start the signal takes the **earliest completion**. In A→B→A→B→A, `OptionReversal` matches
  three times (A B A, B A B, A B A), which is what an analytics count wants. What's excluded by
  default is the every-subsequence reading (with gaps, A₁ B₁ A₃ and A₁ B₂ A₃ would also count),
  which grows combinatorially. The complex-event-processing literature calls the default
  skip-till-next-match; `matches: all` could opt into the other where a use needs it.
- **Anchoring.** In recognition a match must lie inside one session; `anchor: session` also pins it to
  the session's start. A procedure starts from a known state: its leading states (§5.3).

## 5. Burrito, case by case

### 5.1 Lifting a raw event

```yaml
signals:
  - name: ChooseOption
    match:
      seq:
        - click: 'OptionGroup[name=$group] OptionButton[label=$option]'
        - state: 'OptionGroup[name=$group] OptionButton[label=$option][selected]'
          within: 1s
```

Recognized: each option click that took effect, yielding `group` and `option`. Procedure
`ChooseOption(group, option)`: click, then wait up to 1 s for the selected state, else fail. That is
the persona demo's hand-written `customize_item`. Its `guard:` becomes a policy option,
`idempotent`: if the trailing state already holds, do nothing.

### 5.2 Gates: what a driver must wait for and a recognizer gets for free

```yaml
  - name: AddItem
    match:
      seq:
        - state: {at: ItemDetail}
        - click: AddToCartButton
          gate: 'AddToCartButton[enabled]'
        - response: 'AddToCart[item_id=$item][cart_total=$total]'
          within: 3s
        - navigate: Cart
          within: 2s
```

A recorded click implies its target was there and usable: the user couldn't have clicked
otherwise. A driver has no such guarantee, so **every caused action waits for its target to be
actionable**: it exists, is visible, enabled, stable and not covered (the checks Playwright
performs). This is a property of the driver's actions, not something inversion writes into each
procedure, so it never appears in the notation. `gate:` is only for app readiness the target alone
doesn't show (data loaded, a debounce passed). Gates are checked when driving and ignored when
recognizing: a real trace already implies them.

`AddItem() → {item, cart_total}`: both captures come from a response the driver only observes, so
they are results. The signal is named `AddItem` because `AddToCart` is the request; event kinds
already disambiguate (`response: AddToCart` vs `signal: AddItem`), but distinct names read better.

### 5.3 Preconditions and postconditions

A signal's **leading states** are its precondition, and its **trailing states** its postcondition.

- **Availability:** a procedure is available when its precondition holds. That generalizes
  sightkick's per-view registration (`ensure_view`) to any state, and gives an agent an accurate
  "what can I do here" list.
- **Derived journeys:** if `A`'s postcondition implies `B`'s precondition, `B` can follow `A`.
  That computes sightkick's journey guidance instead of hand-writing it, and supplies the
  "declared effects" that `docs/scenario-testing.md` §11 says planning lacks.
- **Recognition:** leading states anchor where a match may start.

### 5.4 Repetition and lists

```yaml
  - name: CustomizeItem
    match:
      rep: {signal: ChooseOption, with: {group: $group, option: $option}}
      without: {navigate: '*'}
    yields:
      choices: [{group: $group, option: $option}]   # captures inside rep are lists
      final: last_by(group, choices)                 # a built-in aggregate
```

Procedure `CustomizeItem(choices: list<{group, option}>)`. Aggregates run over a finished match
and never steer matching (§8).

### 5.5 Comparing captures: the option reversal

```yaml
  - name: OptionReversal
    match:
      seq:
        - signal: ChooseOption
          with: {group: $g, option: $a}
        - signal: ChooseOption
          with: {group: $g, option: $b}
          where: $b != $a
        - signal: ChooseOption
          with: {group: $g, option: $a}
      without: {navigate: '*'}
```

Every event is caused, so it inverts: `OptionReversal(g, a, b)` performs a reversal.

### 5.6 Alternatives read two ways: placing an order

```yaml
  - name: PlaceOrder
    match:
      seq:
        - state: {at: Checkout}
        - signal: SubmitCheckout
        - one:
            - as: placed
              seq:
                - response: 'PlaceOrder[status=200][order_id=$id][order_total=$total]'
                  within: 3s
                - navigate: Confirmation
                - state: 'OrderId[text=$id]'       # the id the server returned
                  within: 2s
            - as: declined
              seq:
                - response: 'PlaceOrder[status=402][decline_reason=$reason]'
                  within: 3s
                - state: PaymentDeclinedBanner
                  within: 2s
                - state: {at: Checkout}
                  hold: 2s
    yields: {outcome: branch, order_id: $id, total: $total, reason: $reason}
```

`branch` is the name of the `one:` arm that matched. The arms are told apart by an observed
response, so what `outcome` becomes depends on the environment:

- **Where the response can't be caused** (analytics, a real site): `outcome` is a result.
  `PlaceOrder() → {outcome: placed, order_id, total} | {outcome: declined, reason}`.
- **Where a scenario can cause it** (test driver, §5.7): `outcome` is a parameter. The derived
  procedure for `PlaceOrder(outcome: declined)` is: arm `payment-declined`; perform
  `SubmitCheckout` (policy: click); wait up to 3 s for a 402 and bind `$reason`; wait up to 2 s for
  the banner; check the route stays Checkout for 2 s; return `{reason}`. For `placed`: no scenario;
  submit; wait for a 200 and bind `$id`, `$total`; wait for Confirmation; wait up to 2 s for
  `OrderId` whose text equals `$id`; return `{order_id, total}`.

`OrderId[text=$id]` compares the page with the server's answer. That's the case equality on
captures exists for.

### 5.7 Scenarios and environments

> **Superseded by §19.** `scenarios:` are gone. A fault or delay is now a named *condition*
> (`conditions:`, a parameterized signal over events the user can't cause), a check says
> `condition: {fail: {request: AddTodo}}`, and each environment's `condition:` binding says how it
> causes it (an app hook, or generic request interception). `environments: scenarios: [...]` became
> those bindings. What follows describes the design as it was first sketched; the effects idea
> survives as a condition's `observed:`.

A scenario is a fault or data condition a harness can arm, listed with its effects:

```yaml
scenarios:
  - name: payment-declined
    arm: {url: '?scenario=payment-declined', when: load}
    effects:
      - response: 'PlaceOrder[status=402]'
  - name: out-of-stock
    arm: {url: '?scenario=out-of-stock', when: load}
    effects:
      - state: 'MenuCard[itemName="Steak Quesadilla"][available=false]'
  - name: fail
    params: [path]
    arm: {url: '?fail={{path}}', when: load}
    effects:
      - response: '*[path*={{path}}][status=500]'
  - name: latency
    params: [ms]
    arm: {url: '?latency={{ms}}', when: load}
    effects: []                     # timing only; makes "before the reply" states observable

environments:
  analytics:                      # recognition over a Fullstory capture: events plus DOM state
    causes: []
    observes: [click, input, key, submit, navigate, request, response, message, appear, vanish, end, state]
  test-cli:                       # sightmap browser against a potemkin app
    causes: [click, input, key, submit, navigate, end]
    scenarios: [payment-declined, out-of-stock, fail]
    observes: [click, input, key, submit, navigate, request, response, message, appear, vanish, end, state]
  webmcp:                         # the runtime inside the page
    causes: [click, input, submit]
    observes: [appear, vanish, state]
```

- An effect makes the matching element **causable** in environments that can arm the scenario.
  Inversion finds the scenario whose effects cover an observed element it needs to cause.
- **Arming is a step.** `scenario: {fail: /api/issues}` arms a scenario at that point, and
  `scenario: {clear: fail}` clears it; a scenario armed `when: load` takes effect at the next page
  load. Its scope runs until cleared or the procedure ends. Hoisting to the start is the common case,
  which inversion does when a signal needs a scenario but doesn't place it: arm it before driving.
  A signal that tests recovery places both steps itself.
- **Latency is a parameterized scenario** (`latency(ms)`, armed by `?latency=`), not a URL literal in
  a check.
- `webmcp` can't see responses, so a procedure there loses its response checks. Lint reports that
  rather than dropping them silently.

Lint per signal and environment:

| Signal | analytics | test-cli | webmcp |
|---|---|---|---|
| `ChooseOption` | recognize | invert | invert |
| `AddItem` | recognize | invert | invert, no response check |
| `PlaceOrder` | recognize (outcome result) | invert (outcome parameter) | invert (outcome unseen) |
| `MenuLoadFailed` (5.9) | recognize | invert, via `fail` | no |

### 5.8 A round trip as completion: changing a quantity

```yaml
  - name: ChangeQuantity
    match:
      seq:
        - one:
            - as: up
              click: 'CartLine[name=$item] IncrementButton'
            - as: down
              click: 'CartLine[name=$item] DecrementButton'
        - response: 'UpdateCartQty[quantity=$q]'
          within: 3s
        - one:
            - state: 'CartLine[name=$item][quantity=$q]'
              within: 2s
            - vanish: 'CartLine[name=$item]'
              where: $q == 0
    yields: {item: $item, direction: branch, quantity: $q}
```

`ChangeQuantity(item, direction: up | down) → {quantity}`. The procedure returns after the server
answered and the line shows the answer, so the persona demo's stale read can't happen.

### 5.9 Faults a user can't cause

```yaml
  - name: MenuLoadFailed
    match:
      seq:
        - response: 'LoadMenu[status>=500]'
        - state: MenuLoadFailedBanner
          within: 3s
```

No caused event, so there's no procedure in analytics or webmcp. In test-cli, `fail` with path
`/api/menu` causes the response, and it becomes "load the menu with the fault armed; wait for the
banner".

### 5.10 Composition

```yaml
  - name: EnterAddress
    match:
      each:
        - input: 'TextField[label=Street] FieldInput'
          value: $street
        - input: 'TextField[label=City] FieldInput'
          value: $city
        - input: 'TextField[label=State] FieldInput'
          value: $state
        - input: 'TextField[label=ZIP] FieldInput'
          value: $zip

  - name: OrderOne
    match:
      seq:
        - signal: OpenItem
        - opt: {signal: CustomizeItem}
        - signal: AddItem
        - signal: GoToCheckout
        - each:
            - signal: EnterAddress
            - signal: EnterPayment
        - signal: PlaceOrder
```

A composite's derived parameters are its parts' unbound parameters, namespaced by part
(`OpenItem.name`, `EnterAddress.street`). Its results are its yields.

## 6. Procedures and checks

### Procedures

```yaml
procedures:
  - name: order_usual
    drive: OrderOne
    with:
      OpenItem.name: Classic Burrito
      CustomizeItem.choices: [{group: protein, option: steak}]
      EnterAddress: {street: 123 Main St, city: Denver, state: CO, zip: '80203'}
      EnterPayment: {card: 4242 4242 4242 4242, expiry: 09/27, cvc: '123'}
    policy: first
```

A signal can't be performed until every caused capture is bound: by the caller (a parameter), by
`with:`, or by the policy. `with:` binds into the parts. Binding some and leaving others open is
partial application, and an agent-facing tool is a procedure whose unbound parameters are exposed.
`policy: first` takes `each:` in written order, the first `any:` branch and the minimum `rep:`.

**`with:` may also pin a read.** A read binds from the page before acting; binding it in advance
turns it into a filter on the state it's read from, which is how a caller picks the instance to
act on: `ToggleTodo with: {text: Buy oat milk}` acts on that row and reads its `id` and `completed`
from it. Results can't be pinned, since they're what the app decides; an expectation about a
result belongs in `expect:`.

### Checks

```yaml
checks:
  - name: declined-card-keeps-you-at-checkout
    env: test-cli
    drive: {procedure: order_usual, with: {PlaceOrder.outcome: declined}}
    expect:
      signal: PlaceOrder
      with: {outcome: declined, reason: $r}
      where: $r != ''
    without: [NoConsoleErrors]

signals:
  - name: NoConsoleErrors
    match: {message: '*', where: level == error}
```

A check that fails today because of a known app bug says so with `xfail: WHY` (§14). `drive:` may
be a signal or a `seq:` of signals, each with `with:`; `expect:` may be a signal or any pattern.

`without:` on a check is the operator from §3 applied to the drive's span: no match of the listed
signals while it runs. The list form exists only so a report can name which one fired and so
checks can share them. Recognized in analytics, the same signals are defect signals.

## 7. Inversion rules

| In the signal | Recognized | Procedure, where causable |
|---|---|---|
| capture on a caused event | yield | parameter |
| capture on an observed event | yield | result |
| capture on a state reached before acting | yield | **read**: taken from the page, used by later elements |
| capture inside `rep:` | list of values | list parameter, list result, or list of reads |
| condition on an observed event | filter | expectation: wait, else fail |
| condition on a caused event | filter | parameter constraint |
| state | assertion | check it, or wait for it under `within` |
| caused event | event | act (the driver's own actionability wait comes first) |
| `gate:` | ignored | wait for it before acting |
| `one:` over caused branches | which branch | enum parameter |
| `one:` over observed branches | which branch | result variant; parameter if a scenario causes it |
| `any:` | which branch | policy's choice, not exposed |
| `each:` | any order | policy picks the order |
| `rep:` | list | list parameter |
| `opt:` | present or not | optional parameter group |
| `without:` over caused events | absence | the driver never does it |
| `without:` over observed events | absence | assertion over the span |
| `where:` | filter | parameter constraint if all its captures are caused, else an assertion |
| `within: T` on an observed element | at most T | **timeout:** wait up to T, then fail |
| `within: T` on a caused element | at most T | **deadline:** the driver must act within T |
| `after: T` on an observed element | at least T | **assertion:** fail if it happens sooner |
| `after: T` on a caused element | at least T | **delay:** the driver waits T before acting |
| `hold: T` | holds for T | check it keeps holding for T |
| `from: NAME` on a timing | measured from NAME | the clock starts at NAME |
| list state with a `where:` predicate | aggregate filter | read the list, then assert the predicate |
| `scenario:` step | — | arm or clear at that point |
| leading states | anchor | precondition; availability |
| trailing states | end | postcondition; journey edges |
| scenario effect needed but not placed | — | arm the scenario before driving (hoisted) |

**Correctness condition:** every run of a derived procedure, against an app that behaves as
specified, produces a trace its signal recognizes. A failed expectation is a trace the signal
rejects, which is what a check reports.

## 8. Staying total

- Patterns are regular, plus finitely many captures compared by equality and order (register
  automata). Matching and inversion are decidable.
- No recursion: the signal reference graph has no cycles, so every reference can be expanded.
- Arithmetic and aggregates are straight-line, over finished captures. Nothing computed steers
  matching or repetition; a counter that steered repetition would cross into Minsky-machine
  territory.
- **A `where:` never chooses a value.** It is a test, not a generator: no parameter is derived
  from it, and it never steers matching or repetition. Over parameters (a `where:` on a caused
  event whose captures the caller has all supplied) it is checked **before driving**, and a
  violation is refused at planning, naming the clause. Otherwise it is **asserted after the values
  are read**: on what a response said or the page showed, as a judgement of what the app did. A
  state's `where:` is the same kind of test: it filters the matches the page already has (the
  state holds when some match satisfies its captures and the `where:` together, §2) and supplies
  no value the page doesn't show.
- Procedures bound every repetition and every wait. Recognizers may use unbounded `rep:`, since
  they read a finite stream.
- Absence is bounded by a span or a time.
- Extension is by Go code: new event kinds, predicates and aggregates are Go functions required to
  be total and side-effect free (actions excepted). Predicates could follow CEL's model.

## 9. Partial runs: continuations and drop-off

The existing sightkick implementation is an experiment, and nothing in it constrains this design.
sightkick's runtime has a resumable executor (`packages/runtime/src/executor.ts`, spike
sites-10b3). `exec_actions` stops at the first action that doesn't resolve and returns
`completedThrough`, the interrupt (action, reason, current path) and the `remaining` tail, so an
agent can deal with the problem (dismiss a modal) and resubmit. It is shallow on purpose: the
continuation is the tail of a flat list.

With nested procedures the continuation becomes a stack, and because the language is total it is
**finite data**: per frame, the procedure, its position in the pattern (an automaton state), and
the captures bound so far. No closures, no interpreter state. That makes it serializable, readable
by an agent, and resumable.

What needs settling:

- **Timing windows across an interruption.** A `within: 3s` measured from the step before the
  interruption can't still hold after the agent's recovery. Proposal: a frame resumes from its
  **last checkpoint**, the most recent state assertion that held, and windows restart there. States
  are natural checkpoints because they can be re-checked; events can't be replayed.
- **Recovery that changes state** (the agent navigates away) invalidates the checkpoint. Resume
  then re-checks it and fails cleanly if it no longer holds.

The recognizer has the same object: a **partial match** is a stack of frames that stopped. Across
sessions, where partial matches of `OrderOne` stop is a funnel's drop-off report. One structure
serves both directions.

## 10. Persona notes (not designed)

A persona is a probabilistic procedure: a distribution over a signal's inversion class, so every
sample is a concrete procedure in the class and every run is a trace the signal accepts.

Refined 2026-12-14 (Doppelganger hackathon discussion; joel farm `/doks/topics/doppelganger.md`):
a single Markov chain with a weight per edge is the wrong policy for counts. A loop weighted 0.4
gives geometric repetition counts independent of session length, and real sessions don't behave
that way. So the policy has two parts:

- **Branches and orders** (`one:`/`any:` branches, `each:` orders): weights, estimated by counting
  which branch matched in recognized sessions.
- **Counts and length** (`rep:`): drawn jointly from one real session's profile row (its count of
  each repeated element and its length), which keeps their correlations.
- **Pacing:** dwell drawn from a measured fit, respecting `within:` deadlines so the sample stays in
  the class.

Estimation needs `rep:` in recognition (sightkick-703a) and captures of real sessions
(sightkick-ffa4); the notation and sampler are sightkick-58f1. Open: policies that target a derived
rate (reversals per item) rather than local weights; whether a persona's visible corpus (a mask:
full, partial, none) belongs to the policy, which only matters when an agent, not a procedure,
does the acting.

## 11. Open questions

1. **Settled: states are first class in recognition.** Recognition always runs over a Fullstory
   capture, never a bare event stream, so DOM state is available at any moment and a state can be
   evaluated directly. `appear`/`vanish` remain as events for patterns that want edges, not as a
   workaround.
2. **Data-dependent structure** ("for each customization group shown"): bounded iteration over data
   read from the page. It stays total but goes past regular patterns. Noted, not designed until a
   concrete need.
3. **Value normalisation.** An app may normalise what was typed (a card number with spaces), which
   breaks naive capture equality. Per-property normalisers, declared with the corpus, may be needed.
4. **Enumeration bounds** for coverage over `each:` and `rep:`.
5. **Surface syntax.** YAML for now. A compact text form for patterns can wait until the semantics
   settle.
6. **Fields as events or states** (§12, change 7): a pre-filled field the user accepts produces no
   `input`. A `set:` form that recognizes as the field's value at an anchor and inverts to "fill if
   different" is proposed, not settled.
7. **Property-level observability** (§12, change 8): an environment may see an event but not a
   property (a masked card number). Environments should list unobservable properties so lint can
   report them.

## 12. Paper exercise findings (sightkick-b4c8)

Cases: the Burrito signals above, checked against the live potemkin `village/burrito` and the
persona demo's corpus, plus eight existing end-to-end checks from a larger app, chosen for timing,
fault injection, capture comparison, lists, storage, history and multi-step flows (those cases are
written up in that app's own repo). Each was rewritten as a signal and inverted by hand with §7.

**Overall:** most checks translate mechanically. A check's waits are `within:`, its "stays true
for" is `hold:`, its "is gone" is `vanish:` or a negated state, and its variables are captures. The
gaps below are specific, and none of them needs a general-purpose construct.

### Notation changes

Changes 1 to 6 are folded into §2, §3, §5.7 and §7. Changes 7 and 8 stay open (§11.6, §11.7).

1. **Timing anchors.** "Read 0.8–1.5 s after the key press" is measured from an earlier element,
   not the previous one. Proposal: any element can be named (`as: press`) and a later `within:`,
   `after:` or `hold:` can say `from: press`. Still a timed regular expression (one clock per
   anchor).
2. **List-valued states.** The largest gap: many of the larger app's checks assert an order, a
   sequence or a set over a query's matches (sorted by priority, group headers in this
   order, relative order preserved). Proposal: `state: {list: QUERY, field: F, as: $xs}`, plus a
   small fixed set of total predicates (`seq`, `set`, `count`, `sorted_by`, `before`,
   `same_relative_order`). They are aggregates over one state, so matching stays regular (§8).
3. **Captures on states are reads.** `IssueRow[...] PriorityIcon[priority=$was]` binds a value from
   the page before acting. It's neither a parameter nor a result. §7 needs a row: a capture on a
   state the procedure reaches before any caused event is a **read**, made when driving and
   available to later elements.
4. **Scenarios are scoped steps.** One check arms a fault, observes the failure, then clears it and
   reloads to see recovery. Arming must be a step (`scenario: {fail: /api/x}`, `scenario: {clear:
   fail}`) with a scope; hoisting to the start is the common case, not the rule. Latency is a
   parameterized scenario (`latency(ms)`), not a URL literal in a check.
5. **Repetition rebinds.** Inside `rep:`, a capture binds afresh on each iteration (a list of
   values); equality holds within one iteration. State this in §2.
6. **More event and state kinds:** `reload`, `back`, `forward`; a view with route parameters as a
   state (`{at: 'Triage[issue=$sel]'}`); browser storage as a state (`{storage: KEY, path: P}`);
   whether navigation replaced or pushed history. All are observable to a CLI driver once the
   matching sightmap browser gaps close, and lint marks them unobservable in analytics.
7. **Fields: event or state.** Burrito's checkout pre-fills the address. A session that accepts the
   defaults has no `input` events, so `EnterAddress` as a sequence of inputs misses it. What the
   user submitted is the field's **state at submit**. Proposal: `set: {query: FIELD, value: $v}`,
   which recognizes as the field's value at the anchor and inverts to "fill if different".
8. **Property-level observability.** An analytics capture may mask values under privacy rules
   (card numbers). Environments need to say which *properties* are observable, not only which event
   kinds, so lint can report "`EnterPayment.card` can't be recognized from a capture".

### What the exercise showed beyond syntax

- **Captures remove hard-coded expectations.** A created record's id comes from the response
  (`$id`), so a check stops hard-coding the id it expects the server to assign.
- **The notation forces order questions.** "After the server replies, the toast and the row both
  appear" has no stated order, so it's `each:`. The existing hand-written check required the row
  within 1 s *after* the toast: an order the spec never stated, and the exact race that made it
  flaky until the app was fixed. Written as a signal, that mistake isn't expressible by accident.
- **Optimism is sequence.** "The edit shows before the server answers" is a state placed before the
  response in a `seq:`. The hand-written check gets the same effect only by slowing the network.
- **Writing the signal is writing the spec.** Burrito's declined-payment branch expects an error
  banner and no navigation. The live potemkin app shows no error UI at all: `placeOrder` throws an
  unhandled rejection on the 402. The signal surfaced a gap between what the app should do and what
  it does, before any code ran. (The sightkick repo's `examples/burrito` targets a different,
  older Burrito with `data-error` banners; the two apps differ.)
- **Names drift.** The persona demo's corpus calls views `ItemDetailView`, its selected option is a
  class (`is-selected`), and it has no property for a sold-out item (`MenuCard` is a disabled
  button). Signals reference whatever the corpus declares, so every assumed name in §5 is a corpus
  gap to fill, not a notation problem.

### Recommendation for the next step (adopted)

**Swap steps 2 and 3**: build the inverter before the
recognizer. The inverter can run against potemkin apps today through `sightmap browser` and be
compared directly with existing hand-written checks (same app, same assertions), so it gives the
fastest evidence about whether derived procedures behave. The recognizer needs Fullstory captures to
test against; it can follow once the inverter shows the notation holds up.

## 13. The CLI driver: rules settled by building it (sightkick-f700)

`sightkick signals run <app-dir> <signal> [--param k=v] [--scenario NAME[:args]] [--env test-cli] [--url BASE]`
walks the resolved AST (`internal/signals`: `plan.go` inverts, `run*.go` performs, `timing.go`
translates times, `match.go` matches log records) with policy `first`, against a session started with
`sightmap browser start`. It is the CLI backend of the inversion, not the IR: it reads responses, which the
runtime can't. It proved out on todo-next (`NOTES.md` there lists each run). What it settled:

**Plan, then run.** Inversion is pure: it yields a tree of steps (act, observe, state, arm, group, race,
enter/leave a part, collect a `rep:`), each tied to a *frame* that holds the signal's captures. Parameters,
pinned reads and the branch taken are bound at plan time; reads and results bind at run time. Planning refuses
what it can't do with a message that names the element: a missing parameter (`pass --param text=VALUE`), a
result passed as a parameter, a `where:` on a caused event that the parameters violate, a fault with no
scenario.

**Policy `first`, as built.** `each:` in written order (its observed children are each looked for from where
the group began, so their order in the app doesn't matter). `any:`: the first branch, recorded as a note.
`rep:`: the length of its list parameter, else `min`; fewer than `min` or more than `max` is refused.
`opt:`: runs only if its parameters are bound; some-but-not-all is an error. `submit:` and `end:` can't be
performed by this driver (a click or key does it).

**`one:` over observed branches is a race.** The driver polls the arms' first elements in written order and
takes the first that holds, so when two show at once the earlier arm wins; it waits the longest `within:` among
the arms (at least its default). The arm is bound as the signal's `branch` yield. If the caller supplies the
yield as a parameter (`--param outcome=declined`), only that arm is performed, and a scenario that causes it
is armed. Over caused branches there is no race: the enum parameter is required. A fault inside a race arm
needs no scenario, because it may or may not happen.

**Arming.** A scenario placed as a step arms at that step and takes effect at the next navigation. A scenario
the signal needs but doesn't place is hoisted: `--scenario` ones always; one with no parameters is armed for
the caller; one with parameters (`fail`) is the caller's to name, with the planner saying which. A procedure
that starts with `navigate:` carries the armed query itself; any other reloads the current page first.

**Time.** `within:` on an observed element is the timeout of `expect`, or the poll deadline for a log record.
It runs from the previous element's own moment (the response's arrival, the state's first hold), so the
driver's per-command latency (about 70 ms a `sightmap` process) is not charged to the app. `from: NAME`
measures from the named element's moment, and what has elapsed since comes off the wait. `after:` on an
observed element is an assertion on the record's timestamp (a response that came sooner fails); on a caused
element it is a delay before acting. `hold:` is `--for`. A total `within:` on a composite that contains
caused events isn't enforced (each command costs more than the budgets a signal states); the driver notes
it. A request's logged time is when it was sent; a response's is that plus its duration.

**Actionability and gates.** Before acting, the driver waits for the target to be present, visible and (if
its corpus component has a `disabled` property) enabled; a click on a disabled button otherwise reports
success. A `gate:` is waited for within the same budget. A gate also expresses "this action does
something": `ChooseFilter` gates on the button not being pressed, because pressing the current filter sends
no request.

**Every state is waited for, with a bounded default (sightkick-5e9c).** A state is a level the app has to
*render*, and what a response, a click or a load caused is rendered after the driver's next read has a chance
to beat it, the more so on a loaded machine. The first build read a state that followed a caused event once
unless it carried a timing (§13 said "leading states, and the first state after a navigation, are waited for;
other states are read once"), and that flaked: the driver saw the response, read `ItemCount` at once and got
the old count. The rule now is one rule, not three cases: **a state with no `within:` is waited for, bounded by
the driver's default wait (5 s, `DefaultWait`, `--wait-ms`)**, and passes the moment it holds, so a healthy app
pays nothing for the bound. The bound is long enough that load doesn't fail a healthy app and short enough that
a state that never holds (a real bug) fails inside one check's time; a signal that cares says `within:`.
Timings keep their meaning: an explicit `within:` replaces the default bound; `after:` is still a
not-before (the default only bounds how long to wait for it to start holding); `hold:` is still `--for`;
a negated state (`negate: true`) waits for the negation to hold, bounded the same way. What this does **not**
do is hide a bug: a wrong value fails when the bound runs out, with what the page showed. An untimed state is
therefore never "this must hold right now"; say that with `within:` and a short bound (`within: 50ms`).

**Captures.** A capture on a state binds from the first match; a later occurrence must be equal, and a
mismatch fails with both values. A pinned read is just a bound capture: it becomes a predicate on the state
it is read from. A value in a query that is empty can't be a predicate (sightmap omits an empty property), so
it becomes "the property is absent". A route parameter and a `url.query` property of a response (`:id` of
`UpdateTodo`, `filter` of `ListTodos`) aren't reported by the session daemon; the driver derives them from
the logged URL by the corpus's rule. Results are the signal's yields, as bound.

**Observed events and the logs.** A response must come after the step that should cause it: a cursor (log
index) moves to "now" at every caused event and past each matched record, so an earlier record can't satisfy a
later element. `appear:` and `vanish:` are levels here (present, gone): the driver sees the page between
commands, not the edge. `without:` over a span reads the log from the span's start; over `appear:` it samples
at the end. A run first checks the daemon is still recording (it logs a probe line and waits for it), so a
dead log reads as a dead session and not as an app that sent nothing.

**Failure reports** name the signal and element that failed, what was wanted and what was seen: for a
timeout, `expect`'s own message (what the page showed), then the requests and console errors since the step
before. A signal's `description:` is printed with it: `AddFails` says it is expected to fail today.

**Navigating.** `navigate: VIEW` loads the view's URL in the running session (the route's `:name`
segments and `url.query` properties filled from its predicates), carrying the query the conditions
in effect put there. It is the driver's own load **at any point of a flow**: `navigate: A`, a
state, `navigate: B`, a state is driven as written, and each load is its own action in the record,
stamped when it began. It is only the page's answer, and only observed, when an action (a click, a
key, an input, `back:`, ...) was the last thing done before it: `click: Link` then `navigate:
View` reads "the link took you there". After a load, or when nothing has been done, a `navigate:`
is a load. Lint, the planner and the analysis of each signal's captures share the one rule (`causedNow`), so the
route parameters of a later load are parameters, and recognition matches a person's loads, and the
page's own pushes and redirects, against the same element (a navigation the page made is never one
of a person's actions, §14). A signal that another calls reads its `navigate:` in the caller's
context: after an action it is observed, though the signal alone starts with a load.

**More caused events.** `hover: QUERY` is `sightmap browser hover` (the pointer rests there; a
hover a pattern doesn't name doesn't interrupt a drive); `focus:` and `blur:` are `browser focus`
and `blur`; `click:` with `at: {x, y}` clicks a point in the element's box, as fractions of its
width and height from the top left, for an element whose centre something covers (the driver reads
`left`, `top`, `width`, `height` and clicks absolute pixels with `browser click --x --y`); `back:`
and `forward:` go through `browser back` and `forward`, which wait for the page and fail when the
history has no entry (`history.back()` over `eval` stands in for a sightmap without them). Each
needs its kind under `causes:`, and a device can't hover, move focus or click at a point (lint
says so).

**The history watcher.** To read `{history: ...}` and to record the page's own navigations, the
driver registers one script with the session (`sightmap browser inject --persist`) that keeps the
Navigation API's account of each navigation from the start of every document. The daemon keeps
persisted scripts for the life of the session, so a run first looks for the script among `browser
inject --list` (by its size: the list carries no source) and registers it only if it is missing:
any number of `signals check` runs against one long-lived browser leave one copy, not one per run.
A sightmap that can't list persisted scripts gets it registered as before.

**`run --human`** paces a procedure's acts like a person: a short, varied pause before every act
but the first (lognormal, median 600 ms, 150 ms to 3 s), and `--human --seed N` on each sightmap
input command, so the pointer path, scroll and typing within an act are sightmap's. One seed
drives both, so a run can be repeated. The pace starts after setup (a `--given` or `--condition`
established through the UI doesn't use it up). Web environments only.

**Open after this build:** edges for `appear`/`vanish`; a total `within:`
over caused events; `idempotent`, the only policy besides `first` the dok mentions; the daemon doesn't report
URL-derived properties (a sightmap gap, handled in Go).

## 14. Checks: rules settled by building them (sightkick-2793)

`sightkick signals check <app-dir> [names...] [--url BASE] [--sightmap BIN] [--json] [--keep-going]`
runs each named check (default all). A check is **setup, drive, judge**:

1. **Setup.** Storage is cleared and the app reloaded with no scenario armed and reset to the check's
   fixture (`/?fixture=NAME`, §15), so a check starts from known data and doesn't depend on the one
   before. Whatever the check can't judge is
   refused here, before anything is driven.
2. **Drive.** `drive:` (a signal or a `seq:` of signals, with the check's `with:` and `scenario:`) is
   inverted with policy `first` and run exactly as `signals run` runs a signal. The driven signals'
   own expectations (their responses, states, `where:`) are judged by the driver as it goes; a
   failure there is the check's failure, reported as `drive: SIGNAL: ELEMENT`.
3. **Record.** What the drive did and saw becomes a **Record**: the actions it took, every network
   and console entry since the drive began, and **samples** of the page (below). The record knows
   nothing of where it came from.
   It begins with the page setup left, as a navigation nobody made (`landed`: `{at: VIEW}` reads
   it, no `navigate:` matches it, and it is not a person's action), and it holds every
   **navigation the page makes itself**: the driver reads the watcher's log (`push`, `replace`,
   `traverse`, §13) before it replaces the page and when the drive is over, and records each as a
   `navigate` event with its URL and how the page navigated. `{at: VIEW}` therefore sees an app's
   redirect (`replaceState` after `navigate: Root`) and a tab link's `pushState`, and reads and
   binds the route parameters off the URL by the corpus's most-specific-route rule. A driver's
   load is stamped when it began, so the redirect during it comes after it.
4. **Judge.** `expect:` is *recognized* in the record, not driven again. Each `without:` signal is
   recognized over the whole record, and any match fails the check.

One line per check: `pass`, `fail` (the app didn't behave as the check says), `error` (the check
couldn't be judged), `xfail` or `xpass`; then each failing element with `want:` and `saw:`. Exit is
non-zero if any check fails, errors or xpasses. By default the run stops at the first one;
`--keep-going` runs the rest.

`--file F` (the checks declared in that `.sightkick/` file), `--match PATTERN` (a name pattern;
`*` matches any run of characters) and `--shard I/N` (every N-th check of the selection, so N runs
cover it once between them, for judging in parallel browser sessions) narrow what runs, together
with `--env` and `names`, all repeatable; a selection that comes out empty is an error, not a
pass.

**Expect is recognition, not a second drive.** `Judge(check, record)` is a pure function of the
record. The unit tests feed it scripted records, and a recognizer over a Fullstory capture would
build its own record and call the same matcher (`recognize.go`). The matcher takes the signal's
events from the record: a `click`, `input` or `key` matches an action the driver took (its query
and literal values; captures bind to them and must agree); a `response`, `request` or `message`
matches a log entry by corpus name and properties, as the driver's own waits do. It uses the §4
rules: each event may start a match; from a start the signal takes its earliest completion; `seq:`
allows gaps and `next:` allows none; `within:` and `after:` are measured from the previous element
(or its `from:` anchor) on the records' timestamps; `where:` is evaluated on the bound captures and
the event's fields; `signal:` with `with:` pins what the caller binds.

**"Recognize over a trace" for a state the trace didn't observe.** A state is a level, and a trace
has events plus whatever was *sampled*. The rule:

- A state is judged only on **samples**: reads of the page that the record holds, each with the
  instant it was taken. Between samples nothing is known, so nothing is inferred (a value is not
  assumed to hold between two samples, and a flicker between them is not assumed absent).
- A state with `within: T` holds if **some sample in the window** satisfies it. A window with no
  sample at all is not a failed state but an **unobserved** one.
- An untimed state after an event gets the same window with the driver's default bound (5 s, §13): it holds
  if some sample in the 5 s after the previous element satisfies it. (It used to be judged on the first sample
  at or after the previous element, so a sample that beat the render failed a healthy app.)
- A **leading** state (before any event) is the match's precondition: the last sample at or before
  the match's first event.
- A pattern with **no events** (a state-only signal such as `EmptyFilter`) is evaluated once, on
  the **settled page**: the last sample, taken after the drive when two rounds in a row agreed.
- An unobserved state yields `error: can't judge X`, with the state named, never `pass`. A state
  that *was* sampled and doesn't satisfy the pattern is a `fail`, and `saw:` shows the rows the
  page showed.

The checker samples what the check's `expect:` and `without:` mention, on a connection of its own
while the drive runs (each state is read as its last component's rows, with its predicates removed;
the matcher applies the predicates and binds the captures), and again after the drive until the page
has settled: two rounds in a row agree, **and the app has stopped talking** (no request the corpus names
is still unanswered, and none was answered in the last 250 ms), bounded by 5 s. Agreement alone isn't
enough: a drive that ends the moment a response is seen leaves the page unchanged while the app's next
request (a write is followed by a reload of the list) is in flight, and a record sealed then lacks the
response the check's `expect:` is about.

**A drive that takes time.** The settle that ends a drive stops at two equal reads and 250 ms of
network quiet, which can fall between two things the app does (it asks the server five times, a
second apart, and shows its answer after the fifth). The checker therefore goes on sampling until
the longest `within:` of the signals the check expects has run out, counted from the end of the
drive, or until the expectation already holds in what it has recorded, whichever is first. A check
with no `within:` settles as before. A pattern with **no events whose states carry `within:` or
`after:`** is a sequence in time and is read as one, from the first instant every query it watches
has been read, each state waited for from the one before (it used to be a conjunction on the
settled page, which no page satisfies); a state-only pattern with no timing is a conjunction on
the settled page still.

**A driven record is polled, so `hold:` is judged over reads.** A hold (a positive state, or a
negated one, "not there for 500 ms") holds when the reads over its window are close enough to
stand for it: at least two inside it, none further than 500 ms apart, the record reaching its end,
and every read satisfying the state. Fewer or sparser reads are *unobserved*, never a pass; a
state shorter than the gap can be missed, as it can by the driver's own `--for`. After the drive
the checker reads the states that must hold, and only those, through the longest hold. A record
with a timeline (§20) is judged as before.

**Web storage** is sampled too: `sightmap browser storage get` while the drive runs and once the
page has settled (a sample is one row, `{value}`, or none for an absence), and the recognizer
judges those samples like any state: within the state's wait, binding a capture that `equals:`
names, an absence as an observed no-row. A pattern that reads storage is still refused for
captured sessions.

**What the matcher refuses**, as `can't judge`, up front (`CanJudge`), because a loose match would
pass for the wrong reason: `rep:`; `appear:` and `vanish:` (edges, which samples can't show);
`history` states (not sampled yet); a state whose query puts a capture or an index on
a component above the last (it can't be read before it is bound); `hold:` over a record with neither a timeline nor close reads (below); a total `within:` or `after:` over a composite; `submit:`/`end:`; a state inside a
`without:`; `each:` over more than five elements; a `with:` key that isn't a capture the signal binds.
A `without:` signal that can't be recognized is `can't judge`, not "none happened".

**Counting.** One match satisfies an `expect:`. A rule that must hold for every occurrence ("the
count follows each toggle") says how many occurrences: `expect: {seq: [{signal: CountFollows},
{signal: CountFollows}]}`. Two matches of the same signal on overlapping spans are two matches (§4),
so each response needs its own state. (A single `CountFollows` let a footer that counted completed
items pass whenever the wrong number equalled the right one once; see potemkin's planted bug 1.)

**`without:` on a console log.** The daemon logs an uncaught exception or an unhandled promise
rejection at level `exception`, not `error`, so a signal for "any uncaught error" says
`level == error or level == exception`.

**Expected failures: `xfail: WHY`.** A check carrying `xfail:` (a non-empty reason) is expected to
fail because of a known app bug. If it fails as a `fail`, it reports `xfail` with the reason and
doesn't fail the run. If it **passes**, it reports `xpass` and *does* fail the run, because the
marker is stale. An `error` (couldn't be judged, couldn't be set up) is never an expected failure:
`xfail` covers what the app does, not what the checker can't see. The marker lives on the check,
not the signal, because the same signal can be a good check elsewhere.

**Environment, scenario and policy at each layer.** The dok left room for each layer to add a
choice. As built: a *signal* adds none; a *drive* adds `with:` (parameters and pinned reads) and
`scenario:` (armed before it starts); a *check* adds `env:`, `fixture:` (§15) and `xfail:`. Policy stays `first`
everywhere. `scenario:` on a check and on the drive head both arm before driving.

**Open after this build:** a recognizer over Fullstory captures (build its Record; the matcher is
here); `rep:` in the matcher (edges and `hold:` came with the timeline of §20); a `with:` on `expect:` that states results (the
matcher binds them but a check can't yet compare them with a literal); `idempotent`; and the CLI
driver's reset is `navigate` plus a settle, which under a heavily loaded machine has once left a
click landing before the app was ready (seen once, not reproduced).

## 15. Fixtures: the data a check assumes (sightkick-3bb7)

> **Superseded by §19.** sightkick has no `fixtures:` any more: no `$fixture.` reference, no check
> `fixture:`, no `values` / `setup` / `relational` classification, no `unused` fixture finding. Seed
> data belongs to the app (in potemkin, `server/seeds.yaml`, loaded by the server). A check says
> `given:` a precondition, whose captures replace reading rows from a data file, and each
> environment's `establish:` binding says how to reach it. The section below is the record of what
> was built and why it was replaced.

Checks used to hard-code seed text and ids ("Buy oat milk", `seed-3`, "four todos, one completed")
that only a README table stated, so a builder couldn't know what data the checks assumed and a
check depended on it silently. A **fixture** is a named dataset the app can be reset to; the checks
name the one they assume and read its values instead of writing them out.

**Where, and why there.** `.sightkick/fixtures.yaml`, beside `signals.yaml`. It is the checks' side
of the contract, so it lives with the checks and not in the corpus (`.sightmap/` describes the page
and its API, which don't change with the data). Lint already loads every `*.yaml` under
`.sightkick/`; the file adds one top-level key, `fixtures:`, and could as well sit in `signals.yaml`.
A builder is handed the file by the rebuild kit. The app imports the same file (todo-next: a
two-line Vite plugin turns it into JSON for the Service Worker bundle), so there is one source and
nothing to keep in agreement.

```yaml
fixtures:
  seed:
    description: The usual starting list, as a first-time visitor finds it.
    TodoItem:
      - {id: seed-1, text: Buy oat milk, completed: false}
      - {id: seed-2, text: Water the ferns, completed: true}
  empty:
    TodoItem: []
```

`fixtures: NAME: ENTITY: [rows]`. An entity is named by a corpus **component or request** and a
row's fields are its **properties**, so the vocabulary stays the corpus's: lint rejects an entity or
field the corpus doesn't have, with a did-you-mean (`fixture.entity`, `fixture.field`). Rows are
in creation order. Values are scalars read as strings, as everywhere in signals. Entities of a
fixture are for the app to load; the checks read rows by position.

**Is a fixture a scenario? No: a sibling.** They share how they are *armed* and differ in what they
are.

| | scenario | fixture |
|---|---|---|
| is | a condition laid over a run (a fault, a delay) | the data the run starts from |
| armed | at any point, by a signal or a check; cleared again | once, before anything else; replaces the whole store |
| scope | until cleared or the procedure ends; several at once | one per check, for the whole check |
| reads at | the next page load, `?name=value` | the next page load, `?fixture=NAME` |
| observable effect | `effects:` an observer can recognize (a 5xx on the path) | none: it is state, not behaviour |

Treating a fixture as a scenario would have given it the wrong lifetime. A scenario can be armed in
the middle of a procedure and cleared; a fixture mid-procedure would throw away the state the
procedure built. It would also have claimed an `effects:` line it can't state ("the list has four
rows" is a property of the data, not something a driver causes), and made inversion ask which
scenario "causes" a row. Where they do overlap the mechanism is shared: a query parameter read at
load, applied by the driver at the reset. The same page load carries both
(`/?fixture=empty&fail=/api/todos`).

**Arming.** The app implements `/?fixture=NAME`: before it first renders, the whole store becomes that
fixture's rows, and the parameter is removed from the URL so a reload doesn't reset again; an unknown
NAME is an error the page can see. A check says `fixture: NAME`, default **`seed`** (a design that
declares fixtures and has no `seed` is an error, `fixture.default`: the default has to exist). The
checker's setup (§14.1) loads `/?fixture=NAME` after clearing storage; `signals run --reset
[--fixture NAME]` does the same. A design with no `fixtures:` loads the page as before.

**Reading.** `$fixture.NAME.N.FIELD`: row N (0-based, like a query's `#N`) of fixture NAME, its
field FIELD: `$fixture.seed.1.text` is "Water the ferns". A fixture that holds more than one
entity names it: `$fixture.NAME.ENTITY.N.FIELD`. It works anywhere a value does (a `with:` value, a
query predicate, `value:`, a scenario argument) and in a `where:` (`before($ids, $fixture.seed.0.id,
$fixture.seed.1.id)`). The index is a dotted segment, not `[N]`, because `[` is a YAML indicator
and would need quoting inside the flow mappings signals are written in. Lint resolves the whole
reference at load and writes the value into the signal, so the planner, the driver and the matcher
see a literal: nothing downstream knows fixtures exist. A bad reference is reported with the
part that is wrong: an unknown fixture, entity or field gets a did-you-mean, a row past the end says
how many there are (`fixture.unknown`, `fixture.entity`, `fixture.field`, `fixture.index`,
`fixture.ref`). A check that reads a fixture other than the one it is armed with is an error
(`fixture.mismatch`): it would drive a row that isn't there.

**Coverage.** A fixture no check is armed with is `unused`; `out-of-scope: {unused: NAME, why: …}`
excuses it, as for the other kinds. (A fixture a check reads but isn't armed with is the error
above, so "unused" needs no read-side half.) Two fixtures were enough for todo-next: `seed`, and
`empty`, which the empty-state check is armed with instead of driving the list to empty by clearing
it. The second makes the starting state the thing under test, which "clear everything, then look"
only approximates.

**Which checks depend on fixture values (the input to sightkick-38e9).** Lint's check table has a
`fixture` and a `depends on it` column, and `--json` carries `fixture`, `depends` and `reads` per
check. The rule is mechanical, over what the check *judges* (`expect:` and `without:`, through the
signals they reach) and what its *drive* uses:

- **`values`**: what it judges reads a fixture value (`list-is-oldest-first` says `before($ids,
  $fixture.seed.0.id, …)`). Its truth depends on the data being that data, so on a real captured
  session there is nothing to judge it against: it can't be judged there.
- **`setup`**: the drive acts on a named row (`ToggleTodo with: {text: $fixture.seed.0.text}`), or
  the check is armed with a fixture other than the default, but nothing judged reads a value. The
  fixture sets the scene; what is judged relates the run's own values to each other (the count
  follows the toggle, the server's `active_count` equals the footer's). It is judgeable wherever its
  *drive* pattern is recognized, with the scene as an observed condition (§5.7).
- **`relational`**: no fixture value anywhere and the default fixture: it holds on any data.

On 38e9, `relational` and `setup` checks are the natural experiments: anchor on a span where the
drive's signal is recognized, and judge `expect:` relative to it. `setup` ones need the anchor to
bind the row (a recognized `ToggleTodo` binds its own `$id`), which recognition does anyway.
`values` checks are reported `can't judge` there, with the references that make them so
(`reads`). 38e9's "scenario as an observed condition" has the same shape for a non-default fixture:
`empty` needs a recognizable description ("the first `ListTodos` response is empty") before an
`empty-list-says-so` span can be found, and until a fixture states one, `setup` on a non-default
fixture is conservative. A fixture could later carry such a description the way a scenario's
`effects:` does; the `observed` form was not built.

**Open:** a fixture's rows are checked against the corpus's properties, not their types (the
corpus has no types; sightmap-2ff2 would give value sets); the entity `TodoItem` is a component,
and the app maps its rows into the store by hand (`src/api/seed.ts`), so a field the builder
forgets to load shows as a failing check, not a lint error; nothing yet checks that the app loads
every fixture identically to what the file says (a check armed with each fixture and reading its
rows back, `unused`-style, is the natural next step).

## 16. Style and viewports: the look is the app's, compiled into plain checks (potemkin-580e, potemkin-e7e6)

The rebuild (potemkin-1170) passed every check with a card that had lost the reference's spacing and
section hairlines: nothing read the look. Joel's direction: the look is two layers, neither in
sightmap. **Rules** (colours, the type and spacing scale, radius, the hairline between sections,
who is emphasised over whom) are data keyed by corpus component names, and checkable through
computed style. **Composition** (what comes in which order, what is quiet and loud) is a short note
and one reference screenshot per viewport, loose on purpose: Joel is wary of too much guidance as
well as too little.

**Where it ended up: not in sightkick.** The first design put a `style.yaml` (tokens, viewports,
constraints, rules) in `.sightkick/`, and later behind a `style-file:` pointer. Both were removed
(potemkin-e7e6): sightkick owns signals, procedures, checks, recognition and environments, and does not
own what an app looks like or how it is built. A style constraint is only a **computed-style
observation**, and sightkick already runs observations. So the app's build tooling owns the design
data (potemkin: `village/todo/design/style.yaml`, compiled by `scripts/style-checks.mjs`) and emits
ordinary checks into a generated `.sightkick/style.yaml`, one per component per viewport, named
`style/COMPONENT@VIEWPORT`. sightkick has no `--style` flag, no style file and no style tests of its own.

**What sightkick provides, and it is generic**

- **Computed predicates** on a component query: `TodoApp[style:border-radius=8px]` is the computed CSS
  property, `TodoApp[box:width>=480]` the element's box (`x y left top right bottom width height`, viewport
  pixels). They take `=`, `!=`, `>=`, `<=`, `>`, `<`, are read by `sightmap browser get --props`
  (`style:NAME`, and the box fields bare), and compare **by meaning**: `#e2e8f0` is `rgb(226, 232, 240)`,
  `16` is `16px`, `bold` is `700`. The orderings read lengths and numbers. A property the page does not report
  is never equal, so only `!=` holds. They are judged on the settled page, in an `expect:`.
- **A check with `given:` and `expect:` and no `drive:`**: judge the page in the state a precondition
  leaves it. A look check is exactly that, so it runs, reports and scores like a behaviour check,
  and fails with the observation's own `want:` / `saw:`.
- **Viewports are environments.** `environments: NAME: {viewport: {width: 390, height: 844}, ...}`. Same corpus
  and signals; the environment's `causes:`, `observes:` and bindings say what can run, and its viewport
  says the size: every check run in it resizes the browser before loading the page (`sightmap browser tabs
  resize` persists across navigation and storage clears). A native (`platform: ios`) environment names none,
  and a look check is not runnable there (lint says so: a device tree has no CSS).

**Tolerance, by form.** What the first design wrote as `V`, `!=V`, `>=N`, `A..B` and `V~T` maps onto the
predicate operators: equality and `!=` compare by meaning, a bound is `>=`/`<=`/`>`/`<`, a range is two
predicates (`[box:width>=480][box:width<=560]`), and a tolerance is a range. "A hairline is the bottom border
of the section above **or** the top border of the one below" is `any:` over two states. A colour is compared
as the page computes it; a token is a value the compiler substitutes, so sightkick never sees it.

**What a compiled check looks like**

```yaml
checks:
  - name: style/TodoApp@desktop
    env: test-cli
    given: OnList
    expect:
      state: 'TodoApp[style:background-color=#ffffff][style:border-radius=8px][box:width>=480][box:width<=560]'
  - name: style/section-hairlines@desktop
    env: test-cli
    given: OnList
    expect:
      seq:                          # one `any:` per adjacent pair of sections
        - any:
            - state: 'TodoHeader[style:border-bottom-width=1px][style:border-bottom-style=solid][style:border-bottom-color=#e2e8f0]'
            - state: 'TodoInput[style:border-top-width=1px][style:border-top-style=solid][style:border-top-color=#e2e8f0]'
        - any: [ ... ]              # TodoInput | TodoListBody, and so on
```

A constraint holds when the component is there and **no match violates it**, so a constraint compiles to a state
for the component and, for each property, a `negate: true` state with the violating predicate
(`TodoApp[style:border-radius!=8px]`). That is why a range is two such states and `!=none` is `=none` negated.

**What stayed out, and why.** Composition: where things sit, how a row is laid out, the order of
sections beyond "what is between what". A rule belongs in the design data if a builder can be told it in
a sentence and a check can read it from computed style; a layout that only a picture says goes in the
screenshot. `box-shadow: !=none` stops there: the exact shadow is a look, not a rule. Style is not
mandatory: a component the data does not mention is unconstrained. Not built: `:hover`/`:focus` states (a check
needs the state reached first); real mobile emulation (touch, `hover: none`, device scale: sightmap-6832);
screenshot comparison (a visual diff would be the third layer, and it is flaky and overconstraining, which
is the point of keeping the screenshot loose).

**What it caught** (todo, planted bugs 7-11, scored with a fresh vite per plant, unchanged by the move):
losing the hairlines fails the hairline checks (at both viewports); a wrong card radius fails `TodoApp`;
collapsing the spacing fails header, input and row; flattening the emphasis (title body-sized, a done row as
dark as a to-do one) fails `TodoTitle` and the done row's text; a footer that cannot wrap fails only the
mobile `ClearCompletedButton` (`right 413 > 390`). No behaviour check failed under any look plant and no style
check under any behaviour plant except plant 5 (the empty status never shows), whose `ListStatus` style
checks have nothing to read; the manifest lists them for it.

**Open:** nothing yet judges the screenshot against the app; the check of a pseudo-state; mobile emulation
proper (sightmap-6832); a style read on iOS needs resolved style in a snapshot (sightmap-d7fb); and
whether a corpus component's `tags:` (the gallery uses them) could say which ones the look must cover.

## 17. A device backend: the same signals against a native app (sightkick-084c, potemkin-1dfe)

The corpus, the signals and the fixtures that specify todo-next also specify a SwiftUI build of it
(`native/todo-next-ios`, over the same API). `sightkick signals check village/todo-next --on test-ios`
runs the 16 behaviour checks through `sightmap device`; all pass, and the planted bugs are caught by the
checks the web manifest names. The 31 style checks are skipped: a device snapshot has no computed
style. What this settled:

**A backend is chosen by the environment, not by a flag.** An environment says `platform: ios`
(SEP-0014's word; default web). `signals run --env E` and `signals check` build a `CLIBackend`
(`sightmap browser`) or a `DeviceBackend` (`sightmap device`) from that platform; the planner, the
runner, the checker and the matcher don't know which. `--on E` runs every check in environment E
instead of its own `env:`: the same checks on another platform. An iOS environment that names a
`viewport` is a lint error (`resolve.platform-viewport`): a simulator has the size of its device.

**What the device backend does itself, each a filed sightmap gap.** `device` has `click`, `fill`,
`key`, snapshots carrying the corpus's components and properties, and logs. It has no `expect` or `get`
(sightmap-dbdb), so the backend polls `snapshot --json` (30 ms) and evaluates a component query and
`expect`'s conditions over the tree (`device_tree.go`, pure, tested on a real captured snapshot): a
descendant chain, `#N`, `=`, `^=`, `*=`, `!=`, orderings, absent (`NAME=`), `--gone`, `--for`,
`--not-before`. It classifies console records against `messages:` itself (sightmap-a32d) and turns
os_log levels into the corpus's (`info` is info, the app's own `default` is warn, `error` and `fault`
are error, stderr is error). It reads network entries with the daemon's `matches` and `props`, which are
the same as the browser's, only with the `get-task-allow` entitlement (HAR): `Live()` says so when the
source is off, instead of the browser backend's probe line (an app can't be asked to log one).

**A load is a relaunch; the query is the launch configuration.** The environment's scenarios
(`fail`, `latency`, `unknown-fixture`) and the fixture are armed by a URL's query on the web. On a
device nothing is a URL, but the query is the whole of what a load carries, so `Load(url)` writes the
query to one UserDefaults key (`potemkinParams`, the key every app under `native/` already reads) with
`simctl spawn defaults write`, then `device relaunch` (sightmap-69bb: `device` takes no launch
arguments). The app applies `fixture=` once, before the first load, with the web's own
`POST /api/__fixture__`, and sends every other parameter with each API call, as the web's `register.ts`
hands them to its worker. Every scenario and fixture therefore has one implementation, the web's: the
native server (`native/todo-next-server`) loads the app's `routes.ts` and `fixtures.yaml` through
Vite's SSR runner and adds the worker's latency and fault layer.

**One corpus, two views; the binding is a view.** `views/todo-ios.yaml` defines `TodoScreen`, whose
components have the same names and properties as `TodoList`'s, found by accessibility identifier.
Signals, fixtures and checks never name a selector, so they are untouched. `environments.yaml`
(SEP-0014) says which view exists where. Not one view with a selector list: a property's `extract` is a
single object, and `TodoItem.id` differs (`data-id`; an identifier's tail). Not a separate corpus: it
would restate every request and message. The cost is a convention (the two views keep the same
vocabulary) that nothing yet lints (sightmap-51f6). Everything a consumer reads per component, such as
the gallery check, filters by environment.

**What a device can't do is an environment fact, not a failure.** `test-ios` lists what it can cause
(no `submit`, no viewport, no hover) and which scenarios it arms. `Checker.On` asks the same lint the
`check.cannot-run` diagnostic uses (`RunsIn`) before driving, and a check the environment can't
perform is `skip`: it never fails a run. Every style check is skipped on iOS the same way. The
lint is what said "hover" is unreachable on mobile before this existed (§16); it now has a verdict
that a run acts on.

**What a native app has to do to be driven** (each found building it, README of the app):

- `get-task-allow` in the target's entitlements, or the network log has no paths.
- Identifiers on leaf controls; a container's identifier reaches the tree only through
  `.accessibilityElement(children: .contain)` and only in `start --probe`'s tree. A descendant query
  (`TodoItem[id=X] TodoCheckbox`, which the web corpus names) therefore needs the probe (sightmap-64e6).
- An empty text field must read `value` absent: SwiftUI exposes the placeholder as the value
  (sightmap-40b3), so the app draws it.
- Autocapitalisation and autocorrect off, or "hello" is stored as "Hello".
- An uncaught error is a dead process on a device. The backend reads "the app has exited" as a console
  record at level `exception`, so `UncaughtError` (the corpus's name for it) is a real defect signal
  there; the planted crash is caught by it.

**What the runs showed.** 16 of 16 behaviour checks pass; a check takes 8.5 s on average on iOS (a
relaunch is ~2.5 s, a click ~0.6 s) against 3.3 s on web. Two bugs were found by the first runs, one in the app and one in the
backend: the app percent-encoded the launch query twice (`fail=%252Fapi`), so no fault was ever
injected and all six failure checks failed identically (the app's `Config.swift` now reads the
setting as an already-encoded query); and a `--probe` snapshot taken as the list
rendered took a full second, so a `within: 1s` read straddled the change. The backend now re-reads once
when a read began inside the budget and ended after it.

**Open.** A style layer on iOS needs resolved style in a snapshot (sightmap-d7fb). `appear:` and
`vanish:` are levels here as on the browser. `reload` is a relaunch with the same query, and a state
that outlives a relaunch (the app's own storage) isn't reset: todo-next keeps its data on the server, so
it doesn't bite (sightmap-69bb has the wanted `--fresh`). Running two sessions at once (web and iOS)
shares the one server's store: the checks run one platform at a time.

## 18. One server, an instance per client: arming is a session (potemkin-5904)

todo-next's backend was the web app's Service Worker, and the iOS app borrowed it through a Node copy
that loaded the same `routes.ts`. Both now talk to one module, `village/todo-next/server/`, and that
changes how a load arms a fixture and a fault (§15's "reads at the next page load, `?fixture=NAME`",
§5.7's `?name=value`, §17's "the query rides on every API call"). The rule, one for both backends:

**A load starts a session, and the session carries the query.** A page load (web) or a relaunch (iOS)
makes one call, `POST /api/__session__?fixture=NAME&latency=N&fail=SUBSTR&failStatus=CODE&scenario=ID`,
with the load's query. The server answers with an **instance**: a store loaded from the fixture, and the
faults, latency and scenario, owned by one client. Its key comes back in the body and as a cookie; a
browser's `fetch` carries the cookie unchanged, a native app sends `X-Potemkin-Instance`. Every other
`/api` call needs the key (no key is 401: there is no shared store to fall back to). So what §17
called a per-call query (`fail` on every request) is now per instance, set once; what §15 called
`__fixture__` (reset the one store) is a call on the instance, and `__session__` with a key re-arms it
(its faults and latency are replaced; its rows change only when a fixture is named).

**What the checker and the device backend do.** Nothing changed in their contract: `Load(url)` still
puts the query where the app reads it (a URL on the web; `potemkinParams` on a device), and the app
turns it into the session call. The device backend's comments say so; the app, not the backend, makes
the call, which keeps one rule for both. A check's scenario arming (`?fail=...`) is therefore still
"the load's query", and a relaunch is a new instance, so state does not leak between checks on iOS
(§17's "state that outlives a relaunch" is now only the app's own storage, which todo-next has none of).

**Isolation is the point.** The Service Worker gave every browser profile a world of its own for
free; a server does not, so the instance does it. An instance is a `Map` and a config: measured about
2 KiB of heap each after a collection (about 38 KiB resident each with the HTTP traffic and allocator slack), 1000 live at once. They expire when idle
(30 minutes) and are capped (1000, refused with 503 rather than evicting a live one). Two check sessions
against one server at the same time (two browsers, 47 checks each) run clean and the server peaks at
96 live instances: §17's "the checks run one platform at a time" is no longer needed, web and iOS
can share a server.

**Planted bugs move with the module.** A plant in `server/routes.ts` is the same bug for every client:
the web checks and the iOS checks catch it by the same names (`checks/planted/server/`). The two
behaviour plants that used to patch the web's `routes.ts` (the `completed` filter, clear completed) are
server plants now.

**Where the design lives.** `village/todo-next` keeps `design/sightmap`, `design/sightkick` and
`design/look`, and a `sightkick.yaml` at the app root (`sightkick: design/sightkick`, `sightmap:
design/sightmap`, relative to the file) tells `sightkick` where to look. Without the file the old
`.sightkick/` and `.sightmap/` beside the app are still the default; a layer's own `corpus:` key still
wins. `sightmap browser|device` take the corpus directly (`--sightmap-dir`), as before: sightkick
passes the resolved directory.

**Open.** Instances are not persisted (a restart drops them and a client's next call is a 401). The
session key is 48 random bits in a cookie: it keeps clients apart, it is not authentication.

## 19. Preconditions, conditions and bindings (sightkick-33cd)

Joel's line: sightkick says **what must hold** and **what the app does**; the app says **how to get
into that state**. A check no longer names data. It names a *precondition* (a state in the signal
vocabulary, which may capture values) and, for a fault, a *condition* (a named signal over events the
user can't cause). Each environment *binds* those names to an app hook, a launch parameter, a
procedure through the UI, or generic request interception. sightkick runs the binding and then
**verifies** it did its job, so a hook that stopped working fails as an *error*, not as a mysterious
failure and never as a pass. This replaces `fixtures:` (§15) and `scenarios:` (§5.7). It was built on
village/todo, which is its exemplar (potemkin `village/todo/.sightkick/`).

### Where things live

`.sightkick/*.yaml` is still every file merged, and nothing depends on a name. The convention is by
purpose, signals versus testing:

| File | Holds |
|---|---|
| `signals.yaml` | `signals:`, the behaviour vocabulary. Enough for recognition in captured sessions and WebMCP; it names no seed, hook or fault. |
| `checks.yaml` | `preconditions:`, `conditions:`, `checks:`, `out-of-scope:`. |
| `environments.yaml` | `environments:` with their bindings. |

(There is no style layer in sightkick: §16.) Seed data is not in this directory at all.

### Preconditions

```yaml
preconditions:
  - name: OnList
    holds:
      - at: TodoList                       # a view; `at:` and `state:` are the two forms
      - state: 'ListStatus[status=loading]'
        negate: true
      - state: FilterBar
  - name: HasOpenTodo
    extends: OnList                        # the parent's states hold first
    holds:
      - state: 'TodoItem[completed=false][id=$id][text=$text]'
    yields: {id: $id, text: $text}
```

`holds:` is a list of zero-width states in the signal grammar (§2): `state:` takes anything a state
takes (a component query with predicates, `{list: ..., field: ..., as: $xs}`, `storage`, `history`),
`at:` a view, and `negate: true` flips either. A capture on a state binds the **first** match, which
on a known seed is deterministic and in a capture is exactly "some open row". `extends:` chains (a
cycle is an error). `yields:` names what a check may read.

A `holds:` item takes a `where:` like any state: `- state: 'Team[id=$team]'` with `where: $team !=
$primary`, or `- {list: Project, field: team, as: $teams}` with `where: count($teams) > 1`. The
state holds when some match satisfies its captures and the `where:` together (the first such match
binds); a precondition whose `where:` nothing satisfies is "precondition not met", and `given:` is
recognized the same way at the start of a span. Lint checks the `where:` against what the states
before it bind.

A check says `given: HasOpenTodo`. The yields are in scope for its `drive:` (`with: {id: $id}`) and
its `expect:` / `without:`. A drive step may name a result for later steps with
`yields: {id: $older}` (it is `with: {id: $older}` on a result), which is how
`list-is-oldest-first` says "the first row I added is before the second".

**In a test:** the environment's `establish:` binding runs, then every state of `holds:` is verified
against the page, in order, parent first. A state that doesn't hold is an **error**, `precondition not
met: HasOpenTodo`, with the state and what the page showed. It is never `fail`: an `xfail:` check with
an unmet precondition is still an error.

**In recognition:** `given:` is recognized at the **start of the drive's span**. The precondition's
states are the span's leading states, judged on the last sample at or before the span's first event
(§14's rule for a leading state; `at:` is read from the record's navigations). A record that never
sampled a state before the span starts says *unobserved*, not *held*.

### Conditions

```yaml
conditions:
  - name: fail
    params: [request]
    observed: {response: '{{request}}[status>=500]'}
  - name: latency
    params: [request, ms]
    observed: {response: '{{request}}[duration>={{ms}}]'}
```

`observed:` is any match pattern (a `seq:` can say "answers out of order"). A check instantiates it:
`condition: {fail: {request: AddTodo}}` (or `{fail: AddTodo}` for a one-parameter condition) makes
`{response: 'AddTodo[status>=500]'}`. `{{param}}` is substituted in the pattern's strings and the
range operators survive. Parameters name corpus requests, not URL paths: paths are the app's
business, and the binding derives them.

**In a test:** the environment's `condition:` binding runs, then the check drives, then the drive's
record must **recognize** `observed:`. If it doesn't, the result is an **error**, `condition not met`,
named first (a drive that then failed waiting for the faulted response is explained by it). So a
`?fail=` that silently stopped working can't make `add-fails-keeps-the-text` pass.

**In recognition:** a span counts only if `observed:` occurs inside it.

Conditions replace scenarios, and the arming code went with them. The planner no longer hoists a
scenario, and `needScenario` is gone: a fault the signal observes is an ordinary observed response,
and which environments can cause it is lint's runnability table, not a planner error. `--scenario`
became `--condition NAME[:k=v,...]` (and `--given NAME`) on `signals run`.

### Bindings

`environments.X.establish: {Precondition: binding}` and `environments.X.condition: {Condition:
binding}`. One kind per binding:

| Kind | Example | Meaning |
|---|---|---|
| `url:` | `'/?fixture=seed'`, `'?fail={{path(request)}}'` | Load the URL. An `establish` URL is a path and query; a `condition` URL is a query added to the page's. Templates: `{{param}}`, `{{path(param)}}` (the corpus route of the request the parameter names, up to a `:id` segment, so `/api/todos/` for `UpdateTodo`), `{{method(param)}}`. |
| `http:` | `{method: POST, path: '/api/__fixture__?name=empty', body: '...'}` | Call the endpoint from the page (its own cookies), then load (a precondition) or just call (a condition). Method defaults to POST. |
| `launch:` | `{fixture: seed}` | A device's launch parameters. Maps onto what the device backend already does: the query written to `potemkinParams`, then a relaunch. |
| `procedure:` | `{procedure: [AddTodo, ToggleTodo], from: OnList, with: {text: A done row}}` | Perform signals through the app's own UI, starting from another precondition (`from:`). `with:` entries apply to every signal that has that parameter; a step may be `{signal: S, with: {...}}`. Fine for the last step, not for bulk state. Only establishes. |
| `driver:` | `{intercept: '{{request}}', status: 500}` or `{delay: '{{ms}}'}` | Request interception through sightmap's `browser intercept add REQUEST [--status N] [--delay MS] [--abort]`. Only causes a condition. Rules are removed after each check (`intercept clear`). A sightmap without the verb is "not supported by this sightmap", an error. |
| none | | The check isn't runnable as a test there (lint says `-`). |

A binding for a name that doesn't exist, a template that names no parameter, `launch:` on a web
environment, `url:` on a device, a procedure cycle, a `from:` that isn't a precondition: each is a lint
error with a did-you-mean where a name was wrong.

**`establish:` may yield.** A binding may carry `yields:`, values the app knows and no state of
the page shows: `HasFormer: {url: '/issue/WEB-77?fixture=seed', yields: {former: WEB-77}}`. A
precondition yields it like any capture (`yields: {former: $former}`) when no state binds
`$former`; every environment that establishes the precondition must then say it, and a check given
the precondition reads `$former` as usual. A yield a state shows can't also be supplied. A check
that reads a supplied value can't be recognized in a captured session (lint says so under the
table, and `signals recognize` refuses it).

**`driver:` takes `nth:`.** `driver: {intercept: '{{request}}', status: 500, nth: 2}` intercepts
only the Nth matching request (from 1); the earlier ones go through untouched, so a check can let
an archive through and refuse its Undo, which is the same request. It runs as `sightmap browser
intercept add REQUEST --skip N-1 --times 1`; lint checks that `nth` is a whole number from 1.

**An environment can extend another.** Environments that differ in a viewport and a binding or two
needn't repeat a hundred bindings:

```yaml
environments:
  test-cli:
    causes: [click, input, key, navigate, reload, end]
    observes: [click, input, key, navigate, request, response, message, state]
    viewport: {width: 1280, height: 800}
    establish:
      OnList: {url: '/?fixture=seed'}
    condition:
      fail: {url: '?fail={{path(request)}}'}
  test-mobile:
    extends: test-cli
    viewport: {width: 390, height: 844}
    establish:
      OnList: {url: '/?fixture=seed&mobile=1'}   # replaces the parent's, by name
```

The child inherits the parent's `establish:` and `condition:` bindings, adds its own, and
**overrides a binding by its key**: a name both bind keeps the parent's place in the order and
takes the child's binding. `causes:`, `observes:`, `viewport:` and `platform:` are inherited
unless the child sets them, and then the child's value **replaces** the parent's whole (`causes:
[]` is a value: it causes nothing). Anything else environment-level follows the same rule, a child
replaces. Environments chain (`extends:` a child). An unknown parent (`env.extends-unknown`, with
a did-you-mean) or a cycle (`env.extends-cycle`, naming it) is a lint error, and the environment
that names it inherits nothing.

The environment is resolved once, as the file is loaded, so lint, the runner, coverage and
recognition all see the resolved environment and `extends:` is not looked at again. An inherited
binding is checked once, in the environment that wrote it, not again in each child, with two
exceptions: a `procedure:` binding (its `from:` chain runs in the child's bindings) and any
binding where the child changes `platform:` (a `url:` that is right on the web is an error on a
device).

**Order, as built.** Reset (clear storage, resize); establish the precondition on a *healthy* app
(the hook, then any procedures, which run without the condition so a fault can't break the setup);
verify `holds:`; then cause the conditions (a `url:` or `launch:` condition is carried by the drive's
load, or by the reload the runner makes before a drive that doesn't start with a navigation; on a
device that relaunch keeps the establishing launch parameters, because a relaunch is a new server
instance); drive; verify `observed:`; judge `expect:` and `without:`.

### `expect:` and `without:` take patterns

Both take a signal name **or any match element**: `state:`, `where:`, `seq:`, `within:`,
`response:`, ... The recognizer already judges patterns (§14); the parser now accepts them, and there
is one evaluation path. A pattern earns a signal name when it is worth recognizing alone or is used
in several places (`OldestFirst` and `EmptyFilter` were predicates one check asserted: they moved
inline). Inline patterns read the captures the check has in scope.

### Lint

Per check and environment, how it can run:

| Mode | Means |
|---|---|
| `test` | `given:` established and verified, condition caused and verified, drive performed |
| `test (procedure)` | the same, with a precondition reached through the UI |
| `test (driver)` | the same, with a condition caused by request interception |
| `recognize` | the environment only observes: the check is found in captured sessions |
| `-` | neither; the reason is printed under the table |

A check naming an environment where it is `-` is an error (`check.cannot-run`). `--on ENV` skips what
isn't `test` there. Coverage: a precondition no check is given (and none that extends it), or a
condition no check runs under, is `unused` (and `out-of-scope: {unused: NAME, why: ...}` excuses it).
The fixture classification (`values` / `setup` / `relational`) is gone; captures replace it. A check
that reads a list's order inline counts for the `unordered` finding.

**The signature.** `signals lint` prints, under each signal's name, one line of what it is made of
for a caller: `params: … reads: … results: …` (`-` for none; a list capture is `name[]`). *Params*
are what the caller supplies, *reads* what the procedure takes off the page before acting (and a
caller may pin, §6), *results* what the app decides, as §7 sorts them, so a reader sees at a
glance that `ChoosePickerOption` has `reads: property, label`. `--json` carries the same three
lists on each signal (`params`, `reads`, `results`). A call-site `yields:` that names something
the callee doesn't yield is a lint error, `yields.unknown`, as a `with:` that names nothing the
callee can take is `with.unknown`; a check's `drive:` steps are held to both.

### What the exemplar showed

- **Verification earns its keep.** A bad seed name (`/?fixture=emtpy`; the server falls back to
  `seed` with one warning) gives `precondition not met: EmptyList: want no TodoItem, saw 4 matches`.
  A `?fail=` for the wrong path gives `condition not met: fail(request=AddTodo)`, with the responses
  the drive did see. In neither case does the check pass.
- **A timer and the log disagree by a millisecond.** A 2000 ms delay is logged as 1999 ms, so
  `latency` takes `min` (the least that counts as seen) beside `ms` (what the binding asks for).
  The first run of `loading-shows-status` failed on exactly this, as "condition not met".
- **A procedure binding needs `with:`.** `MixedList` through the UI is two adds and a toggle, which
  needs different texts for the rows, so it is three steps with their own `with:`.
- **Recognition.** A capture's checks are reported by `signals recognize` as natural experiments, each
  span with its binds, counted or not, and whether `given:` held where it started.
- **Left open.** Which row a capture picks is "the first match" (no `pick:` yet). One hook that
  establishes several preconditions is written once per precondition. A potemkin binding set shared
  by every app would keep `?fixture=` and `?fail=` in one place. Invariants (shared predicates judged
  over any record, such as `UncaughtError` and `CountFollows`) are deferred (sightkick-985d).

#### 2026-12-13T21:10:20Z

*signals-design*

§19 Preconditions, conditions and bindings added; §5.7 (scenarios) and §15 (fixtures) marked superseded. Built in sightkick 5b1d25f and 5f48a0d, exemplified by potemkin village/todo (24f5f1fa).

#### 2026-12-14T01:11:29Z

*signals-design*

§16 rewritten: style is compiled by the app's build tooling (potemkin shared/design/style-checks.ts) into ordinary checks over computed-style predicates; sightkick's style-file:, tokens/viewports/style/rules, style.go and its tests are removed (potemkin-e7e6). sightkick 7b066f1.

## 20. Natural experiments: the checks judged over captured sessions (sightkick-38e9)

A check is `given:` + optional `condition:` + `drive:` + `expect:`/`without:`. §19 said the same
check runs two ways. This section is the second: **a natural experiment**, where a person did the
driving and the check is *found* in what they did. `sightkick signals check APP --capture FILE
[--capture FILE ...] [--json]` (chosen over `recognize --checks` because it is the same verb with
the same checks and the same verdicts, only the evidence differs: a live session or a recorded one;
`recognize` stays "what do the signals find", with no verdicts).

| | test (a drive) | natural experiment (a capture) |
|---|---|---|
| `given:` | established, then **verified** | **recognized** where the drive starts |
| `condition:` | caused, then verified | counts only if its `observed:` **occurs** in the window |
| `drive:` | caused | **found**: what the person did |
| `expect:`/`without:` | judged over the drive's record | judged over the window |

### What a capture must hold for recognition to be sound

The recognizer can only say a state "held at the start of a span" if something watched the page
before the span started. The first design of the old demo capture sampled in two loops around the
actions, which left `given:` states (`ListStatus[status=loading]` negated, `FilterBar`) never
sampled before the first event: 3 of 15 checks counted, and 8 said *unobserved* (correctly). The
rule that fixes it, without weakening it:

- **Samples are a change-driven timeline**, a sample of every watched query *at every change*,
  not around actions. sightmap's `browser watch` produces it (one in-page MutationObserver plus
  input/focus/transition events; one extraction serves every query; a read that straddles a change
  is redone). A state **holds from its sample until the next sample of that key**.
- **`coverage` says where the timeline is complete**: intervals in which every change made a sample
  and every watched query has a first sample. A navigation, reload, or watcher outage ends an
  interval; the next starts with a fresh sample of everything (`fresh`, `prev` on the watcher's
  lines). Outside coverage nothing is known, and across the boundary nothing is inferred.
- Actions are stamped when the input *began*; the network and console logs must be complete (the
  daemon starts logging a moment after a session starts: wait for a probe line before the first load).
- A capture with no `coverage` is the older one: samples are reads at instants (§14's rule), edges and
  `hold:` are refused. It still works and judges fewer checks. That keeps a recorder that can't
  watch every change honest: omit `coverage`, get "unobserved", never a wrong pass.

The format is `docs/capture-format.md` in sightkick: the contract a Fullstory adapter targets.

A capture's `navigate` may carry `url` and `history` (`pushed` or `replaced`), and a top-level
`url` names the page it began on; a `navigate` with no URL says which view, and a state that reads
a route parameter is *unobserved* on it. `{at: VIEW}` is judged from these. Its actions may
include `hover`, `focus` and `blur`, which are recognized like a click, and a sample of a
component may carry the properties of the components above it (sightmap's `Component.property`,
from `browser get --props Row.prop`), which is what lets a state under an ancestor an earlier step
bound be judged; a sample that carries none says so rather than listing nothing. Storage and
history states still can't be judged: a capture can't see them.

### Edges and negations, as built

- **`appear: Q` / `vanish: Q`** are *derived events*: one per change between two **consecutive samples
  of one coverage interval** (`Record.prepare`), for exactly the queries some `appear:`/`vanish:`
  names. `appear` happens when a row Q matches (with the captures already bound) is in the rows after
  and not in the rows before: a second row among others is not `appear: TodoItem` (§2.1: "from no
  match to some"), a *new id* is `appear: TodoItem[id=$id]`. Edge events match like any event
  (timing, `without:`, `next:` isn't interrupted by them). The first read of a document a person loaded
  is an appear for what it shows; nothing is inferred about what the document before it had.
- **A negated state** (`negate: true`) is judged in the window as any state: it holds if some sample
  shows no match, and fails with "still showing a match" if the timeline shows one throughout. A
  window that outruns coverage, or a key nobody watched, makes it **unobserved**. (The old rule
  already said this for "within"; the timeline makes "throughout" decidable.)
- **A state inside `without:`** (a plain one, directly under `without:`) is judged over the span's
  interval: the span must be covered end to end for that query, then no sample in it may satisfy it.
  **`without:` an edge** is the same: covered end to end (a gap is excused only where a navigation
  replaced the document in it), and no derived edge matches. Not covered: the span is *unobserved*.
- **`hold: T`** needs the sample in force at the start and coverage for the whole T, and every sample
  in it satisfying the state.
- **A total `within:` over a composite** is enforced when its elements are all the app's; one that
  contains something a person does is their pace and is not enforced (§13 says the driver doesn't).
- **A state written right before a click, input or key** (`$was` in `ToggleTodo`) is read at the
  instant of that action, not waited for after the previous element: waiting would let it see the
  page the action produced.
- **A capture on a state binds *a* row, not the first**: every matching row is a candidate and the
  rest of the pattern (the drive, which acted on one row) decides. A driver reads the first match
  because it picks the row; a recognizer doesn't pick. This is why `given: HasOpenTodo` in a
  session finds the row the person ticked.

### How a check is found and judged in a capture

1. **Anchors.** The drive's *caused events alone* (click, typed value, key, navigation) are matched,
   in order and with nothing else by the person in between, without looking at how the app answered
   (`recOpts.anchor`). So a drive the app answered wrongly is still found. This is what lets a
   natural experiment catch a defect: if the pattern had to hold to be found, a bug could never be
   an instance, only a non-instance.
2. **The window** runs from the first action to the person's **next action** (or the end of
   coverage); the page "settles" at its end (`Record.SettleAt`), and an observed element whose wait
   would run past it is unobserved, not absent, except where the *log* is complete (a `without:` over
   responses and console, and a condition's `observed:`: nothing to wait out).
3. **`given:`** at the first action: the sample in force. *Held*: the span carries the captures
   (`$id` is the open row the person went on to tick). *Not held*: not an instance (excluded, with
   the state that didn't hold). *Unobserved*: can't judge, never held.
4. **`condition:`** in the window, or the occurrence is *excluded* (not an instance). A check that
   declares no condition excludes windows in which a declared condition was observed on a request its
   drive makes (`faulted`): "adds a todo and it appears" is not judged on a session where the add was
   refused, which is `add-fails-keeps-the-text`'s.
5. **The drive**, recognized from the anchor with what the person typed free (`freeTyped`): a
   `with: {text: Call the plumber}` is the check's *example*, so any text counts, as long as it is the
   same kind (blank or not) as the example. The app's answer is judged here: a toggle that sends
   `completed=true` twice fails `ToggleTodo`'s `where: $now != $was`. That is the planted bug.
6. **`expect:`/`without:`** over the window with the captures bound.

### The report

Per check, over all captures: **instances** (occurrences that counted), **passed / failed / can't
judge** (each with its capture, time, binds and reason), what each `given:` bound, a failure's
evidence (`want:`/`saw:`), and the occurrences *excluded* and why (given not held, condition not
observed). A check whose drive or condition never occurred is **"no natural instance"**, never a
failure. Exit is non-zero only when an instance fails. `--json` is `NatReport`.

```
4 capture(s): normal, messy, fault, planted-toggle
15 of 15 checks have a natural instance: 14 pass, 1 fail; 0 can't be judged; 0 have none
✗ toggle-both-ways  given HasOpenTodo: fail — 3 instance(s): 2 passed, 1 failed, 0 can't be judged
    pass     messy          8.0s–8.8s  $id=seed-1 $text=Buy oat milk
    fail     planted-toggle 6.4s–8.3s  $id=seed-1 $text=Buy oat milk
      drive: ToggleTodo then ToggleTodo
            saw:  PATCH /api/todos/seed-1 → 200 {completed=true}: `where: $now != $was` is false
· blank-is-ignored  given OnList: no natural instance    (over normal alone: nobody submitted a blank)
```

### What todo showed (potemkin `village/todo/checks/captures/`)

Over the old demo capture (samples at instants, no coverage): **3 of 15** checks counted, 3 passed,
8 can't be judged (a given nobody sampled), 4 no instance. Over the persona sessions (recorded with
plain `sightmap browser` commands, no signals): normal + messy alone give **9 of 15 with an
instance, 9 pass, 0 fail**; the fault session gives the six failure/latency checks an instance each,
all passing with the condition observed in the window; the planted-bug session (checkbox always
completes) makes `toggle-both-ways` **fail with evidence** and nothing else; all four together:
15 of 15 have an instance, 14 pass, 1 fails. Ablations (`verify.mjs`): the same captures with their
`coverage` removed go back to judging on reads (6 instances, 6 can't be judged, 0 fail); with their
samples removed, nothing passes or fails (0 of 12 judged); with coverage ending before the first action,
`given:` is unobserved and almost nothing passes. **No check passes from a state nobody observed.**

### Left open

- Which row a capture picks is "some row the drive then acts on"; no `pick:` yet.
- `rep:` (so `Tidy`) and a total `after:` over a composite are still refused; `submit:`/`end:` aren't
  recorded.
- `storage` and `history` states aren't sampled (a Fullstory capture can't see them either).
- Invariants judged over any session (`UncaughtError` as a shared rule) are still sightkick-985d.
- A mutation observer can miss a state shorter than one read (tens of ms on a big page); documented
  in `browser watch`. A recorder should treat very short states as unwatched.
- A Fullstory adapter: produce the capture from its DOM stream (`docs/capture-format.md`, last section).

#### 2026-12-19T17:05:55Z

*batch-c*

Brought up to date with the `tack` branch (batch-c): §2 (comparison operators, state `where:`, ancestor captures, `{at:}` query properties, storage/history, list rows, `hover`/`focus`/`blur`/`click at:`, a call carries reads back), §3 (arithmetic and `contains`/`first`/`disjoint`), §8 (a `where:` never chooses a value), §13 (navigating at any point, more caused events, history watcher once per session, `run --human`), §14 (`--file/--match/--shard`, page navigations and the landing page in the record, expect watched for `within:`, `hold:` over polled reads, storage), §19 (`extends:`, `establish` yields, `driver nth:`, `holds:` `where:`, the lint signature and `yields.unknown`), §20 (capture format additions).

## 21. Tools: signals an agent calls (sightkick-dec9)

A **tool** exports one signal to an agent. Tools are the app's API, defined once beside the signals
they export, in a top-level `tools:` list shaped like `checks:`. An environment presents them when it
says `offers: [tools]` (Tack's `webmcp`), or only the one a tool's `env:` names.

```yaml
tools:
  - name: set_issue_property
    signal: SetProperty
    description: Set one property of the issue open on this page by choosing an option in its picker...
    offered: OnIssuePage
    params:
      property: {description: 'Which property: status, priority, assignee or project'}
      label: {as: value, required: true, description: 'The option to choose, as its label reads'}
```

Rules lint enforces (sightkick-2473):
- **Parameters.** The signal's parameters are always the caller's (`required: false` on one is an
  error). A read becomes a parameter only when listed, and must say `required: true` (the caller
  chooses) or `required: false` (the page's own first choice is acceptable). Results and lists can't
  be parameters. `as:` renames a capture for the caller.
- **Performable.** Every environment that offers a tool must be able to invert its signal there.
- **`offered:`** names a precondition. One that no `at:` ties to a route warns
  (`tool.offered-not-route`): an agent may not notice such a tool appear or go. Gate on the route and
  check the rest when the tool is called; a non-route gate gets a design review the first time.
- **Names** are what MCP clients accept (1-64 of letters, digits, `_`, `.`, `-`), unique per tool.
- A `description:` is required.

Lint's report lists each tool as a call, `set_issue_property(property, value) → SetProperty`, with a
`?` after a parameter the page may choose. The older hand-written layer shared the `tools:` key during
the transition (an entry without `signal:` was the layer's); it is removed in sightkick-79f1.
Compiling a tool to IR, its result envelope and its registration are sightkick-73cc, -312b and -de22.
