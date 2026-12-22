---
"@sightmap/sightkick": minor
---

`at: View[prop=…]` on a view property the page's URL doesn't hold is a lint error at load (`resolve.at-property`). The URL holds a route parameter (unless a `url.path` property renames it), a `url.path` property and a `url.query` property; anything else (such as a route parameter that a `url.path` property renamed) was never compared or waited for, so `at: 'Item[id=a]'` passed on any page of the view and `at: 'Item[id=$x]'` left `$x` unbound. That is a static fact about the corpus, so it is refused where the state is written, in a signal, a drive, an `expect:` and a precondition's `holds:`. The driver fails such a state, should one get past lint, instead of skipping the property.
