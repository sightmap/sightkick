---
id: sightkick-e049
title: 'Native WebMCP on current Chrome: the --webmcp switch, skill and notes'
status: shorn
type: task
priority: 2
created: '2026-12-23T15:16:05Z'
parent: sightkick-3abf
tags:
- webmcp
prs:
- https://github.com/sightmap/sightkick/pull/78
---

Chrome 159 turns native WebMCP on with `--enable-features=WebMCP` and ignores `WebMCPTesting`, which `sightkick browser --webmcp`, the `sightkick-debug` skill and `vendor/webmcp-tool/NOTES.md` give. Fix all three, and confirm `sightkick call --via webmcp` against a native page once sightmap#638 is released.

#### 2026-12-23T15:16:13Z

*yak-tidy-2212 · kind: move · from: hairy · to: shaving · thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shaving

#### 2026-12-23T15:17:32Z

*yak-tidy-2212*

PR sightmap/sightkick#78: `--webmcp` passes `--enable-features=WebMCP`; skill and NOTES.md updated. The sightkick CLI docs page (in sightmap `docs/sightkick/cli.mdx`) is fixed on sightmap#638. Left: confirm `sightkick call --via webmcp` against a native page once #638 is released ([sightkick-3e50](/sightkick/yaks/3e/sightkick-3e50.md)).

#### 2026-12-30T00:01:51Z

*yak-tidy-2212*

Done: --webmcp switch merged (sightmap/sightkick#78).

#### 2026-12-30T00:01:51Z

*yak-tidy-2212 · kind: move · from: shaving · to: shorn · thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: shaving -> shorn
