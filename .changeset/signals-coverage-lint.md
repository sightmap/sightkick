---
"@sightmap/sightkick": minor
---

Add `sightkick signals lint <app-dir> --coverage`: a report of what the design leaves unsaid, over the corpus, the signals and the checks. The spec is open-world, so where it is silent a builder invents; each finding names a silence. Findings are warnings (exit zero); `--strict` implies `--coverage` and exits non-zero while any is open. Plain `lint` is unchanged.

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
