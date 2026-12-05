---
id: sightkick-0e3b
title: 'Boot: install tools + WebMCP + guidance (no execution modes)'
status: shorn
type: decision
priority: 1
created: '2026-08-29T16:51:07Z'
parent: sightkick-b60e
tags:
- runtime
---

At boot the bundle picks its environment by probing for an injected host bridge. window.__sightkick_host present -> MEDIATED (state in extension background SW; orchestrator drives resume; register on extension MCP endpoint). Absent -> STANDALONE (state in sessionStorage/localStorage; agent drives resume; register on document.modelContext + install shim). Same artifact, two modes. This is what lets one output install directly OR run via the extension.

#### 2026-08-30T18:48:48Z

Simplified: __sightkick_host is at most a provenance flag; there is NO behavioral mediated/standalone split. Boot registers ir.tools on document.modelContext and wires guidance into responses. Same artifact direct or injected.

#### 2026-08-30T20:47:08Z

Implemented + settled in packages/runtime/src/boot.ts. mode:'direct'|'injected' is pure provenance via detectMode() probing window.__sightkick_host (no behavioral split). boot() ensures document.modelContext, registers ir.tools VIEW-SCOPED (routeMatches on ensureView.route), wires guidance into each tool's result envelope, delivers IR via window.__sightkick_ir or api.load(ir), and patches history for SPA re-registration. index.ts auto-boots the IIFE bundle from window.__sightkick_ir -> exactly the artifact the extension injects. Unblocks [sightkick-77cf](/sightkick/yaks/77/sightkick-77cf.md).