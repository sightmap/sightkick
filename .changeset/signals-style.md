---
"@sightmap/sightkick": minor
---

Signals gain a **style layer**: the look of an app as data, keyed by corpus component names, and
**viewport environments** to judge it at.

`.sightkick/style.yaml` (any `.sightkick/*.yaml` works) declares tokens once, the viewports the app
is judged at, and constraints on components' computed style that refer to the tokens:

```yaml
tokens:
  color: {border: "#e2e8f0", primary: "#2563eb"}
  space: {lg: 24px}
  radius: {lg: 8px}
viewports:
  desktop: {width: 1280, height: 800, style: {TodoApp: {width: 480..560}}}
  mobile:  {width: 390,  height: 844, style: {TodoApp: {width: "<=$viewport.width"}}}
style:
  TodoApp:   {border-radius: $radius.lg, box-shadow: "!=none"}
  TodoInput: {padding-left: $space.lg}
  "FilterButton[pressed=true]": {color: $color.primary}
  ListStatus: {fixture: empty, color: "#94a3b8"}   # judged on a named fixture
rules:
  section-hairlines:
    between: [TodoHeader, TodoInput, TodoListBody, FilterBar]
    width: 1px
    color: $color.border
```

```yaml
environments:
  test-mobile: {viewport: mobile, causes: [...], observes: [...]}
```

- A value is compared as the page computes it (colours and lengths by meaning), through
  `sightmap browser expect --prop style:...`; this needs a sightmap with computed-style reads.
  Forms: `V`, `!=V`, `>=N`, `<=N`, `>N`, `<N`, `A..B`, `V~T`. A box field (`width`, `right`, ...) is
  read the same way. `$group.name` is a token, `$viewport.width` / `.height` the viewport's.
- Each viewport's constraints compile to checks named `style/QUERY@VIEWPORT` (and
  `style/RULE@VIEWPORT`), one per component, that `signals check` runs and reports like any check:
  `--env` selects a viewport's, and a failure says what was wanted and what the page computed. A
  `rules:` hairline between sections passes with the bottom border of the one above or the top
  border of the one below.
- An environment's `viewport:` is the size `signals check` and `signals run --reset` resize to
  (`sightmap browser tabs resize`, which persists) before loading the page, for its behaviour
  checks too.
- Lint reads the layer against the corpus (unknown component, token, fixture or viewport, with
  did-you-mean; a non-number in a bound; a viewport no environment runs) and lists the style checks
  in its table. A component the layer doesn't mention is not a finding; a component it constrains
  counts as read for `unread`.
- A design with no style layer behaves as before.
