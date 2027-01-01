---
"@sightmap/sightkick": minor
---

The CLI driver follows sightmap's narrowed `browser expect`: what must hold of the last component of a state (`visible=true`, `disabled!=true`, an empty property) is written in the query it waits for (`IssueRow[visible="true"][disabled!="true"]`), not passed as `--prop`, and `sightkick call --via cli` waits for a component with `expect QUERY` and for a view by reading the page's URL and asking the corpus which view it is, since `browser wait-for` is gone. **Needs sightmap v0.45.0 or newer**, whose queries know `visible`, `text`, `focused`, `value` and the box by name, and for which an empty value matches an absent property (`[note=""]`). With an older sightmap an action's wait for its target to be actionable fails and says so. The `sightkick-debug` skill and the README name the new forms.
