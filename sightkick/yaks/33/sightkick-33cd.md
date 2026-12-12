---
id: sightkick-33cd
title: Preconditions and bindings in place of fixtures (design sketch)
status: hairy
type: feature
priority: 3
created: '2026-12-12T23:43:43Z'
parent: sightkick-ae5a
---

Design discussion with Joel: sightkick owns what must hold before a check drives (a precondition: a state that may capture), and what the app does; the app owns how to reach that state (a per-environment binding: an opaque hook). sightkick runs the binding, then verifies the precondition. Seed data leaves sightkick. One check runs as a test (given established) or as a natural experiment over captures (given recognized). Faults become declared conditions with an observable description, bound per environment (an app hook, or generic driver interception). The attached sketch rewrites village/todo/.sightkick in this structure. Not built; for review.

[preconditions-sketch/](sightkick-33cd/preconditions-sketch/)
