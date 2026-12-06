---
type: note
title: Signals and procedures
created: '2026-12-06T15:34:08Z'
description: One notation for recognizing behaviour in event streams, performing it as tools, and judging it as checks; design in progress
---

# Signals and procedures

**Status: design in progress; nothing is implemented.** One notation for three jobs: *recognizing*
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

### Events

| Kind | Written | Notes |
|---|---|---|
| `click` | `click: QUERY` | |
| `input` | `input: QUERY`, `value:` | a field's value changes |
| `key` | `key: Enter`, optional `in: QUERY` | |
| `submit` | `submit: QUERY` | the browser's form submit |
| `navigate` | `navigate: VIEW` | |
| `request` / `response` | `response: REQUEST[props]` | props are the request's declared properties |
| `message` | `message: MESSAGE` | console output and exceptions |
| `appear` / `vanish` | `appear: QUERY` | a query starts or stops matching (§2.1) |
| `end` | `end: session` | |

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
| `where: EXPR` | comparisons over captures | backreference test |
| `within: T` | at most T after the previous element (on a composite: total span) | |
| `after: T` | at least T after the previous element | |
| `hold: T` | a state keeps holding for T | |
| `gate: STATE` | on a caused event: must hold before acting; not part of recognition (§5.2) | |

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
otherwise. A driver has no such guarantee. Inversion therefore inserts an **actionability wait**
before every caused event: the target exists, is visible, enabled, stable and not covered (the
checks Playwright performs). `gate:` adds app readiness the target alone doesn't show (data
loaded, a debounce passed). Gates are checked when driving and ignored when recognizing, because a
recorder may not be able to see them, and a real trace implies them anyway.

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

environments:
  analytics:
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
- `when: load` says the scenario is armed by a page load, so a procedure that needs it arms it
  **before** driving starts. A scenario's arming is a precondition that's hoisted to the start.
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

`without:` on a check is the operator from §3 applied to the drive's span: no match of the listed
signals while it runs. The list form exists only so a report can name which one fired and so
checks can share them. Recognized in analytics, the same signals are defect signals.

## 7. Inversion rules

| In the signal | Recognized | Procedure, where causable |
|---|---|---|
| capture on a caused event | yield | parameter |
| capture on an observed event | yield | result |
| condition on an observed event | filter | expectation: wait, else fail |
| condition on a caused event | filter | parameter constraint |
| state | assertion | check it, or wait for it under `within` |
| caused event | event | actionability wait, then act |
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
| leading states | anchor | precondition; availability |
| trailing states | end | postcondition; journey edges |
| scenario effect | — | arm the scenario before driving |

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
- Procedures bound every repetition and every wait. Recognizers may use unbounded `rep:`, since
  they read a finite stream.
- Absence is bounded by a span or a time.
- Extension is by Go code: new event kinds, predicates and aggregates are Go functions required to
  be total and side-effect free (actions excepted). Predicates could follow CEL's model.

## 9. Partial runs: continuations and drop-off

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
sample is a concrete procedure in the class and every run is a trace the signal accepts. Weights
attach to labelled choice points (`one:`/`any:` branches, `rep:` counts, `each:` orders); analytics
over recognized sessions counts those same points, so estimating weights is counting (a Markov
usage model). Dwell times must respect `within:` deadlines to stay in the class. Open: policies that
target a derived rate (reversals per item) rather than local weights.

## 11. Open questions

1. **States in recordings.** A pattern says "after the click, `X` holds within 1 s". A live driver
   polls the DOM. A recorder captures DOM changes, so it could reconstruct the state at any moment,
   but an analytics pipeline may expose only events. If so, recognition must rewrite states into
   edges: "holds within 1 s" becomes "already held at the click, or `appear: X` within 1 s", and
   "holds for 2 s" becomes "no `vanish: X` within 2 s". The question is whether states are first
   class in the recognized stream or derived from `appear`/`vanish`; the answer decides how cheap
   recognition is. Gates (§5.2) are the driver-side counterpart: states the recognizer never needs.
2. **Data-dependent structure** ("for each customization group shown"): bounded iteration over data
   read from the page. It stays total but goes past regular patterns. Noted, not designed until a
   concrete need.
3. **Value normalisation.** An app may normalise what was typed (a card number with spaces), which
   breaks naive capture equality. Per-property normalisers, declared with the corpus, may be needed.
4. **Enumeration bounds** for coverage over `each:` and `rep:`.
5. **Surface syntax.** YAML for now. A compact text form for patterns can wait until the semantics
   settle.
