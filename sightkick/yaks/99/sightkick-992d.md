---
id: sightkick-992d
title: 'A Tack tool layer: check the generator against a current corpus'
status: shorn
type: task
priority: 2
created: '2026-12-23T15:16:05Z'
parent: sightkick-3abf
tags:
- webmcp
---

Write a small `.sightkick/` tool layer for Tack (open an issue from a list, set its status, search) and build it. Tack is the most current corpus we have (compquery comparisons, the extract object, environments, page-name routes), so this is where the generator shows what it no longer understands. Fix what breaks; note what the tool layer cannot say that signals can.

#### 2026-12-23T15:17:33Z

*yak-tidy-2212 · kind: move · from: hairy · to: shaving · thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shaving

![tack-set-priority](sightkick-992d/tack-set-priority.png "set_issue_property priority=High, called over native WebMCP")

#### 2026-12-23T15:19:39Z

*yak-tidy-2212*

The generator works on Tack, the most current corpus we have. A three-tool layer (`list_team_issues`, `open_issue_row`, `set_issue_property`; attached as `tack-tools.yaml`) builds and runs natively in Google Chrome 159, injected with `sightkick browser --no-start`:

- `list_team_issues` returns the visible rows
- `open_issue_row WEB-120` clicks the row; the SPA route changes and the tools re-register for the issue view (`set_issue_property` appears, the list tools go)
- `set_issue_property priority=High` opens the picker, picks, and returns `High`; called again, the guard skips it (`skipped: true`)
- no console errors

Only snag: a `compile.query-descendant` warning for a global component nested by the DOM ([sightkick-7f09](/sightkick/yaks/7f/sightkick-7f09.md)). Also filed: the runtime always registers two meta tools ([sightkick-9456](/sightkick/yaks/94/sightkick-9456.md)).

What the tool layer can't say that signals can: a server response as a condition or result (the runtime can't observe requests), timing (`within:`), and choices (`one:`/`any:`). That gap is what sightkick-c60b is about.

#### 2026-12-23T15:19:40Z

*yak-tidy-2212 · kind: move · from: shaving · to: shorn · thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: shaving -> shorn

#### 2026-12-23T15:19:40Z

*yak-tidy-2212 · kind: change · section: none*

No user-facing change.
