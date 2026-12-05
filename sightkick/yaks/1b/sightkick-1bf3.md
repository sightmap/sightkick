---
id: sightkick-1bf3
title: 'Two-page browser demo: signup journey over real navigation'
status: shorn
type: task
priority: 2
created: '2026-08-30T03:01:47Z'
parent: sightkick-b60e
tags:
- runtime
---

Serve step1.html (/step1) + step2.html (/step2) wired to the GENERATED signup IR, so a cross-page journey runs over real location.assign navigation and can be driven by ChatGPT. Custom HTTPS static server with clean-URL routing (+existing todo demo at /). Per-page agent panel (start_signup / continue_signup) for driving without an external agent. App carries its own name state via sessionStorage; sightkick StateStore carries the job.

#### 2026-08-30T03:04:13Z

DONE. demo/signup/{step1,step2}.{html,js} wired to the GENERATED signup IR (imported json). serve.mjs rewritten: custom http/https server + clean-URL routing (/ -> todo, /step1,/step2 -> signup pages) + esbuild multi-entry watch. build.mjs builds all demo bundles. App carries its own name via sessionStorage (saved on real Next click / journey click); sightkick StateStore carries the job. Per-page agent panels (start_signup / continue_signup). Verified: all routes + bundles 200 over HTTPS (user's mkcert cert), bundles reference the right tools. 23 runtime + Go tests green.