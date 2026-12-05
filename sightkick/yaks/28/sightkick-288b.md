---
id: sightkick-288b
title: Package sightkick as a CLI + skills bundle (sightmap release pattern)
status: shorn
type: task
priority: 2
created: '2026-09-02T22:24:56Z'
tags:
- generator
- release
---

Make sightkick shippable like sightmap: the generator binary embeds the agent skills and installs them (sightkick skills install), the bundle vendors the supporting sightmap-* skills transitively, and a goreleaser/npm/plugin release publishes it. STAGE 1 DONE (commit 1ccc833): canonical skills/ at repo root + generator/skills go:embed copies (go generate ./skills/...) + 'skills install [--target]' CLI + a Version var for ldflags. Remaining = vendor sightmap skills + release wiring (children).

#### 2026-09-03T00:30:06Z

Both children shorn (3f98 prerequisite-install, 0ba9 release wiring incl. OIDC + changesets + ci.yml). sightkick is packaged like sightmap: generator embeds + installs skills, npm meta+platform packages via goreleaser, release driven by changesets/OIDC. Plugin manifests deferred (optional, non-blocking). Epic goal met.