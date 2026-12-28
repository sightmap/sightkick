---
type: note
title: 'Range signals: points, roll-ups and areas'
created: '2026-12-28T18:55:30Z'
description: Ideas from sightmap's deleted proposal/range-signals sketch (time-range signals, emit/mint, until, areas), weighed against sightkick signals
---

# Range signals: points, roll-ups and areas

A record of the `proposal/range-signals` sketch in sightmap (Joel, 2026-08-24; commit `ac542d97`, three files under `spec/seps/draft/`: a teaser, a worked-examples test-bed and a grammar). The branch is being deleted; this keeps its ideas. It was written when signals were going to live in sightmap as an extension of SEP-0007. They now live in sightkick ([signals-and-procedures](/sightkick/doks/signals-and-procedures.md)), so read it as ideas to weigh against that notation, not as a pending SEP.

## The thesis: one primitive, a ladder of time ranges

Everything is a signal. Point events are rolled up into progressively higher **time-range signals**, and an "area" of an app is just the broadest of them, written in the same rule shape, not a separate construct.

| Rung | Examples |
|---|---|
| L0 primitives (points) | `navigate`, `click`, `network`, `exception`, `console` |
| L1 behaviour | rage click, dead click, slow or failed request |
| L2 intent | rage-then-declined, checkout abandoned, recovery |
| L3 cross-navigation | ping-pong between two views, backtrack, redirect bounce |
| L4 areas | browse, checkout, auth |

Properties it wanted: higher signals reference lower ones by name exactly as they reference primitives; ranges **nest** (click ⊂ rage click ⊂ rage-declined ⊂ checkout) and also **overlap freely** (a "frustration" span crossing the browse→checkout handoff belongs to neither area); some signals exist only over a sequence (ping-pong). The teaser drew a session as lanes beside the event transcript, so the ranges annotate rather than replace the events; rendering nests any signal whose time falls inside a span under it, by time, without stamping the members.

## The rule shape

A rule is: ordered **bindings** (a per-input matcher plus a quantifier: exactly one, `+`, `*`, `?`), an optional `within:` window, an optional `until:` abort binding, a `where:` gate over the accumulated bindings, and an `emit:` projection. Optional `by:` partitions instances (one per clicked target).

```yaml
- name: checkout.rage_declined
  within: 10s
  match:
    clicks:  click+  where name has PayButton
    decline: network where name == CheckoutPay and status == 200 and outcome == declined
  until: click where not name has PayButton      # abort and re-segment
  where: clicks.count >= 3 and exists decline
  emit: {tags: [defect, rage], attrs: {attempts: clicks.count, amount: decline.amount}}
```

**Operational model: continuous evaluation, emit once.**
- *Domain invariant:* an input is visible to a rule only if it matches one of its bindings (including `until`). Anything else cannot open, advance or close an instance, so a stray console line never breaks a match.
- An instance opens at the first matching input, accumulates later ones (skip-till), and re-evaluates `where:` after every consumed input and at synthetic ticks (window expiry, session end).
- It emits the first time `where:` is true, then closes. If `until:` matches first, it aborts without emitting and lets a fresh instance open: `until` *segments*, it doesn't only delay.
- There is **no privileged terminal binding**. "Fire when X arrives" is `where: … and exists X`; "fire at the end of the window" is `where: elapsed and …`. Timing follows from what `where:` references, so there are no emission modes.
- Roles, disentangled: a closer that emits is a plain binding referenced in `where:` (an area's `away` navigation); a closer that aborts is `until:`. Getting this wrong was the earlier draft's main bug (an area closed by `until` would never emit).
- Lifecycle predicates (`elapsed`, `closed`, `session.ended`) are needed for the final value of an aggregate over a window and for absence: `where: elapsed and not exists success` ("submit not followed by success within 5s"); without `elapsed` the absence misfires the instant the instance opens. Unbounded absence wanted a session-end primitive.

**Emitting.** Two strategies: *tag in place* (a single-input match adds tags or attributes to the existing event; no new element, which answers "won't this emit a flood?") and *mint* (a multi-input match emits a new derived signal carrying a span `[t0, t1)`). Default by arity. A minted signal's logical time is its span end, not the moment its completion was learned (an auth area's span ends at the last auth view, though it is only known at the next navigation). Emitted signals are typed vocabulary members that higher rules consume; stratification keeps that terminating. Attributes are projected explicitly, never merged from members.

**Expressions.** `and`/`or`/`not`; comparisons typed by attribute (strings `==` `!=` and `~` RE2; numbers and durations the orderings; sets `has`/`in`/`not in`); `exists BINDING`; aggregates `count`, `sum`, `min`, `max`, `avg`, and `binding.first` / `.last` / `.count`, `.when`. Two scopes: a matcher's inline `where` sees one input; the rule's `where:` sees the bindings.

## Its open questions

- Ordered or unordered `match:` (lean: a set, with order via `.when` in `where:`).
- Glob (SEP-0007's `filter`) or RE2 for string matching.
- The lifecycle vocabulary, and whether session end is a bindable input.
- Whether `until:` needs its own `where`.
- Multiplicity in projections: a scalar leaf of a quantified binding should require an aggregate.
- Overlap policy: leftmost, non-overlapping, `until` re-arms.
- "Exactly two views" for ping-pong needed a partition rule it never pinned down.

It also proposed a SEP sequence (vocabulary → attributes → point signals as SEP-0007 retrofitted → composite signals → areas as documented patterns), now moot.

## Against sightkick signals today

Much of the matching core already exists in sightkick's notation (see the dok above): sequences, any order, alternatives and repetition (`seq`, `each`, `one`, `any`, `rep`), bounded windows (`within:`, `hold:`), bounded absence (`without:` over a span), `negate`, captures and `where:` with `count` and other list functions, and signals that nest by name. It recognizes in captured sessions through the `analytics` environment.

What the sketch has that sightkick's notation does not obviously cover (worth checking before any of it is built):
- **Emitting**: tagging an event in place versus minting a derived span with projected attributes, and the rule that a span's time is its end.
- **Abort-and-segment** (`until:`) as distinct from a closer that completes the match.
- **Emit-once over continuous evaluation**, with `elapsed` choosing between a prompt and a final aggregate.
- **Partitioning** (`by:`) and **free overlap** of spans; areas as broad spans; signals that consume other signals' emitted spans across strata.
- Numeric aggregates beyond `count` (`sum`, `avg`).

The likely home for these is the analytics side of sightkick signals (recognition producing derived, spanned signals for consumers such as Fullstory), rather than sightmap.
