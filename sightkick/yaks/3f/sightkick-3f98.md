---
id: sightkick-3f98
title: sightmap skills as a prerequisite (install via the sightmap CLI), NOT vendored
status: shorn
type: task
priority: 2
created: '2026-09-02T22:25:07Z'
parent: sightkick-288b
tags:
- generator
- release
---

Decision (user's idea, agreed): sightkick does NOT vendor the sightmap-* skills the way Subtext does. Subtext vendors because it's a standalone plugin bundle with no other tie to sightmap; sightkick is different — it has its own CLI and its debug workflow ALREADY hard-depends on the sightmap CLI at runtime ('sightmap browser ...'). So lean on the sightmap CLI's own installer instead of copying files: the sightkick-debug skill declares the sightmap CLI + skills as a prerequisite ('sightmap skills install', or 'npx @sightmap/sightmap skills install' which pulls sightmap-browser + sightmap-authoring). Optional nicety: 'sightkick skills install' can chain to 'sightmap skills install' when sightmap is on PATH (exec.LookPath), else print the hint. Drops the whole vendor-script / .sightmap-vendored.json / re-vendor / drift mess. Tradeoff: install-time dep on sightmap npm (already a hard dep for the workflow) and less pinning (fine for a dev tool; pin 'npx @sightmap/sightmap@X' if reproducibility is wanted).

#### 2026-09-02T22:59:46Z

Repurposed from 'vendor the sightmap skills' to the prerequisite-install approach.

#### 2026-09-02T23:13:39Z

DONE (commits 1d91192, 65e63ed): skill declares the sightmap CLI+skills prerequisite, and 'sightkick skills install' chains to 'npx --yes @sightmap/sightmap skills install' (best-effort, works without sightmap on PATH). Verified: one command lands sightkick-debug + sightmap-authoring + sightmap-browser. No vendoring.