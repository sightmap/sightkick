---
id: sightkick-7875
title: Unpin sightkick from sightmap v0.32; build against the current corpus format
status: shorn
type: task
priority: 3
created: '2026-12-07T19:14:20Z'
parent: sightkick-ae5a
---

sightkick's generator pins github.com/sightmap/sightmap/go v0.32.0; sightmap is at v0.40.0. The persona demo had to write its corpus in deprecated extract forms because of it. Bump, fix what breaks, keep golden-IR tests passing. Everything later in sightkick-ae5a needs the current format.

#### 2026-12-07T19:28:38Z

*signals-design*

Done on branch unpin-sightmap (e2e2464, in this thread's worktree, unpushed): sightmap/go v0.40.0; resolveExtractor switches on the library's typed sm.Extract (no syntax parsing in sightkick); legacy strings and raw-CSS shorthand unchanged; pattern/join/Name[]/dom.state are a compile error (compile.extract-unsupported) since the IR can't express them. All example IRs byte-identical; new object-form fixture compiles to the todo golden. go test, skills drift, pnpm build/test (73) pass. Follow-ups: IR support for pattern/join/[]/dom.state; switch to the library's ResolveComponentRead.

#### 2026-12-07T19:28:39Z

*signals-design · kind: move · from: hairy · to: shorn · thread: ksQQANpW1ROXRWmVe1i-j6eRDJLOAJm69pIBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shorn
