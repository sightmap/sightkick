---
"@sightmap/sightkick": minor
---

Recognition judges a state or list whose query has a **capture on a component above the last**
(`{list: 'TodoItem[group=$group] TodoIcon', field: name}`) once an earlier step has bound it. The
sample holds every `TodoIcon` with the properties of the row it is in (sightmap's
`Component.property` field, `TodoItem.group`), and the matcher applies the ancestor's predicates,
literal ones too, with the captures bound by then, binding the unbound ones. Needs a sightmap with
`browser get --props Row.prop`; a sample that carries no such property says so instead of listing
nothing. Still refused, with the reason named: an index (`#N`) with a capture above the last, a
computed read (`style:`, `box:`) on such a component, and two components of one name above the last.
