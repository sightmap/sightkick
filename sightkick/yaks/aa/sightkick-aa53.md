---
id: sightkick-aa53
title: 'Spike: does the agent honor same-page toolchange (no navigation)?'
status: shorn
type: spike
priority: 2
created: '2026-08-30T18:49:15Z'
parent: sightkick-ce11
tags:
- spike
- webmcp
---

Flight demo re-read tools on SPA ROUTE change. Open Q: will ChatGPT/others re-read getTools() on a toolchange WITHOUT any navigation? If often no, it confirms guidance-in-returns (not dynamic registration) must be the primary channel for same-page capability shifts.

#### 2026-08-30T19:59:17Z

NATIVE FINDING (Chrome WebMCP flags on): document.modelContext.executeTool returns the CallToolResult as a JSON STRING, not an object. Our polyfill returns an object. Envelope content is otherwise preserved exactly ({content:[{type:text,text:<our result json>}],isError:false}). So provider output is correct on native; only the consumer return shape differs. Handled by normalizing in createClient (parse string->object). Real external agents presumably parse content themselves.

#### 2026-09-01T00:19:30Z

RESOLVED (design conclusion, not a mechanics blocker). Native finding recorded: executeTool returns a stringified CallToolResult (handled by createClient). On the open Q (do agents re-read getTools on a NO-navigation toolchange?): we do NOT depend on it — our design makes guidance-in-returns the primary channel for same-page capability shifts, and dynamic re-registration is confirmed to work across (client-side) SPA navigations with a real agent (see bd79). Closing.