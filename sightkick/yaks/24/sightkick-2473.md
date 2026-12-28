---
id: sightkick-2473
title: 'tools: section and offers: tools, with lint'
status: hairy
type: task
priority: 2
created: '2026-12-28T18:23:20Z'
parent: sightkick-dec9
tags:
- webmcp
---

Parse a top-level `tools:` section (name, signal, description, exposed reads with required/optional and descriptions, `offered:`, retry-safety hint, optional `env:`) and an environment field `offers: tools`. Lint: the signal exists and is performable in every offering environment; listed reads exist; `offered:` names a precondition; warn when that precondition is not route-anchored (tier 2 needs a design review with Joel the first time). Add a `webmcp` environment to Tack.
