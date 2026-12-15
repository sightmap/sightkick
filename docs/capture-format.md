# The capture format

What `sightkick signals check --capture FILE` and `sightkick signals recognize --capture FILE`
read: a recording of a session nobody was driving, from which the recognizer judges an app's
checks as **natural experiments** (dok §20). It is the contract any recorder targets: the one
in potemkin (`village/todo/checks/captures/`, over `sightmap browser watch`), and a future
Fullstory adapter. A recorder produces this JSON; sightkick classifies it with the app's corpus
and does the rest.

```jsonc
{
  "start": 1700000000000,            // Unix ms; the session's first moment
  "url": "http://localhost:6996/",   // optional: the page the session began on
  "actions":  [ ... ],               // what the person did
  "network":  [ ... ],               // requests and responses
  "console":  [ ... ],               // console output and exceptions
  "samples":  [ ... ],               // the page's component state over time
  "coverage": [ {"from": MS, "to": MS}, ... ]   // when `samples` is complete
}
```

All times are Unix milliseconds on one clock.

## actions

```json
{"at": 1700000006390, "kind": "click",    "target": "TodoItem[id=seed-1] TodoCheckbox"}
{"at": 1700000006100, "kind": "hover",    "target": "TodoItem[id=seed-1]"}
{"at": 1700000005000, "kind": "input",    "target": "NewTodoField", "value": "Call the plumber"}
{"at": 1700000007000, "kind": "key",      "key": "Enter", "in": "NewTodoField"}
{"at": 1700000000000, "kind": "navigate", "target": "TodoList"}
```

`target` and `in` are literal component queries (every value written out). `navigate` names a
view of the corpus. **Stamp an action when the input began**, as a browser stamps the event
before the handler runs: "the state at the action" is what the person was looking at. A
recorder that stamps an action when its effects have settled puts the effect before the cause.
`kind` is one of `click`, `focus`, `blur`, `hover`, `input`, `key`, `navigate` (`focus` and `blur` name the element that gained or lost keyboard focus); a reload, back or forward is a
`navigate`. A `hover` is the pointer coming to rest over a component (stamp it at the
`pointerenter`); log it where a signal names one (`hover:`). It is matched where a pattern names
it and otherwise ignored: unlike a click it doesn't end the span of the action before it, and
under strict `next:` matching it is skipped like a derived edge, so a recorder may log every
hover without splitting drives or breaking a `next:` match. `sightmap browser watch` records no
actions at all, so a recorder built on it adds hovers itself or has none.

A capture that does not begin with a `navigate` says the page it began on in the top-level `"url"`:
that is where `{at: VIEW}` reads before the first action. (It is not an action and no `navigate:`
matches it.)

A `navigate` may also carry `"url"` (where the page went, absolute) and `"history"`:

```json
{"at": 1700000000000, "kind": "navigate", "target": "Home", "url": "http://localhost:6996/"}
{"at": 1700000000120, "kind": "navigate", "target": "ItemList", "url": "http://localhost:6996/lists/home/active", "history": "replaced"}
```

`url` is what lets `{at: 'ItemList[tab=$tab]'}` read the view's route parameters, and a navigate
with only a `url` is at the view the corpus gives that URL, so `navigate: VIEW` matches it. A navigate
with only a view name can say which view the page was at, and a state that reads a parameter is
*unobserved* on it. `history` (`pushed`, `replaced` or `traversed`) says the **page** changed its
own history (a router's `pushState`, a redirect's `replaceState`, Back inside the document) rather
than a person loading a page. That is the app's doing: it is recorded so `at:` and `navigate:` see
it, but it is not one of the person's actions, so it neither interrupts a drive's actions nor ends
a span's window. A recorder that can see single-page navigations should send each one as a
`navigate` with `history`; one that can't sends only the loads, and `at:` reads those.

## network and console

The session daemon's logs as `sightmap browser` returns them (`/devtools/network`,
`/devtools/console`), or the same fields from another source:

```json
{"method": "PATCH", "url": "http://localhost:6871/api/todos/seed-1", "status": 200,
 "ts": 1700000006440, "durationMs": 14, "matches": ["UpdateTodo"],
 "props": [{"name": "completed", "value": "true"}]}
{"level": "error", "text": "[todo] adding a todo failed ...", "ts": 1700000029150,
 "matches": [], "props": []}
```

