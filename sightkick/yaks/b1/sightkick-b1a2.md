---
id: sightkick-b1a2
title: Local HTTPS for the demo (mkcert + esbuild serve dual-mode)
status: shorn
type: task
priority: 2
created: '2026-08-29T23:02:41Z'
parent: sightkick-b60e
tags:
- runtime
---

Chrome 'Ask Gemini' gates WebMCP on the https: scheme (not just secure-context), so the demo needs real local HTTPS. Wire serve.mjs to use certs/localhost.pem+localhost-key.pem when present (esbuild serve certfile/keyfile), else HTTP. Document one-time mkcert setup (trusted, no warnings). gitignore the pems.

#### 2026-08-29T23:03:56Z

DONE. serve.mjs is dual-mode: HTTPS when certs/localhost.pem+localhost-key.pem exist (esbuild serve certfile/keyfile), else HTTP; prints the scheme + a hint. certs/README.md documents one-time mkcert setup (trusted, no warnings) + openssl fallback; **/certs/*.pem gitignored. Verified the HTTPS branch serves 200 over TLS with a throwaway openssl cert (removed after). User runs 3 mkcert cmds to get trusted https for the Gemini test.