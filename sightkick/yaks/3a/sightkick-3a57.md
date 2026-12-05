---
id: sightkick-3a57
title: 'Standalone exporter: userscript + site-owner <script>'
status: hairy
type: task
priority: 2
created: '2026-08-29T16:51:07Z'
parent: sightkick-b60e
depends_on:
- sightkick-d5e6
tags:
- runtime
---

Secondary artifact path: bake IR + runtime into a standalone bundle -> site-owner <script> and a userscript (@match from manifest). No extension needed; uses the standalone StateStore backends. Keeps the direct-install capability without making it the center of gravity.
