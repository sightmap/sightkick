---
"@sightmap/sightkick": patch
---

`{at: 'Search[term=$term]'}` reads a view property declared `extract: {from: url.query, path: term}` off
the page's URL, in the driver as in recognition. The driver (`Runner.at`) read route parameters only: a
precondition bound the capture to `""`, and a literal or bound value was never compared with the URL. It now
waits for the query value as it waits for the route (the daemon's URL match is of the path alone), binds an
unbound capture to it ("" when the URL has no such key), and compares a literal or bound one. The driver and
recognition (`viewProps`) take a property's source from one function, so they can't disagree about it.

The driver judges the route and the query on one sampled URL: a page that moved to another route carrying the same query value has not reached the view, a capture binds from the URL that satisfied the state, `after:` and `hold:` are measured against the combined condition (not the route alone), and two predicates on one property (`[term!=old][term=new]`) each keep their own value. A state about the route alone is still waited for by the daemon.

A comparison other than `=` on a route parameter (`Issue[id!=WEB-1]`) is judged on the page's URL, as it is in recognition; the driver used to wait for the path with that value in it.
