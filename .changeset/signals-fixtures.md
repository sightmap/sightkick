---
"@sightmap/sightkick": minor
---

Signals gain **fixtures**: named datasets a check assumes, so seed text and ids stop being
literals that only a README states.

`.sightkick/fixtures.yaml` (any `.sightkick/*.yaml` works) declares `fixtures: NAME: ENTITY: [rows]`.
An entity is a corpus component or request and a row's fields are its properties, so the
vocabulary stays the corpus's (an unknown entity or field gets a did-you-mean). The app implements
`/?fixture=NAME`, which resets its data before the first render.

```yaml
fixtures:
  seed:
    TodoItem:
      - {id: seed-1, text: Buy oat milk, completed: false}
      - {id: seed-2, text: Water the ferns, completed: true}
  empty:
    TodoItem: []

checks:
  - name: empty-list-says-so
    fixture: empty            # default: seed
    drive: {signal: ChooseFilter, with: {filter: active}}
    expect: {signal: EmptyFilter}
  - name: toggle-twice
    drive: {signal: ToggleTodo, with: {text: $fixture.seed.0.text}}
```

- A fixture is a sibling of a scenario, not one: it is the data a run starts from, armed once per
  check, where a scenario is a condition laid over a run. They are armed the same way, by a query
  parameter read at load. `signals check` loads `/?fixture=NAME` in each check's setup;
  `signals run --reset [--fixture NAME]` does the same.
- `$fixture.NAME.N.FIELD` (0-based row; `$fixture.NAME.ENTITY.N.FIELD` when a fixture holds more than
  one entity) reads a value in a `with:`, a query predicate, `value:` or a `where:`. Lint resolves
  it at load, so everything downstream sees the literal. Bad references are errors with hints:
  `fixture.unknown`, `fixture.entity`, `fixture.field`, `fixture.index`, `fixture.ref`, and
  `fixture.mismatch` for a check that reads another fixture than the one it is armed with.
- Coverage: a fixture no check is armed with is `unused` (excused with `out-of-scope: {unused: NAME}`).
- Lint's check table gains `fixture` and `depends on it` columns (`--json`: `fixture`, `depends`,
  `reads`): `values` when what the check judges reads a fixture value (not judgeable on a real
  session), `setup` when only the drive uses one or the fixture isn't the default, `relational`
  when it reads none. This is the input for judging checks over captured sessions.
- A design with no `fixtures:` behaves as before.
