---
id: sightkick-6c07
title: 'Extension: reach corpus UI without a toolbar popup (options_page) + bundle burrito demo corpus (zero-UI)'
status: shorn
type: task
priority: 2
created: '2026-08-31T15:19:07Z'
parent: sightkick-03cb
tags:
- extension
---

ChatGPT Atlas hides extension management under the profile icon and may not surface an action-icon popup for unpacked extensions, so the add-corpus popup can be unreachable. Two fixes: (1) options_ui{page:popup.html,open_in_tab} so the corpus UI is reachable via Manage extensions -> Details -> Extension options (a tab, no toolbar icon, no raw ID); also works as chrome-extension://<id>/popup.html. (2) bundle the burrito IR as a defaultEnabled demo corpus matched to localhost:5173 so it auto-injects with ZERO UI -> load extension, visit the app, ask the agent.

#### 2026-08-31T15:20:35Z

DONE + verified. manifest options_ui{page:popup.html,open_in_tab:true} makes the corpus UI reachable in Atlas via Manage extensions -> Details -> Extension options (tab), sidestepping the missing action-icon popup; also chrome-extension://<id>/popup.html. Bundled burrito.ir.json (committed snapshot, gitignore exception; build.mjs copies it) as corpus burrito-demo defaultEnabled matched to localhost:5173. Fresh-profile live check: load extension + visit localhost:5173 -> auto-injects, host {corpus:burrito-demo, source:generator:examples/burrito}, tools [list_menu, open_item]. Zero UI needed for the ChatGPT-on-burrito demo.

#### 2026-08-31T15:38:14Z

Added open_manager keyboard command (Alt+Shift+K) -> background chrome.commands.onCommand -> chrome.runtime.openOptionsPage() (opens popup.html in a tab). User's failed shortcut was _execute_action (no-ops with no toolbar). Verified popup-as-tab via CDP: chrome-extension://<id>/popup.html renders the manager (bundled+local corpora, badges, add form) and getState works from a tab context. Three toolbar-free entry points now: keyboard command; chrome://extensions Details (has the ID + service-worker inspector); chrome-extension://<id>/popup.html direct URL (bookmarkable).