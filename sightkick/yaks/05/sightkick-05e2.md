---
id: sightkick-05e2
title: 'Tack on signal tools: PostComment, SetProperty, SetPropertyInRow; then the rest'
status: hairy
type: task
priority: 2
created: '2026-12-28T18:23:21Z'
parent: sightkick-dec9
depends_on:
- sightkick-73cc
- sightkick-312b
- sightkick-de22
tags:
- webmcp
---

Define Tack's tools with `tools:` beside its signals, build, ship through `npm run webmcp`, verify in ChatGPT desktop and with sightmap browser mcp. First the three named; then replace each hand-written tool in `.sightkick/tools.yaml` and delete that file.

#### 2026-12-28T21:39:37Z

*yak-tidy-2212*

fullstorydev/potemkin#25 (draft until #81/#82 ship): fifteen signal tools, hand-written ones deleted; tools.yaml keeps list_issues and read_issue_properties. All fifteen verified done via sightmap browser mcp call in Chrome 159; judge 561/561, 219/219.

#### 2026-12-29T23:37:42Z

*yak-tidy-2212*

Merged: potemkin#25 (15 tools) and #26 (add_label, remove_label, read_issue_labels; archive_issue requires a completed issue). tools.yaml keeps list_issues and read_issue_properties: moving them needs row-shaped list results (several fields per row) from signals, which the notation can't express yet.
