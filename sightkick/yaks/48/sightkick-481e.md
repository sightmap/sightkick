---
id: sightkick-481e
title: 'WebMCP-native registration: document.modelContext provider + polyfill + client test'
status: shorn
type: task
priority: 1
created: '2026-08-29T22:23:03Z'
parent: sightkick-b60e
tags:
- runtime
- webmcp
---

Replace provisional registration with the real API. Ship a document.modelContext polyfill when native absent (registerTool w/ AbortSignal unregister, getTools, executeTool, toolchange event). boot registers each IR tool with execute -> {content:[{type:text,text}]}, keeping an AbortController per tool for later dynamic unregister. Keep __sightkick.call convenience. Mock in-page client (getTools/executeTool) for tests+demo. Route demo agent-panel through executeTool. Add pnpm demo static server (fix file:// module-fetch friction).

#### 2026-08-29T22:27:17Z

DONE. src/webmcp.ts: spec-shaped document.modelContext polyfill (registerTool w/ AbortSignal unregister, getTools, executeTool, toolchange event) installed only when native absent; ensureModelContext/isPolyfilled. boot.ts registers each IR tool through the real surface with execute -> {content:[{type:text,text}], isError}; per-tool AbortController enables dynamic unregister on reload. src/client.ts: in-page WebMCP consumer (getTools/executeTool) = what a browser agent does. executor gained optional abort signal (waitFor honors it). Demo drives the panel via the client; pnpm demo serves over HTTP (esbuild watch+serve) fixing file:// module-fetch. 16 vitest tests incl. full getTools/executeTool round-trip + toolchange + dynamic unregister. typecheck clean.