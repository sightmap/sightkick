---
id: sightkick-e166
title: Update webmcp.tools.yaml -> .sightkick
status: shorn
type: task
priority: 1
created: '2026-09-03T15:51:18Z'
tags:
- generator
---

Doing this now before we have a migration burden. The webmcp.tools.json is too specific and too restricting. We're already getting some pretty big files in our experiments, and they're only going to get bigger. The scope of sightkick is also starting to move beyond _just_ MCP generation, into automated testing and related use-cases. So we should follow the .sightmap pattern, and just have a sibling .sightkick that allows the files to be broken down. No complex dependency mechanisms needed -- we have to pull the whole corpus in for parsing and validation in both cases, so we just need to identify the full file set, and pull them in with no explicit dependencies.

#### 2026-09-03T16:22:52Z

DONE (commit bca9553, pushed; CI green). Tool layer moved from single webmcp.tools.yaml to a .sightkick/ directory (sibling of .sightmap/). gen.ResolveSightkickDir replaces ResolveManifestPath; LoadManifest walks + merges every *.yaml in .sightkick/ into one Manifest (tools+journeys concatenated, no deps). version/name/corpus first-set-wins (conflict warns); corpus defaults to sibling ../.sightmap, name to the app dir name. build/browser/call + StartURL resolve the .sightkick dir. Converted examples (todo, search -> .sightkick/tools.yaml) and all the site corpora (tasklet, e2e-tasks single-file; jetblue SPLIT across home/select-flights/cart/checkout/journeys.yaml to demo the breakdown; homedepot has no manifest yet). Updated tests (gen_test fixtures + writeFile mkdir), CLI usage, ir.go/manifest.go comments, skills (authoring rewritten for the dir + merge model; debug refs), README/AGENTS/npm docs. All examples build (todo 4, search 5, tasklet 3, e2e-tasks 3, jetblue 9); goldens unchanged; go+node tests green. No migration path (pre-release).