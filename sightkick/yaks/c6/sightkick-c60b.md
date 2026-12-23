---
id: sightkick-c60b
title: 'Design: WebMCP as an environment, so signals can become tools'
status: hairy
type: feature
priority: 2
created: '2026-12-23T15:16:06Z'
parent: sightkick-3abf
tags:
- webmcp
---

Prerequisite for [sightkick-dec9](/sightkick/yaks/de/sightkick-dec9.md) (export performable signals as tools). A WebMCP tool runs inside the page, so it cannot span a document load. Decide how the environment says so (cap a procedure at every navigation, or only at ones that load a new document), whether the corpus or the signals must record which URL changes reload the document, and where an in-page procedure executor comes from (today only the Go driver runs procedures).

#### 2026-12-23T15:20:16Z

*yak-tidy-2212*

Research written up in [the WebMCP environment dok](/sightkick/doks/webmcp-environment.md). The August constraint holds, with a sharper line: a call ends when the document running the tool unloads; same-document (SPA) navigations are fine. Chrome's own agent already follows a navigation the tool started, and continuation tokens are prototyped (experimental, off).
