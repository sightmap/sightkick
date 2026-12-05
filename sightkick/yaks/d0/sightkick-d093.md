---
id: sightkick-d093
title: Rebase the dd6d eval harness onto eval-injection (drop demo self-boot)
status: hairy
type: task
priority: 3
created: '2026-09-02T21:41:51Z'
tags:
- eval
- runtime
---

Nice-to-have convergence: the deterministic harness (packages/runtime/eval/run.mjs) currently relies on the search demo's self-boot(ir). Optionally rework it to use the same eval-injection path the skill uses (navigate ?noboot -> eval the runtime bundle -> window.__sightkick.load(ir)) so there is a single injection story across debug + eval. Harness works as-is, so low priority.

#### 2026-09-03T00:30:29Z

Parent epic 144a retired (extension gone, eval-injection is the debug path). This stays as an independent, optional convergence: rebase the deterministic harness (packages/runtime/eval/run.mjs) off the demo's self-boot onto the same eval-injection path the skill uses (navigate ?noboot -> eval the bundle -> __sightkick.load(ir)). Harness works as-is, so p3/low. Note: run.mjs was de-certed/de-yakked in b3d928e but still relies on demo self-boot.