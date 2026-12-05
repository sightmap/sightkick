---
id: sightkick-dd6d
title: 'Eval: agent-driven browser testing via sightmap browser (not Playwright)'
status: shorn
type: task
priority: 2
created: '2026-08-30T19:03:50Z'
tags:
- eval
- runtime
---

Deterministic (no LLM) browser harness: load a served demo, drive a scripted getTools/executeTool sequence, assert available tool names + emitted guidance + DOM outcomes at each view/step. Automates the manual browser testing we've been doing by hand. Candidate: Playwright. Complements the headless happy-dom unit tests with real-browser + real-navigation coverage.

#### 2026-08-30T19:14:00Z

Note: You can use the `sightmap browser` cli tool as a more effective approach than Playwright. And it speaks sightmaps natively!

#### 2026-08-30T19:25:17Z

Per your note: use the sightmap browser CLI for agent-driven verification instead of rigid Playwright. It speaks sightmaps natively (our demos already have .sightmap corpora), so I drive the served demo, snapshot annotated components, invoke tools, and check outcomes as the agent — no brittle scripted assertions. I'll just USE it to verify slices rather than building a separate harness.

#### 2026-09-01T00:19:30Z

PROMOTED to a solo top-level eval yak (per user). Scope: plan how we automate evals, two complementary tracks - (1) DETERMINISTIC harness: sightmap browser drives a served demo through a scripted getTools/executeTool sequence, asserting tool availability + guidance + DOM outcomes per view (automates the manual burrito/search verification; doubles as a reproducible demo). (2) AGENT-IN-LOOP (bd79, now a child): run a real LLM against task prompts, score completed-via-tools vs scraping / #turns / guidance-followed. Two strong manual agent-in-loop datapoints already recorded under bd79 (ChatGPT read-only + mutating search flows). Next: design the deterministic harness shape + where it lives.

#### 2026-09-01T16:58:46Z

FIRST DETERMINISTIC SLICE LANDED: packages/runtime/eval/run.mjs (npm run eval). Drives the search SPA via sightmap browser (--detach) + standalone modelContext; 13 checks over view-scoped registration, cross-view guidance, rich list returns, fold-in, and idempotency guards. Deterministic, repeatable, self-cleaning. serve.mjs gained a SIGHTKICK_HTTP opt-out (skip the self-signed-cert interstitial). Next candidates: extend to the burrito flow (via the extension path) + wire into CI.