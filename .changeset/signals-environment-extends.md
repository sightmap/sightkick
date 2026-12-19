---
"@sightmap/sightkick": minor
---

An environment can `extends: OTHER`. It inherits the parent's `establish:` and `condition:` bindings, adds its own, and a binding it writes under the same name replaces the parent's. `causes:`, `observes:`, `viewport:` and `platform:` are inherited unless the child sets them, and then the child's value replaces the parent's whole. Environments chain, and lint and the runner see the resolved environment. An unknown parent (with a did-you-mean) or a cycle is a lint error (`env.extends-unknown`, `env.extends-cycle`); an inherited binding is checked once, not again in each child, except where the child changes the platform it is read on.
