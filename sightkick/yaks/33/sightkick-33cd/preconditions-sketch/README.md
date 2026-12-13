# Sketch: preconditions and bindings in place of fixtures

A design sketch, not working code. It rewrites `village/todo/.sightkick/` (potemkin) in the
proposed structure so the split can be judged on a real app. Nothing here lints or runs yet.

## The split, in one paragraph

sightkick says **what must hold** before a check drives (a *precondition*: a state, written in
the signal vocabulary, that may capture values) and **what the app does** (signals, checks).
The app says **how to get into that state** (a *binding*: an opaque hook per environment).
sightkick runs the hook, then verifies the precondition before driving, so a broken hook fails
as "precondition not met", never as a mysterious check failure. Seed data never reaches
sightkick: it belongs to the app (here, potemkin's server).

## Files

| File | Layer | What changed from today |
|---|---|---|
| `.sightkick/signals.yaml` | sightkick | unchanged except the predicates (`OldestFirst`, `EmptyFilter`) move inline into checks, and no `$fixture.` references |
| `.sightkick/preconditions.yaml` | sightkick | **new**: named states, with captures |
| `.sightkick/checks.yaml` | sightkick | `fixture:` becomes `given:`; values come from captures, not fixture rows; `expect:` takes inline patterns |
| `.sightkick/environments.yaml` | sightkick (file), app (bindings) | `scenarios: arm:` becomes per-environment `establish:` / `condition:` bindings |
| `server/seeds.yaml` | potemkin | the old `fixtures.yaml` rows: app data, loaded by the server |

(Splitting `.sightkick/` into several files is only for reading. It could stay one file.)

## Two modes, one check

| Mode | `given:` | `drive:` | `expect:` / `without:` |
|---|---|---|---|
| test (`test-cli`, `test-ios`) | **established** by the binding, then verified | caused | judged over the run's record |
| natural experiment (`analytics`) | **recognized**: the state held where the drive starts | recognized | judged over that span |

A check runs in an environment only if its `given:` can be established or recognized there and
its `condition:` (fault) can be caused or recognized there. Lint reports, per check and
environment, which; see the bottom of `checks.yaml`.

## Vocabulary

- **signals:** named, reusable patterns: behaviour (`AddTodo`), failure behaviour (`AddFails`),
  defects (`UncaughtError`). A pattern earns a name when it's worth recognizing on its own or is
  used in several places.
- **preconditions:** named states that may capture values; can `extend:` another.
- **conditions:** named signals over events the user can't cause, which some environments cause.
- **checks:** `given:`, `condition:`, `drive:`, and `expect:` / `without:` as named signals or
  inline patterns.
- (Idea, not in the sketch: **invariants**, shared predicates judged over any record. sightkick-985d.)

## Bindings are verified, not trusted

A binding is opaque, so sightkick checks it did its job:

| | Checked when | If it doesn't hold |
|---|---|---|
| `given:` | after the binding, before driving | "precondition not met": an error, not a fail |
| `condition:` | during the drive, by recognizing `observed:` in the record | "condition not met": an error, not a fail |

A `?fail=` hook that silently stopped working can't make `add-fails-keeps-the-text` pass
vacuously. In capture mode the same tests decide whether a span counts.

## What each binding kind means

| Kind | Example | Who provides it |
|---|---|---|
| `url` | `/?fixture=empty` | the app (a potemkin server hook here) |
| `http` | `POST /api/__session__?fixture=empty` | the app |
| `launch` | iOS launch params | the app |
| `procedure` | run `AddTodo` from `EmptyList` | sightkick, through the app's own UI; fine for a last step, not for bulk state |
| `driver` | intercept `AddTodo`, answer 500 | sightmap (generic web request interception, not built yet) |
| none | | the check is recognize-only there |

## The onboarding case

If todo had a first-run onboarding dialog, nothing in the checks would change. The precondition
`OnList` already says the list is showing and no dialog is open (see `preconditions.yaml`). Each
environment then says how to get past it:

```yaml
establish:
  OnList: {url: '/?fixture=seed&onboarding=done'}          # an app hook, cheap
  # or, in an environment without that hook:
  OnList: {procedure: SkipOnboarding, from: FirstRun}       # through the UI, one short step
```

## Open questions

1. **Which row a capture picks.** `TodoItem[completed=false][id=$id]` binds the first match.
   That's deterministic on a known seed, and in a capture "some open row" is exactly right. Is
   "first match" the rule, or do preconditions need `pick:`?
2. **One hook, several preconditions.** `/?fixture=seed` establishes `HasOpenTodo`,
   `HasCompletedTodo` and `MixedList` at once. The sketch repeats the binding; a binding could
   instead name the preconditions it satisfies.
3. **Shared bindings.** Every potemkin app would bind the same way (`?fixture=`, `?fail=`). A
   reusable `potemkin` binding set the app's file includes would keep that in one place.
4. **The app's own hooks are not app behaviour.** Today's `unknown-fixture-falls-back-to-seed`
   tests potemkin's reset hook, not todo. It moves to the server's own tests (`serve.test.ts`).
