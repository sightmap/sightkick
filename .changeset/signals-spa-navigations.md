---
"@sightmap/sightkick": minor
---

A check's record holds every **navigation the page makes itself**, not only the driver's loads.
While a check drives, the CLI driver reads the persisted Navigation API watcher's log (`push`,
`replace`, `traverse`) before it replaces the page and when the drive is over, and records each as
a `navigate` event with its URL and how the page navigated. `{at: VIEW}` therefore sees an app's
redirect (`replaceState` after `navigate: Root`) and a tab link's `pushState`: it holds if the page
was at the view where the state is reached or went there within its wait, and it reads and binds the
view's route parameters off the URL (`{at: 'ItemList[tab=$tab]'}`), choosing the view by the
corpus's most-specific-route rule. A navigation the page made is the app's doing, not a person's
action. A driver's load is stamped when it began, so the redirect during it comes after it. A capture's `navigate` may carry `url` and `history` the same way (`docs/capture-format.md`); one with only a URL is at the view the corpus gives that URL, so `navigate: VIEW` matches it as it does a driven record, and one without a URL says which view, and a state that reads a route parameter is unobserved on it.

The watcher that keeps the log is registered once per browser session; a session that already holds the previous watcher gets the new one beside it. With a sightmap that has no `browser inject --persist`, a check that keeps a record still runs: the record holds the driver's own loads and acts, with a note that the page's own navigations aren't recorded.
