---
"@sightmap/sightkick": patch
---

`signals lint` prints each signal's derived signature as one line under its name, `params: … reads: … results: …` (`-` for none; a list capture is `name[]`, in the header too; a signal with no captures prints `(no captures)` instead), and `--json` carries the same three lists on every signal (`params`, `reads`, `results`). A reader sees what a caller supplies, what the procedure reads off the page before acting, and what the app decides, without reading the capture list. Exit codes are unchanged.
