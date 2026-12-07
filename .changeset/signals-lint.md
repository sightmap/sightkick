---
"@sightmap/sightkick": minor
---

Add `sightkick signals lint <app-dir> [--json]`, which reads the signal notation: the `signals:`, `scenarios:`, `environments:` and `checks:` in every `.sightkick/*.yaml`. Nothing runs signals yet; lint parses them into a typed AST, resolves every name (components, properties, views, requests, request properties, signals, scenarios, environments) against the sightmap corpus with "did you mean" hints, and reports reference cycles, unknown keys and malformed shapes with file, line and path. For each signal it lists the captures (parameter, result, read or list) and its yields, and for each environment whether the signal can be recognized and inverted, and why not. It also checks that each check's `drive:` binds only parameters and that its signals, environment and scenarios are declared. It needs no `tools:`, and `build` is unchanged; the tool manifest and the signals can share a `.sightkick/` directory.

`where:` has a fixed, total set of built-ins: `trim`, `lower`, `len`, `==`, `!=`, `<`, `<=`, `>`, `>=`, `and`, `or`, `not`, and the list predicates `seq`, `set`, `count`, `sorted_by`, `before`, `same_relative_order`. A negated state is `state: QUERY` with `negate: true`.
