---
id: sightkick-9388
title: 'Client: normalize native stringified executeTool result'
status: shorn
type: task
priority: 2
created: '2026-08-30T19:59:17Z'
parent: sightkick-b60e
tags:
- runtime
---

createClient.callTool parses executeTool's return when it's a JSON string (native Chrome) so all our consumers see an object. +unit test with a native-style fake ctx. Panel already defensive.

#### 2026-08-30T19:59:25Z

DONE. createClient.callTool: raw = await executeTool; return typeof raw === string ? JSON.parse(raw) : raw. Unit test with a fake native-style ctx (executeTool returns a JSON string) -> client returns the parsed envelope. 20 runtime tests + typecheck green.