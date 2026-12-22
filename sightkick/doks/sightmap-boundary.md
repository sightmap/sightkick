---
type: note
title: 'Where scripted behaviour lives: sightmap, sightkick and their consumers'
created: '2026-12-22T21:51:58Z'
description: The proposed line between sightmap browser primitives and sightkick behaviour (browser run, expect, the navigation log, spec signals); read before changing either surface.
---

# Where scripted behaviour lives: sightmap, sightkick and their consumers

**Status: proposal (2026-12-22), awaiting Joel's decisions on the sightmap yak named below.** sightmap's browser CLI and sightkick's signals each grew a way to script a journey and judge it, and the two differ in detail. This dok proposes one line between them and lists what moves.

## The line

- **sightmap** describes structure (the corpus format) and gives **live primitives over one session**, each about one moment:
  - act: `navigate`, `back`/`forward`, `click`, `fill`, `keys`, `hover`, `focus`/`blur`, `drag`, `scroll`
  - read: `snapshot`, `get`, `get page`, `storage get`, the network and console logs
  - shape the session: `intercept`, `inject`, `tabs resize`, `clear-storage`
  - record: `watch` (the change-driven stream a capture is made from)
  - wait: **one** primitive, "until this component query holds, or is gone, or has N matches; optionally for D; within T"
  - the same, as far as a platform allows, on `sightmap device`
- **sightkick** owns **behaviour**: signals (patterns over events and states), procedures (a signal read backwards), checks (preconditions, a drive, a judgement by recognition), environments and bindings, lint and coverage, recognition over records, and exporting signals as tools. Its backends drive sightmap; they never ask sightmap to sequence anything.
- **Consumers** (potemkin apps, Fullstory) bring app-specific data that compiles into sightkick constructs (potemkin's `design/style.yaml` becomes ordinary checks; an app's test hooks become environment bindings) and their own harnesses. The potemkin side of the line is already clean.

The rule of thumb: if it relates two moments (a sequence, a timing between events, a value carried from one step to the next, a judgement over requests and states together), it belongs in sightkick. Waiting is the one exception sightmap keeps, because it must sit near the page: change-driven, with no process per poll. sightkick's device backend polls whole snapshots today for want of it.

## What overlaps today, and what to do

### 1. `sightmap browser run`

A step script of browser commands with `get --as` variables and shell arithmetic, built so an agent could re-check a journey in one call. `sightkick signals check` is that call, with steps derived from a signal, timing, preconditions and a diagnosis on failure. Its only caller was an internal evaluation harness that is being retired; sightkick calls single commands and never `run`.

**Proposal:** deprecate for one release (a warning that points at sightkick), then remove. The `sightmap-browser` skill stops teaching it (the skill ships downstream, so this is the visible part). `get --as` goes with it.

### 2. `sightmap browser expect` (and `wait-for`)

`expect` has become a second predicate language: property comparisons (which compquery now has itself), `--text`/`--no-text`, list assertions (`--seq`, `--set`, `--contains`, `--order`), `--url`/`--query`/`--title`, `--request` with `--body-has` and `--since`, `--console`, `--clipboard`, `--storage`, `--session`, `--focused`, and timing. sightkick uses a small slice (a query, `--prop`, `--gone`, `--timeout-ms`, `--for`, `--not-before`, `--url`) and evaluates everything else itself from reads: list predicates in `where:`, `{storage: ...}`, `{at: VIEW}`, request and message events, `within:`/`after:`/`hold:`.

`wait-for` overlaps `expect` inside sightmap too: `wait-for --component Q` is `expect Q`, and `--url` is `expect --url`.

**Proposal:** narrow `expect` to the wait primitive above. Predicates go in the query (`'Row[count>=2]'`), so `--prop` can go too once sightkick folds its props into the query; keep `--gone`, `--count`, `--for`, `--not-before`, `--timeout-ms`, `--url`, and its "want ...; saw ..." failure message. Fold `wait-for` into it (keep `--load` and `--view` only if something still needs them). Drop the request, console, storage, clipboard, title, query, session and list flags: an agent reads those with `network list`, `console`, `storage get` and `get`, and a check judges them in sightkick.

### 3. The navigation log

sightkick registers its own history watcher (`browser inject --persist`), keeps a log in a document-local array and drains it with `eval`. Three open sightkick yaks patch its gaps: the log is lost when a document is replaced (`sightkick-fc49`), registration isn't atomic (`sightkick-c2b6`), and every caused action must drain it first (`sightkick-5e7a`). sightmap's daemon already sees navigations over CDP, across documents.

**Proposal:** the daemon records navigations as a log beside network and console (each entry: URL, and how it committed: pushed, replaced, traversed, reloaded, loaded), readable with `--since`. sightkick reads it and deletes its script, which closes all three yaks.

### 4. `signals:` in the sightmap spec

v1 carries a slice of SEP-0007 (a named state predicate). With behavioural signals in sightkick, it is a second thing called "signal" that nothing in sightmap evaluates. Filed as its own SEP question (`sightmap-ce89`). The wider SEP-0007 design work (`sightmap-ba02`) is closed as obviated.

### 5. Library rules sightkick restates

sightkick re-derives things the sightmap library knows: a property index, route parameter names, `path` as a reserved request property, URL-derived request properties (`url.query`, `:param`), comparison rewriting in queries. Each should be a sightmap library export (`sightmap-75de`, `-8152`, `-d037`, `-7700`, `-bc5c`), grouped under one parent.

### 6. Later, not part of the line

- **Transport.** sightkick starts a `sightmap` process per command (about 70 ms each) and each opens its own CDP connection. sightmap's daemon RPC idea (`sightmap-85a4`) would make sightkick a client of the daemon. Worth doing once the surface is narrow; not needed to settle the line.
- **Two tool paths inside sightkick.** The original tool layer (`.sightkick/` tools and journeys compiled to IR for WebMCP) and procedures derived from signals (`sightkick-dec9`, export performable signals as tools) both produce tools. A journey is a hand-written procedure; once export lands, journeys are a candidate to retire.
