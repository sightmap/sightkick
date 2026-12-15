---
"@sightmap/sightkick": minor
---

A check's `expect:` can judge **web storage** (`{storage: KEY, path: P, equals: V}`, `absent: true`,
negated) when its record comes from driving. The checker samples the value with
`sightmap browser storage get` while the drive runs and once the page has settled (a sample is one
row, `{value}`, or none for an absence), and the recognizer judges those samples like any state:
within the state's wait, binding a capture `equals:` names, absence as an observed no-row. The
driver also waits for a storage state in a signal it drives. A pattern that reads storage is still
refused for captured sessions (`signals check --capture`): a capture can't see storage, so the check
has no natural instance there, and a record that holds no read of storage can't judge one.
