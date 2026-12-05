---
id: sightkick-bd79
title: 'Eval: agent-in-the-loop harness (does an LLM complete tasks via tools+guidance vs scraping?)'
status: hairy
type: idea
priority: 2
created: '2026-08-30T19:03:50Z'
tags:
- eval
---

The real risk is agent behavior, not mechanics. Build a harness that runs a real LLM agent (our getTools/executeTool client) against a served demo for a set of task prompts, and scores: completed-via-tools vs fell-back-to-scraping, #turns, whether it followed guidance breadcrumbs, whether it re-read tools after navigation. Reuses/《becomes》the sidebar CUA ([sightkick-a226](/sightkick/yaks/a2/sightkick-a226.md)). Gives us a regression signal on tool-generation patterns.

#### 2026-08-30T20:08:56Z

MANUAL EVAL WIN (ChatGPT, native Chrome, search SPA, read-only): agent completed the full cross-view flow correctly. search -> followed after_navigation guidance -> client-side nav / -> /results -> tool set changed to [list_results,set_sort] (agent explicitly noted the nav made them available) -> list_results (USED tool output, did NOT scrape) -> set_sort -> followed 'now' guidance -> re-read list_results, confirmed reorder. Validates: view-scoped dynamic registration across SPA nav w/ a real agent, guidance breadcrumbs followed, rich returns consumed (contrast: Google demo's ack-only -> scraping+shaky), reliable multi-step sequencing. Not yet covered: mutations/guards, MPA abandoned-promise, other agents. This is exactly what the harness should automate.

#### 2026-08-30T20:43:37Z

First real agent-in-loop datapoint (ChatGPT, native Chrome WebMCP, search SPA, mutating flow): completed search->list_results->select_flight(f2)->book = BK-F2 with ZERO manual nudging. Agent followed guidance breadcrumbs at every hop ('followed the search tool's instruction', 'the tool confirmed the selection and instructed booking as the next action'), consumed rich returns (did not scrape), and observed view-scoped re-registration ('results page exposed the four tools only after search navigated there'). Contrast: Google flight demo couldn't chain 2 calls. Wrinkle: agent's FIRST move targeted a generic text field before recovering to the search tool -> sharper tool descriptions may cut first-move friction. NOT yet tested by an agent: guard/skipped repeat path, cross-page (MPA) navigation mid-tool, non-ChatGPT agents.