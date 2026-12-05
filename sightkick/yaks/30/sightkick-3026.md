---
id: sightkick-3026
title: 'Spike: sightkick beside ui-sdk''s agent bridge on a ui-sdk app, and reproduce the vendor benchmark'
status: hairy
type: spike
priority: 3
created: '2026-11-12T22:42:10Z'
tags:
- webmcp
- eval
- spike
---

ui-sdk publishes one benchmark (project-settings form, Sonnet through Claude Code, medians of three runs): browser tools 16 calls, 39.8k characters read, 41 s, $0.073, against bridge 5 calls, 6.8k, 16 s, $0.032. It is the vendor's own and a single task.

Build the same settings screen on ui-sdk, then drive it three ways: browser tools, the ui-sdk bridge, and sightkick tools from a corpus of that screen. Report the same four numbers. It also answers what a corpus adds on a page that already describes itself (named domain actions, view scope, journeys) and what it costs to author.

Fits the eval idea [sightkick-bd79](/sightkick/yaks/bd/sightkick-bd79.md) (agent-in-the-loop harness); reuse its harness if it exists by then.
