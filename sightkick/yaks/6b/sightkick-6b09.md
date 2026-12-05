---
id: sightkick-6b09
title: 'Feature: host round-trip — runtime -> background chrome.debugger Input.dispatch* (trusted click + type)'
status: dead
type: feature
priority: 5
created: '2026-09-02T14:03:16Z'
parent: sightkick-6696
depends_on:
- sightkick-7cdb
tags:
- runtime
---

The mechanism: in-page runtime posts a 'needs trusted actuation' request -> content script relay -> background holds chrome.debugger and issues Input.dispatchMouseEvent / dispatchKeyEvent (trusted). Handle target->screen-coord resolution (getBoundingClientRect x devicePixelRatio + window offsets; frames/zoom), trusted focus before key events, and the 'extension is debugging this browser' banner (unavoidable in stock Chrome — acknowledge/scope it). Harness-only (needs our extension). This is proposal 1's execution.
