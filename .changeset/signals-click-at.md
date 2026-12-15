---
"@sightmap/sightkick": minor
---

`click: QUERY` takes `at: {x: 0.05, y: 0.95}`, a point in the element's box as fractions of its width and height from the top left (0 to 1), for an element whose center is covered: a full-window backdrop under a centred card. The CLI driver reads the element's box (`browser get --props left,top,width,height`) and clicks the point with `sightmap browser click --x --y`, which are absolute viewport pixels, whatever is there. Recognition treats the click as a click on the element, wherever it landed. A device environment can't run it (lint says so).
