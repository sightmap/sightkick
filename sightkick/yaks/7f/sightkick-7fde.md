---
id: sightkick-7fde
title: 'Spike: WebMCP client tool-list re-read behavior'
status: shorn
type: spike
priority: 1
created: '2026-08-29T16:50:24Z'
parent: sightkick-ce11
tags:
- spike
- webmcp
---

Determine when WebMCP clients read tools/list and whether they honor dynamic updates. MCP has notifications/tools/list_changed; unclear which document.modelContext consumers re-read on it. Deliverable: a matrix of observed behavior (ChatGPT desktop, Brave Leo, Chrome origin trial, others) plus a recommendation. Drives whether dynamic per-page tool sets are viable and validates the mediated fallback (background presents a stable site-spanning superset).

#### 2026-08-29T22:22:54Z

ANSWERED by WebMCP explainer (webmachinelearning/webmcp). Consumer API: document.modelContext.getTools() + executeTool(tool,args,{signal}). Dynamic updates via a 'toolchange' event on document.modelContext (fires on register/unregister); agents re-read getTools(). So dynamic per-page/per-journey tool sets ARE spec-supported: emit toolchange when we mutate the set. Provider: registerTool({name,description,inputSchema,execute->{content:[{type:text,text}]}},{signal}); unregister via AbortController.abort(). Empirical per-client re-read behavior (ChatGPT/Brave Leo) still unverified, but the contract is getTools+toolchange. TS types avail: npm webmcp-types.