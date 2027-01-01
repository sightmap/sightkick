---
"@sightmap/sightkick": minor
---

The CLI driver reads how the page navigated from the daemon's navigation log (`sightmap navigations list`) instead of injecting a Navigation API watcher into every document. The record begins at the log's last entry, drains what came after it (the navigations the page made inside one document: a router's push, a redirect's replace, Back between entries of one document; a load, a reload and a Back into another document are the driver's own events), and `{history: X}` reads the last entry, a load counting as a push. The daemon logs from the moment it attached, across document replacements and before the app's own code runs, so a redirect during boot is never missed, nothing is registered in the session, and a page that replaced its document no longer takes its log with it. **Needs sightmap v0.45.0 or newer**; with an older one a record holds the driver's own loads and acts, with a note, as it did without `browser inject --persist`.