`matches` are the corpus names the entry was classified as (requests.yaml, messages.yaml) and
`props` the declared properties extracted from it. `ts` is when the request was sent; a
response is that plus `durationMs`. An uncaught exception is level `exception`. **These logs
must be complete for the session**: an app that sent nothing is a result, and a log that began
late says the same thing. (sightmap's daemon starts logging a moment after a session starts:
write a probe line and wait to see it before the first page load.)

## samples: the state timeline

```json
{"key": "TodoItem", "at": 1700000006460,
 "rows": [{"id": "seed-1", "text": "Buy oat milk", "completed": "true"}, ...]}
```

One sample is the **complete set of rows** a watched query matched at an instant: each row the
properties the recognizer asked for, as strings; absent properties omitted; **`"rows": []` is
an observed absence**, not a missing sample. The queries and properties to watch come from the
app's own signals: `sightkick signals recognize APP --watches --json` (every state a signal,
precondition, condition or check reads, and every `appear:`/`vanish:` it names).

A state that reads a component below one a capture names (`TodoItem[group=$group] TodoIcon`)
is sampled as the rows of the last component (`TodoIcon`) with the properties of that
ancestor, as `Component.property` fields (`"TodoItem.group": "done"`: the property of the
nearest enclosing `TodoItem`; `sightmap browser get/watch --props TodoItem.group` reads it). The
recognizer picks the rows under whichever row the pattern bound, so a recorder samples every icon
once. A row that has no such ancestor omits the field.

**A sample is taken at every change**, not around actions: a DOM mutation, an input's value, a
focus or style change. `sightmap browser watch` does this and prints one line per changed query.
That makes the samples a *timeline*: a state **holds from its sample until the next sample of
the same key**. Everything the recognizer says about "held at the start of a span", "never held
during it", "appeared" and "vanished" is read from that.

Web storage is not part of a capture: a `{storage: ...}` state is sampled only while a test
drives (`storage:NAME` keys, one `{"value": V}` row or none), so a pattern that reads storage has
no natural instance in a capture.

## coverage: where the timeline is complete

```json
"coverage": [{"from": 1700000000080, "to": 1700000006210},
             {"from": 1700000006350, "to": 1700000012800}]
```

An interval says: **during it, every change to every watched query produced a sample, and the
first sample of every watched query is at or after `from`**. Outside coverage nothing is known.
A new interval starts with a fresh sample of *every* watched query, and ends at the last
successful read before the next discontinuity, not at the failure or the stop signal.

A discontinuity is a document being replaced (navigation, reload, back, forward) or the watcher
failing to read the page. `sightmap browser watch` marks the first sample of each fresh start
`"fresh": true` (with `"prev": MS`, the last good read before it); a recorder ends an interval
at `prev` and begins the next at that batch's `at`.

**No coverage field: the older capture.** Samples are then reads at instants, judged as before
(dok §14): a state is only what a read showed, a state with no read is unobserved, and
`appear:`/`vanish:` and a state inside `without:` are refused. A `hold:` is judged only where
the reads stand for its window: at least two inside it, none more than 500 ms apart, and the
record reaching the window's end; otherwise it is unobserved. Such a capture still works; it
can only judge fewer checks.

## What the recognizer does with it

For each check it finds each *occurrence of what the person did* (the drive's clicks, typed
values, keys), then judges:

- **the window** from the first action to the person's next action (or the end of coverage):
  what the app did in answer is judged inside it;
- **`given:`** at the first action: the sample in force there. A state the timeline didn't cover
  is **unobserved**, never held;
- **`condition:`** in the window: it must be observed, or the occurrence is not an instance;
- **the drive** as the app answered it, then **`expect:`** and **`without:`** over the window.
  Absence (`without:`, a negated state, an edge that didn't happen) is shown only where the
  timeline is complete over the whole span. A gap, or a span that outruns the capture, is
  unobserved.

A text a person typed is the data of the occurrence, not a value to match: a check that drives
`AddTodo` with `text: Call the plumber` is found wherever somebody added a todo (a blank text is
a different thing and matches only blank-driving checks).

## For another recorder (Fullstory)

A recorder with a DOM-mutation or event stream per session needs to produce: the actions (from
its interaction events, stamped at the input), the request and response log (its network
events, classified by the corpus: `matches` and `props`), the console log, and for `samples`
the watched queries evaluated against the DOM after every mutation batch, with `coverage` for
the stretches the session's DOM stream is continuous (a page load starts a new interval). A
recorder that can't take a sample after every change should omit `coverage`: the capture is
then judged on its reads alone, which is correct and weaker.
