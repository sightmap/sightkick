---
type: session-review
title: Yak cleanup, WebMCP across loads, and signal-derived tools for Tack
source: session-note
actor: yak-tidy-2212
person: Joel Webber
host: joel
harness: delta
thread: ksQQra4Mqt-1RaqlOPxk4d5HZJLOAMg8P5IBxBCA0aLJyrhJPreUvVwLftHG
day: 2026-12-30
written: '2026-12-30T00:02:31Z'
good: 16
partial: 1
---

## Summary

Began as a cleanup of the sightmap/sightkick/potemkin yak families (SEP-0007 signals obviated; the bake-off dropped as a goal) and became settling and building the WebMCP split.

- WebMCP across a load: no harness carries a call across a load, so `webmcp` declares `crosses_documents: none` (sightkick-c60b; dok sightkick/doks/webmcp-environment.md; probe sightkick#79). sightmap#638/#639: native WebMCP by default.
- Designed signal-derived tools with Joel (sightkick-dec9) and built them: sightkick#81/#82/#84-#86; Tack potemkin#24-#27, 18 tools. ChatGPT ran every tool and the failure cases and recovered from `failed.saw` each time.
- Side work: SEP-0012 merged (#405), sightmap#637-639 feedback, stale branches pruned, dok sightkick/doks/range-signals.md.

Open: row-shaped list results from signals (sightkick-05e2, -79f1), retry hints (sightkick-312b), probe PR #79, monthly re-check (sightkick-077b).

## Turns

- good: yak-family cleanup; where `browser run` settles
- good: WebMCP-across-loads picture
- good: probe PR; WebMCP actions in Tack
- good: ChatGPT saw no tools (stale Service Worker)
- good: environment-based tool design
- good: edge cases for reads as parameters
- good: where definitions live; gating states
- good: restate decisions 2/3
- good: yak updates; PR review sub-agent; change survey
- good: SEP-0012; branches; range-signals; #639 conflicts
- partial: first tools coexisted with tools.yaml; rule came only after Joel asked
- good: comprehensive tools for ChatGPT
- good: status; test-now advice
- good: success-run review
- good: follow-ups; landed PRs
- good: failure-run findings
- good: final confirmation

## Saved

- Yaks: sightkick-dec9 and slices (2473, 73cc, de22, bacb shorn; 312b, 05e2, 79f1 open), sightkick-c60b, sightkick-077b, sightkick-0250 and -e049 shorn; obviated 9456, 7f09, 8e33, d9b2, ceda, 2597.
- Doks: sightkick/doks/webmcp-environment.md, sightkick/doks/range-signals.md, signals-and-procedures.md §21.
- Code: sightmap/sightkick#78-#86, sightmap/sightmap#637-639 and #405, fullstorydev/potemkin#23-#27.

## Lessons

- `go test | grep | tail && git commit` committed over failing tests twice; test with `>/dev/null &&`.
- `$DELTA_SCRATCH_DIR` vanishes between turns; keep reused binaries in a persistent cache.
- `sightmap browser` sessions died between turns even with `--detach`; check status first.
- A stale `~/go/bin/sightmap` failed Tack's judge; build sightmap from main for judge runs.
- Name a coexistence rule before adding a second form under a shared key.
- merge_worktrees conflicted on a shared contract file; keep contract files single-owner in parallel work.
