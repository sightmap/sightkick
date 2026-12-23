---
"@sightmap/sightkick": patch
---

`sightkick browser --webmcp` turns native WebMCP on in Google Chrome again: it passes `--enable-features=WebMCP`, the switch current Chrome honours, instead of `WebMCPTesting`, which Chrome 159 ignores. The `sightkick-debug` skill and the inspector's notes say the same.
