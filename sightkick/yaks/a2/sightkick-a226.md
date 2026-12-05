---
id: sightkick-a226
title: Sidebar CUA/agent for testing & demo (speculative)
status: dead
type: idea
priority: 3
created: '2026-08-29T16:51:08Z'
parent: sightkick-03cb
depends_on:
- sightkick-77cf
tags:
- extension
- speculative
---

Since we are building an extension anyway: add a sidebar UI hosting a small built-in CUA/agent wired to execute sightkick WebMCP tools directly. Not needed by ChatGPT/Grok/other WebMCP-aware agents, but invaluable for TESTING and DEMO of tools + journeys without an external agent. Later (once stable) consider merging with the sightmap-browser extension tooling, or having one subsume the other.

#### 2026-08-30T18:48:58Z

Still speculative/testing-only. Extension is just an injector now, so a built-in test agent (drives getTools/executeTool + follows breadcrumbs) is purely a convenience, not architecturally needed.

#### 2026-08-31T21:39:04Z

Dropping: user found a serviceable WebMCP test extension for Chrome that drives flows with Gemini, covering the live-flow/agent testing this speculative sidebar CUA was for. Focus the extension work on script/corpus management instead.