---
id: sightkick-0ba9
title: 'Release wiring: goreleaser + npm + plugin manifests + skills drift-check'
status: shorn
type: task
priority: 2
created: '2026-09-02T22:25:07Z'
parent: sightkick-288b
tags:
- generator
- release
---

Publish sightkick like sightmap: goreleaser for the Go generator binary (Version via ldflags), npm package(s) shipping the skills + CLI, per-harness plugin manifests (.claude-plugin/.codex-plugin/.cursor-plugin) with version sync (scripts/sync-manifest-versions.mjs), changesets, and a CI job that runs 'go generate ./skills/...' + fails on embedded-skill drift (mirror sightmap's go workflow). Coordinate with the npm package layout the user is standing up.

#### 2026-09-02T23:00:34Z

GORELEASER + NPM PACKAGING DONE (commit 9254da7): generator/.goreleaser.yml (sightkick binary, 6 platforms, Version ldflag) + generator/npm/ (@sightmap/sightkick meta launcher + build-npm-packages.mjs staging the 6 @sightmap/sightkick-<os>-<arch> pkgs + version-synced meta). Validated locally end-to-end (goreleaser check + release --snapshot -> build script -> built binary runs skills install, version stamped). REMAINING: (1) .github/workflows/release.yml (changesets version PR -> goreleaser -> build-npm -> npm publish, OIDC trusted publishing like sightmap); (2) plugin manifests (.claude-plugin/.codex-plugin/.cursor-plugin) + sync-manifest-versions.mjs; (3) CI drift-check running 'go generate ./skills/...'; (4) BLOCKER for a real release: drop the go.mod replace to the local sightmap checkout (build against a published sightmap that carries the offline text-parity extraction + the inject facility).

#### 2026-09-02T23:13:39Z

go.mod replace BLOCKER CLEARED (commit b502ded): dropped the local sightmap replace, pinned v0.29.0 (which carries the text-parity extraction); build+tests green against the released module, so goreleaser/CI needs no local path. Remaining: release.yml workflow, plugin manifests + version sync, skills drift-check CI.

#### 2026-09-02T23:37:19Z

RELEASE WORKFLOW DONE (commit de13d04, pushed): .github/workflows/release.yml — tag-triggered (push vX.Y.Z) -> verify (build + embedded-skills drift + tests) -> goreleaser GitHub release -> build-npm + npm publish (platform pkgs then meta). Auth via NPM_TOKEN secret because the repo is PRIVATE (OIDC provenance needs public). Skills drift-check folded in. REMAINING (deferred, not blocking a first release): (a) switch to OIDC trusted publishing + provenance once the repo is public; (b) changesets for auto version PRs (root package.json exists, no @changesets/cli yet); (c) plugin manifests (.claude-plugin/.codex-plugin/.cursor-plugin) + version sync if we ship as a harness plugin.

#### 2026-09-03T00:29:49Z

OIDC + changesets DONE (commit b3d928e, pushed). release.yml is now the sightmap-style 3-job flow: version (changesets/action -> Version Packages PR, tags vX.Y.Z on merge) -> goreleaser (verify + build + GH release) -> publish-npm (OIDC trusted publishing + provenance, id-token: write, no NPM_TOKEN). Changesets wired: .changeset/{config.json,README,first-public-release.md}; @sightmap/sightkick (generator/npm) is the sole versioned pkg (added to pnpm workspace, @sightkick/runtime marked private, vestigial meta optionalDependencies dropped since build-npm-packages regenerates them at release). version-packages uses npx --yes @changesets/cli (no CI install, mirrors sightmap). Verified locally: changeset status -> only @sightmap/sightkick@minor; version bump -> 0.1.0 + CHANGELOG; frozen-lockfile install clean. Also added ci.yml (per-PR generator drift-check/tests + runtime typecheck/tests). DEFERRED (non-blocking): per-harness plugin manifests + sync-manifest-versions.mjs — sightkick ships as CLI+skills, not yet a harness plugin.