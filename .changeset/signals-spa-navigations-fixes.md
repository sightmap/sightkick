---
"@sightmap/sightkick": patch
---

The record of a drive keeps more of what the page did to its own URL. The page a record begins on is read in the same browser call that clears the pre-drive navigation log, so a route change right after the setup is no longer dropped with the log while `{at: VIEW}` reads the older URL. And the driver reads the page's log before every action, not only before a load, so a router push the page made before a click that replaces the document (a link, a form submit) is still in the record; what the page logs during the replacing action itself goes with the old document.
