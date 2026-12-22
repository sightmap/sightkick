---
"@sightmap/sightkick": minor
---

`click: QUERY` takes `at: {x: 0.05, y: 0.95}`, a point in the element's box as fractions of its width and height from the top left (0 to 1), for an element whose center is covered: a full-window backdrop under a centred card. The CLI driver reads the element's box (`browser get --props left,top,width,height`) and clicks the point with `sightmap browser click --x --y`, which are absolute viewport pixels, whatever is there. Recognition treats the click as a click on the element, wherever it landed. A device environment can't run it (lint says so).

The point is a whole pixel inside the element's box: a box that begins part-way into a pixel (a flex layout, a transform) is clicked at its first whole pixel, not on the neighbour, and a box with no whole pixel in it fails the step saying so. Point clicks need sightmap CLI v0.41.0 or newer (it reports `left`, `top`, `width` and `height`); an older one fails with that said.

The box is read just before the click, so a target that is still animating in can move in between and the click lands on its old position (a plain `click:` finds the element at click time). Give a step that uses `at:` a `gate:` on a state that holds once the page has settled.
