---
"@sightmap/sightkick": minor
---

**Removed:** the style layer. `style-file:`, `tokens:`, `viewports:`, `style:` and `rules:` are no
longer read (using one is an error that says what replaced it), `signals check` no longer
generates `style/QUERY@viewport` checks, and an environment's `viewport:` no longer names a
viewport declared in a style file. The look of an app is the app's: its build tooling compiles its
design data into ordinary checks.

**Added**, so those checks need nothing special:

- **Computed predicates** on a component query: `TodoApp[style:border-radius=8px]` (computed CSS) and
  `TodoApp[box:width>=480]` (the element's box). They take `= != >= <= > <`, compare colours, lengths
  and font weights by meaning (`#e2e8f0` is `rgb(226, 232, 240)`, `16` is `16px`), and are judged on
  the settled page in a check's `expect:`.
- A check with `given:` and `expect:` and **no `drive:`** judges the page as its precondition leaves
  it. Lint's runnability table covers it (`test` in an environment that causes things, `-` in a
  recognition-only one).
- An environment's `viewport:` is now a size, `{width: 390, height: 844}`; every check run in it
  resizes the browser first.
