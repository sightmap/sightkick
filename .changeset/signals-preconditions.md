---
"@sightmap/sightkick": minor
---

Signals checks gain **preconditions**, **conditions** and per-environment **bindings**, and lose
fixtures and scenarios. sightkick says what must hold before a check drives and which fault it runs
under; the app says how to get there, and sightkick verifies the binding did its job.

```yaml
preconditions:
  - name: HasOpenTodo
    extends: OnList
    holds: [{state: 'TodoItem[completed=false][id=$id]'}]   # `at:` for a view, `negate: true`
    yields: {id: $id}
conditions:
  - name: fail
    params: [request]
    observed: {response: '{{request}}[status>=500]'}
checks:
  - name: toggle-fails
    given: HasOpenTodo                         # its captures are in scope below
    condition: {fail: {request: UpdateTodo}}
    drive: {signal: ToggleFails, with: {id: $id}}
    expect: {state: 'TodoItem[id=$id]'}        # `expect:` and `without:` take inline patterns
environments:
  test-cli:
    establish: {HasOpenTodo: {url: '/?fixture=seed'}}
    condition: {fail: {url: '?fail={{path(request)}}'}}   # url, http, launch, procedure, driver
```

- A test runs the environment's binding, then **verifies** `holds:` ("precondition not met") and,
  after the drive, that the condition's `observed:` is in the record ("condition not met"). Both are
  errors, never fails, so a hook that silently stopped working can't make a check pass.
- Bindings: `url:`, `http:`, `launch:` (device launch parameters), `procedure:` (signals through the
  app's own UI, from another precondition) and `driver:` (request interception through
  `sightmap browser intercept`; an older sightmap reports "not supported by this sightmap").
  `{{path(request)}}` is the corpus route of a request, `{{method(request)}}` its method.
- Recognition: `given:` is recognized at the start of the drive's span, and a span counts only if the
  condition's `observed:` occurs in it. `signals recognize` reports each check as a natural
  experiment.
- Lint prints a per-check, per-environment runnability table (`test`, `test (procedure)`,
  `test (driver)`, `recognize`, `-`), and coverage reports a precondition or condition nothing uses.
- **Removed:** `fixtures:`, `$fixture.` references, a check's `fixture:`, the fixture coverage
  findings and classification, `scenarios:` and a check's `scenario:`. Using one is an error that
  says what replaced it. `signals run` takes `--given` and `--condition` instead of `--scenario` and
  `--fixture`. Seed data is the app's.
- The authoring skill documents the file convention: `signals.yaml` (behaviour), `checks.yaml`
  (preconditions, conditions, checks), `environments.yaml` (environments and bindings).
