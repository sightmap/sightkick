---
"@sightmap/sightkick": minor
---

`where:` learns arithmetic (`+`, `-` on numbers: `$after == $before + 1`) and four functions: `contains($s, $t)` (substring, case sensitive; with a list as the first argument, membership), `first($xs)` (the first member, `''` for an empty list) and `disjoint($xs, $ys)` (no member in common; true when either list is empty; the second list may be written out: `disjoint($ids, ['z'])`). All stay total: an operand that isn't a number makes the arithmetic result "not a number", which no comparison holds for, `!=` included. Lint checks the operand types.

A `-` after `and`, `or` or `not` is a sign, not a subtraction (`$on and -1 < $limit`), and lint refuses an arithmetic string literal that is not a finite number at run time (`'Inf' + 1`, `'NaN' + 1`), by the same check evaluation uses.
