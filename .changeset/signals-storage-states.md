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

The storage name goes to `storage get` after a `--` (so a key that starts with a dash is a key, not a flag), and a drive is settled only when every watched read succeeded in two rounds in a row: a storage that can't be read yet (a navigation) is not an absence.

When a driven record holds no read of storage, the report says why: a sightmap older than v0.42.0 has no `browser storage get`, a driver such as the device one can't read storage, and the last failed read's error is shown. `hold:` and `after:` work on a storage state in a signal the driver performs, and a read that fails while the page is navigating is tried again rather than ending the wait. A long non-ASCII stored value is shortened between characters, so reports stay valid UTF-8.
