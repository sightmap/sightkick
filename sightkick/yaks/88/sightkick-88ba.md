---
id: sightkick-88ba
title: Runtime text extraction vs sightmap lib (CSS text-transform mismatch)
status: shorn
type: task
priority: 2
created: '2026-08-31T18:41:27Z'
tags:
- runtime
- generator
---

Live burrito finding: sightmap Go extractor reflects CSS text-transform (snapshot/corpus shows OptionGroup name='Protein'), but the runtime's 'text' extractor uses textContent ('protein'), so a where/pred authored against the snapshot value fails. text-transform only changes CASE, so CI predicates bridge it (used [.. i] in burrito), but that's a per-author workaround. Decide the principled fix: align the runtime 'text' extractor with the lib's rendered-text semantics (innerText-with-textContent-fallback keeps happy-dom tests green; real browsers reflect transform), OR document that snapshot values may be transformed + recommend CI. Verify against the search/todo demos (no transform -> no change).

#### 2026-08-31T19:36:14Z

FINDING (grounded): the lib's 'text' extract returns node.Name = the ACCESSIBILITY NAME (sightmap/go/match/component_props.go:46 'case text: return node.Name'), NOT textContent. The a11y name reflects CSS text-transform (-> 'Protein') AND aria-label/alt/visibility. So our runtime 'text' extractor (dom.ts extract(), uses textContent) mismatches on any text-transformed OR aria-labelled/alt content, not just case. FIX: make the runtime 'text' case approximate the accessible name: innerText (rendered: text-transform + visibility) with fallbacks aria-label || alt || innerText || textContent. Full accname algorithm is overkill. Touch: packages/runtime/src/dom.ts extract() 'text' branch (+ the within-scoped path). happy-dom has no layout so innerText may be empty -> textContent fallback keeps tests green (verify). This changes CORE extraction semantics -> run all runtime tests + re-verify burrito. Then decide whether to drop the burrito manifest's [.. i] flags (they'd become unnecessary for the transform case).

#### 2026-08-31T20:15:35Z

DONE (code+unit): dom.ts extract() 'text' branch now approximates the a11y name (accessibleText: aria-label || alt || innerText || textContent), matching the lib's node.Name. textContent fallback keeps happy-dom green — all 30 runtime tests pass, typecheck clean. Burrito manifest still carries [.. i] on OptionGroup/OptionButton/TextField as defensive case-insensitivity (user-input 'steak' vs possibly-transformed a11y 'Steak'); safe to keep. REMAINING GATE: live burrito re-verify via sightmap browser (needs user's :5173 dev server + extension reload/profile-nuke) before shorn.

#### 2026-08-31T21:07:27Z

LIVE-VERIFIED on burrito (fresh extension profile, full order flow). Confirmed the exact bug is fixed: OptionGroup labels are textContent='protein' but a11y innerText='Protein' (CSS capitalize); the corpus-authored value 'Protein' matched at runtime via the new accessibleText path (old textContent extractor would have missed it). choose_option Protein/steak selected the right button, group-scoped. Kept the burrito [.. i] flags as agreed defensiveness. All suites green.