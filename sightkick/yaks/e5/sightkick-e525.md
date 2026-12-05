---
id: sightkick-e525
title: 'sightkick browser: one-command wrapper (build IR + emit runtime + start sightmap w/ canonical flags + persist-inject)'
status: shorn
type: task
priority: 2
created: '2026-09-03T04:37:41Z'
tags:
- generator
- cli
- runtime
---

Collapse the ~6-step debug/inject setup into one command. Today an agent/user must: sightmap browser start (with the right blink flags/extensions) -> wait -> sightkick runtime -o -> sightkick build -o -> eval the bundle -> load(ir) -> and re-inject per MPA nav. 'sightkick browser <corpus-dir>' does it all: (1) build the IR in-process; (2) emit the embedded runtime bundle; (3) compose a combined runtime+load(ir) script; (4) sightmap browser start --detach with canonical flags baked in (--webmcp adds the ModelContext/ModelContextTesting + DevToolsWebMCPSupport blink flags; pass-through --profile/--cdp-port/--headless/--extensions/--chrome-flag); (5) auto-derive the start URL from the corpus home view (route '/') unless --url; (6) sightmap browser inject --file <combined> --persist so it survives navigations; (7) print drive hints. Shells out to the sightmap CLI (already a hard prereq); errors clearly if sightmap not on PATH. --no-start injects into an existing session. NOTE: the persist-across-nav value depends on sightmap inject --persist actually re-firing on new documents ([sightmap-7ff6](https://github.com/sightmap/sightmap/blob/yaks/sightmap/yaks/7f/sightmap-7ff6.md), being fixed in parallel) - the wrapper works fully for SPAs today (runtime re-registers on route change) and gains MPA coverage once 7ff6 lands, with no wrapper change.

#### 2026-09-03T04:45:38Z

DONE (commit 9ebad83, pushed; CI green). 'sightkick browser <corpus-dir>' one-command wrapper shipped: builds IR in-process, emits embedded runtime, composes combined runtime+load(ir) script, 'sightmap browser start --detach' with canonical flags (--webmcp adds ModelContext/ModelContextTesting+DevToolsWebMCPSupport; --profile/--cdp-port/--headless/--extensions/--chrome-flag pass-through), auto-derives start URL from corpus home view (gen.StartURL; --url overrides), then 'inject --file --persist'. Runs sightmap from the corpus dir so .sightmap/.session lands next to the corpus (discoverable + dodges 9e81 sessionless-fallback). --no-start injects into an existing session. Dir is the first positional, flags after (Go flag pkg stops at first positional). cmd_browser.go + main.go dispatch/usage + gen.StartURL; sightkick-debug skill gains a Quick-start section. Verified live end-to-end on the tasklet app (isolated port): start -> persist-inject -> getTools -> add_task ok:true, driven from the app dir. A 0.4.0 Version Packages PR is now open from the changeset. Persist-across-nav for MPAs rides on [sightmap-7ff6](https://github.com/sightmap/sightmap/blob/yaks/sightmap/yaks/7f/sightmap-7ff6.md) (user fixing in parallel) - no wrapper change needed when it lands.