---
"@sightmap/sightkick": patch
---

Signal tools run in the page: `sightkick build` compiles each `tools:` entry that exports a signal into a procedure (acts, states with binding predicates, URL and network steps, `where:`, lists, `without:` spans) offered on its precondition's route, and the runtime runs it, reporting done/not_done/unknown, every value supplied or chosen, what a failed step wanted and what the page showed, and which tools came or went. Registration no longer re-registers unchanged tools on SPA navigation. Extracts gain `dom.state`, `dom.has` and `pattern`.
