---
"@sightmap/sightkick": patch
---

signals lint reads `tools:` entries that export a signal (`signal:`, `description:`, `params:` with `required:`/`as:` for reads, `offered:`, `env:`) and an environment's `offers: [tools]`, checks each tool is performable where it is offered, and reports the tools as an agent will see them.
