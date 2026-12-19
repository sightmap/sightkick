---
"@sightmap/sightkick": minor
---

A caused `navigate:` can come at any point of a flow, not only first. The driver loads that view's URL in the running session (carrying the conditions' query, as the first load does), so `navigate: A`, a state, `navigate: B`, a state is driven as written; before, the second navigate was only observed and the run timed out waiting for a URL nobody visited. A `navigate:` is still the page's answer, and only observed, when an action (a click, key, input, `back:`...) was the last thing done before it: `click: Link` then `navigate: View` reads as before. Lint, the planner and the parameter analysis share the one rule (`causedNow`), so the view's route parameters of a later load are parameters, and recognition matches a person's loads against the same elements.
