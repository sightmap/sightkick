---
id: sightkick-3bb7
title: 'Fixtures: named datasets, armed like scenarios, referenced by checks'
status: shorn
type: task
priority: 3
created: '2026-12-08T22:34:10Z'
parent: sightkick-ae5a
---

Today checks pin seed text and ids that only todo-next's README states. A fixtures file declares named datasets (seed, empty, many-done) as entities matching request properties; the app implements reset to a named fixture (generalizes ?reset / ?reset=empty); a check names the fixture it assumes and is armed with it like a scenario; signals and checks read fixture values ($fixture.seed[1].text) instead of literals. Prove on todo-next: no literal seed values left in checks, all checks pass, planted bugs still caught.

#### 2026-12-09T00:22:50Z

*signals-design · kind: move · from: hairy · to: shaving · thread: ksQQANpW1ROXRWmVe1i-j6eRDJLOAKr9zpIBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shaving

#### 2026-12-09T02:20:28Z

*signals-design*

Design: .sightkick/fixtures.yaml (fixtures: NAME: ENTITY: [rows]; entity = corpus component/request, fields = properties). Fixture is a SIBLING of scenario (data a run starts from, armed once per check; scenario is a condition laid over a run), shared mechanism: query param read at load, /?fixture=NAME. Reference: $fixture.NAME.N.FIELD (dotted index, because [ ] are YAML indicators in flow mappings). Lint resolves into Val.Raw so downstream sees literals. Coverage kind: unused. Lint check table: fixture + 'depends on it' (values|setup|relational) = input for 38e9. Dok section 15.

#### 2026-12-09T03:37:13Z

*signals-design*

Landed: sightkick f8e7c6d (fixtures, lint, coverage unused, dependence table, changeset signals-fixtures), potemkin ecb97e12 (todo-next fixtures.yaml, /?fixture=NAME, signals use $fixture refs, empty-list-says-so, rebuild kit). Proof: lint --strict clean; check 12/12 twice; planted bugs 1-6 all caught, no false blame (planted/5 patch was already stale and is refreshed; score.py's vite-lag flake seen under load, see report). Dok section 15.

#### 2026-12-09T03:37:14Z

*signals-design · kind: move · from: shaving · to: shorn · thread: ksQQANpW1ROXRWmVe1i-j6eRDJLOAKr9zpIBxBCA0aLJyrhJPreUvVwLftHG*

moved: shaving -> shorn
