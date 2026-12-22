---
"@sightmap/sightkick": patch
---

Recognition judges a list state on the rows its query selects. A list state's sample holds every row of the last component, and the recognizer took the field off all of them, ignoring the query's predicates, so `{list: 'TodoItem[group=$group]'}` listed every row. It now keeps the rows the predicates select, with the captures bound by then substituted (as the driver's query does), and a capture nothing bound can't select.

Each predicate's value is resolved once before the rows are read, so an unbound capture, or a list used as a value, is refused whatever the page showed.

An empty-string predicate in a list state (`{list: 'TodoItem[completed=""]'}`) selects the rows whose property is empty or absent, as it does in a query state. sightmap omits an empty property, so the driver used to select no row at all; it now reads the rows and judges the predicate on them, and recognition judges it the same way. A computed property (`[style:...]`, `[box:...]`) in a list state's predicate is refused in recognition as the driver refuses it.
