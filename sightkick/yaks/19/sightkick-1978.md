---
id: sightkick-1978
title: 'sightkick call: call any registered tool by name; signal tools are ''not found in .sightkick'''
status: hairy
type: bug
priority: 2
created: '2027-01-01T22:01:59Z'
parent: sightkick-3abf
tags:
- webmcp
- generator
---

`sightkick call tack set_issue_property_in_list --via webmcp` fails with `tool "set_issue_property_in_list" not found in tack/.sightkick`: `call` resolves the name in the hand-written tool layer (`tools.yaml`) before it delegates, so only the two hand-written tools (`list_issues` works) can be called, and the 18 signal tools can't. `sightmap browser mcp call` reaches them. For `--via webmcp` the page's own registration is the truth: call by name, and take the parameter shape from the page's schema (or the IR's tool list, which now has the signal tools). `--via cli` can go with the old layer ([sightkick-79f1](/sightkick/yaks/79/sightkick-79f1.md)).
