---
id: sightkick-a879
title: 'Corpus source seam: local corpora now, atlas later'
status: shorn
type: decision
priority: 2
created: '2026-08-29T16:51:08Z'
parent: sightkick-03cb
tags:
- extension
- atlas
---

A CorpusSource interface so provenance is pluggable: local corpora managed by the extension NOW; atlas fetch LATER; upstream repo for examples. Lets us hoist the atlas out without a rewrite. Extension manages its own local corpora as the starting point.

#### 2026-08-31T14:19:38Z

DONE + live-verified. CorpusSource seam in packages/extension/src/corpus.ts: listCorpora() merges BUNDLED (corpora/index.json) + LOCAL (chrome.storage.local userCorpora; local overrides bundled by id); getIr() returns inline ir (local) or fetches irFile (bundled); add/removeLocalCorpus + validateCorpus (name + >=1 valid match pattern + IR with tools[]). Background injector AND document_start bridge both resolve corpora through the seam, so a local corpus injects with no code change. Popup: add-corpus form (name, comma-sep match globs, IR JSON = sightkick build output), origin badges (bundled/local), delete for local. RPC: addCorpus/removeCorpus (validate -> store -> enable -> re-sync content scripts). Pure mergeCorpora + validateCorpus unit-tested (9 extension tests). Live: seeded a local corpus via storage, disabled bundled -> navigate -> window.__sightkick_host={corpus:acme-local,source:local}, tools=[acme_ping], call drove real DOM. This is the 'extension manages local corpora NOW, atlas LATER' decision: atlas slots behind listCorpora/getIr. Committed ab76405 (started local git history; config.yaml + .yaks gitignored).