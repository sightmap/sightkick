---
id: sightkick-f849
title: 'Optional/skippable steps: auto-skip a step when an omitted optional param it interpolates is absent (+ explicit when: guard) + authoring guidance'
status: shorn
type: feature
priority: 2
created: '2026-09-04T04:06:19Z'
tags:
- runtime
---

Enables semantic grouped tools with optional fields (set_passenger(title?, ...), set_contact_info(address2?, ...)). Rule: a step is SKIPPED when any {{param}} it interpolates is ABSENT from args (omitted optional; required params are guaranteed present by the WebMCP input schema). Omitted (undefined) != empty string (an explicit '' is a real value). Plus an explicit step-level when: '{{param}}' guard (skip when the interpolated value is falsy) for steps that depend on a param they don't otherwise interpolate. Spans generator (StepBody.when + pass-through to IR; params already carry required:false) + runtime (executor skip logic using the interpolation machinery). Also update the sightkick-authoring skill: group tools by meaning with typed params referencing named components; make fields optional + let steps skip; encode order + wait_for for dependent dropdowns (country->state); generic fill_field only as an escape hatch.

#### 2026-09-04T04:22:20Z

Done. Steps auto-skip when a {{param}} they interpolate is absent (omitted optional; required guaranteed present); explicit when: '{{param}}' guard too. Generator: StepBody.When + Step.When + compile pass-through/validate. Runtime: shouldSkipStep/stepParams in executor + Step.when in ir.ts. optional-steps.test.ts (4 tests). sightkick-authoring skill: grouping-by-meaning + optional-params + two-click custom dropdowns + dependent-field ordering + keypress/when in the step table; embedded copy regenerated.

#### 2026-09-05T01:16:25Z

Landed as PR #18 (feat/optional-steps), STACKED on PR #17 (shares executor.ts + bundle); retargets to main once #17 merges. Changeset: minor.