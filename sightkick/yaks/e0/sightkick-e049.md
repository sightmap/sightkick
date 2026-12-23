---
id: sightkick-e049
title: 'Native WebMCP on current Chrome: the --webmcp switch, skill and notes'
status: shaving
type: task
priority: 2
created: '2026-12-23T15:16:05Z'
parent: sightkick-3abf
tags:
- webmcp
---

Chrome 159 turns native WebMCP on with `--enable-features=WebMCP` and ignores `WebMCPTesting`, which `sightkick browser --webmcp`, the `sightkick-debug` skill and `vendor/webmcp-tool/NOTES.md` give. Fix all three, and confirm `sightkick call --via webmcp` against a native page once sightmap#638 is released.

#### 2026-12-23T15:16:13Z

*yak-tidy-2212 · kind: move · from: hairy · to: shaving · thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shaving
