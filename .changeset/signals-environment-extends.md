---
"@sightmap/sightkick": minor
---

An environment can `extends: OTHER`. It inherits the parent's `establish:` and `condition:` bindings, adds its own, and a binding it writes under the same name replaces the parent's. `causes:`, `observes:`, `viewport:` and `platform:` are inherited unless the child sets them, and then the child's value replaces the parent's whole. Environments chain, and lint and the runner see the resolved environment. An unknown parent (with a did-you-mean) or a cycle is a lint error (`env.extends-unknown`, `env.extends-cycle`); an inherited binding is checked once, not again in each child, except where the child changes the platform it is read on (a procedure binding is read again in each child, since its `from:` chain runs in the child's bindings, but what is wrong with it in itself is still reported once).

`extends: ""` is a lint error (`env.extends-empty`) rather than a silent "no parent", and an environment whose parent chain fails (a cycle, or a parent that isn't declared) inherits nothing from it, so the fields it ends up with don't depend on declaration order and no secondary errors follow from a half-merge.
