# What writing todo-next's signals showed (potemkin-16cd)

The signals in `signals.yaml` were written against the live app: every component property they read
was confirmed with `sightmap browser get` on a running copy (seed rows, filters, the count, the
empty status). `sightkick signals run` runs them (below).

## Corpus gaps found and fixed

Todo keeps its state in class names (`is-completed`, `.active`), which the corpus can't read as
properties. The signals needed four hooks, added to the app and the corpus:

| Needed | Hook | Corpus property |
|---|---|---|
| which todo a row is | `data-id` on the row | `TodoItem.id` |
| whether it's done | (already there) the checkbox's checked state | `TodoItem.completed` via `TodoCheckbox.checked` |
| which filter is current | `data-filter`, and `aria-pressed` already | `FilterButton.filter`, `.pressed` |
| the count as a number | `data-count` | `ItemCount.count` (the text stays `.text`) |
| loading vs empty | `data-status` on the status line | `ListStatus.status`, a new component |

`requests.yaml` is new: the five endpoints, with the properties signals capture (`text` sent,
`id` returned, `completed` sent, `active_count` returned, the `filter` query). The `:id` in a route
already binds as property `id`; sightmap's validator rejects redeclaring it, which is right.

**The coupling question Joel raised:** requests connect the API to signals cleanly when a signal
captures a request property and a later state compares with it (`AddTodo`: the server's `$id`, then
the row with that id). The data model itself isn't in the corpus: `Todo`'s fields live in
`src/api/types.ts`, and `requests.yaml` only names the values signals use. Whether the corpus should
declare entities (a `Todo` with `id`, `text`, `completed`) that both components and requests refer
to is the open question; today the same field is named three times (type, request property,
component property).

## Notation questions (marked `QUESTION` in signals.yaml)

- **Q1, negated states.** "Loading is gone" and "no completed rows remain" need a negated state.
  `vanish:` is an event (it happened); a negated state is a level (it's false now). Both are useful,
  and the dok only has `vanish:`. Proposal: `state: Q` with `negate: true`, or a `!Q` query form.
- **Q2, string built-ins.** `BlankIsIgnored` needs `trim()`. The dok lists list predicates but no
  scalar functions. A small fixed set (`trim`, `lower`, `len`) is needed, all total.
- **Q3, empty lists.** `set($flags, ['false'])` on an empty list: true (vacuous) or false? Filters
  that show nothing render `ListStatus` instead of rows, so the predicate must define it. Proposal:
  vacuously true, and `EmptyFilter` covers the empty case separately.
- **Q4, copy that depends on a value.** "1 item left" vs "2 items left" is one rule with a branch
  on the count. Writing it as a signal is awkward; it's really a copy table (`ItemCount.text` as a
  function of `count`) that belongs with the corpus, as Plumb's model had copy tables. Corpus gap,
  not a notation gap.
- **Q5, what failure should look like.** On a failed add the app has already cleared the field
  (`TodoInput` calls `setText('')` before `onAdd` resolves) and then throws an unhandled rejection,
  so the text is lost and nothing tells the user. Writing `AddFails` forced the question, which is
  a design decision, not a notation one: keep the text and show an error? It's a pass-B design item.

## What came out cleanly

- **Parameters, results and reads fall out as the dok says.** `AddTodo(text) → {id}`;
  `ToggleTodo(text)` reads `$id` and `$was` from the row before clicking and returns `completed`;
  `ChooseFilter(filter)`.
- **`any:` for submit** (Add button or Enter) works as intended: one signal, the policy picks.
- **The count rule is one signal for every write.** `CountFollows` matches any response that reports
  `active_count`, so it covers add, toggle, delete and clear without four copies.
- **Checks are small.** Each check is a signal with values bound, an environment and maybe a
  scenario or `without:`. None needs steps of its own.

## Planted bugs (potemkin-1242)

`planted/` holds one patch per bug and `planted/manifest.md` says which checks must catch each;
`planted/score.py` applies each in turn against a served copy, runs `sightkick signals check`, and
scores it **caught / falsely blamed / missed**. The six bugs:

1. `FilterBar` counts completed instead of active.
2. The `completed` filter shows all todos.
3. Toggle sends `completed: true` always (unchecking does nothing).
4. Clear completed deletes the active ones.
5. The empty status never shows (blank list instead).
6. Add with Enter doesn't submit.

## Checks run (sightkick-2793)

`sightkick signals check village/todo-next` runs the checks. On the clean app all pass except
`add-fails-keeps-nothing`, which carries `xfail:` for Q5 and is reported as expected. Running them
changed the layer:

- **`toggle-both-ways` expected the wrong thing.** `CountFollows` had a third element,
  `ItemCount[text="$left item left"] where $left == 1`, which can only hold with one item left; the
  seed has three. The copy is Q4's table, not a branch of the count rule, so the element is gone.
- **`toggle-both-ways` now says one match per toggle.** An `expect:` is satisfied by one match, so
  with a single `CountFollows` planted bug 1 slipped through whenever the wrong count (completed)
  happened to equal the right one (active) once. Two `CountFollows` in a `seq:` need two answers.
- **`UncaughtError` also matches level `exception`.** The daemon logs an unhandled rejection at
  `exception`, not `error`, so `without: [UncaughtError]` could not fire on one.
- **`add-with-enter` is new** (with `AddTodoByEnter`): `SubmitTodo`'s `any:` is interchangeable and
  the policy takes the click, so no check pressed Enter, and bug 6 had nothing to catch it.
- **`loading-shows-status` waits 2000 ms, not 800.** With 800 ms the driver's own polling
  (about 70 ms a call, much more on a loaded machine) sometimes first looked after the list had
  loaded and failed a healthy app.
- **`add-fails-keeps-nothing` is `xfail:`.** Notation: `xfail: WHY` on the check, a reason that
  can't be empty; `xfail` when it fails, `xpass` (which fails the run) when it starts to pass.

## It runs now (sightkick-f700)

`sightkick signals run village/todo-next <Signal> [--param k=v] [--scenario ...] --url http://localhost:6841`
performs these signals against a live session. Ten runs all behave as the signals say; `AddFails` fails
on purpose (Q5). Running them changed three things:

- **`NewTodoField.value` read nothing.** It was declared `dom.attr value`, which reads the markup
  attribute, and an input's value is a DOM property, so the corpus never saw what was typed (and
  `AddTodo`'s "the field was cleared" had nothing to check). `TodoInput` now mirrors the value into
  `data-value`, and the property reads that. An empty field has no `value` property at all (sightmap
  omits empty values); the driver turns `[value=""]` into "the property is absent".
- **`AddTodo` had a gate that could never hold.** `gate: 'AddButton[disabled=false]'` sat on the
  `input`, but the button enables only after the text is typed, so the gate waited out its time. The
  driver already waits for the click's target to be enabled, so the gate was dropped.
- **`ChooseFilter` needs a gate the other way.** Clicking the filter that is already pressed sends no
  request (`all` right after load), so the signal waits for a response that never comes.
  `gate: 'FilterButton[filter=$filter][pressed=false]'` says what the signal needs: the click must be
  able to change something. The `filters` check goes active, completed, all, so each press changes it.

`AddFails` now carries a `description:` saying it fails today; the run report prints it.
