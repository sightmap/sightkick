---
id: sightkick-b194
title: Runtime accessibleText misses input label association (aria-labelledby / <label>)
status: hairy
type: bug
priority: 2
created: '2026-09-02T03:20:56Z'
tags:
- runtime
- generator
---

Dogfooding jetblue search_flights: a text predicate on an <input> (DateInput[text="Depart"]) fails at runtime though offline it's correct. The input's accessible name comes from an associated label via aria-labelledby (floating label 'Depart'/'Return'); sightmap offline node.Name has it (CDP accname), but runtime accessibleText = aria-label||alt||innerText||textContent returns '' (inputs have no innerText, and it doesn't follow aria-labelledby or el.labels). New divergence class distinct from a3c7 (that was role-less nodes offline-empty/runtime-has-text; this is the inverse for labelled inputs). Fix: accessibleText should follow aria-labelledby (resolve referenced elements' text) and associated <label> (el.labels / wrapping label) before falling back to innerText/textContent, approximating the accname algorithm. Surfaced live on jetblue.
