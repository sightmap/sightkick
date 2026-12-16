---
"@sightmap/sightkick": patch
---

`{at: 'Search[term=$term]'}` reads a view property declared `extract: {from: url.query, path: term}` off
the page's URL, in the driver as in recognition. The driver (`Runner.at`) read route parameters only: a
precondition bound the capture to `""`, and a literal or bound value was never compared with the URL. It now
waits for the query value as it waits for the route (the daemon's URL match is of the path alone), binds an
unbound capture to it ("" when the URL has no such key), and compares a literal or bound one. The driver and
recognition (`viewProps`) take a property's source from one function, so they can't disagree about it.
