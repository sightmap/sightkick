---
"@sightmap/sightkick": patch
---

Recognition judges a list state on the rows its query selects. A list state's sample holds every row of the last component, and the recognizer took the field off all of them, ignoring the query's predicates, so `{list: 'TodoItem[group=$group]'}` listed every row. It now keeps the rows the predicates select, with the captures bound by then substituted (as the driver's query does), and a capture nothing bound can't select.

A row that lacks a property is not one whose property is empty: `[tag=""]` selects the rows that carry an empty `tag`, as the driver's component query does. Each predicate's value is resolved once before the rows are read, so an unbound capture, or a list used as a value, is refused whatever the page showed.
