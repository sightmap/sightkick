---
id: sightkick-73cc
title: Compile an exported signal into IR the runtime runs, parameters bound at call time
status: hairy
type: feature
priority: 2
created: '2026-12-28T18:23:20Z'
parent: sightkick-dec9
depends_on:
- sightkick-2473
tags:
- webmcp
---

Compile a tool's signal (its derived procedure) into the IR with parameters and exposed reads left symbolic, filled in when the tool is called. Runtime needs: timed waits on states (`within:`, `negate`, `hold`), observing requests (wrap fetch/XHR and match the corpus requests compiled into the IR) for `response:` steps and results, reads bound from states, reading dom.state properties and `!=` (from [sightkick-ceda](/sightkick/yaks/ce/sightkick-ceda.md)). Cut at a document load: answer first, then act.
