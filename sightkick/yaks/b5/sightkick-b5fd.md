---
id: sightkick-b5fd
title: Need a select_option tool for custom dropdowns (jb-select); fill only handles native inputs
status: dead
type: feature
priority: 2
created: '2026-09-02T05:08:35Z'
tags:
- generator
- runtime
- eval
---

Dogfooding jetblue checkout: set_passenger (a fill tool over FormField[label] FieldInput) fills the native text inputs fine (First/Last name, email, address, city, zip, phone — b194 label match works live), but the Gender/DOB-Month/State fields are custom jb-select widgets (no native <select>/<input>; a button + jb-flyout options list). fill can't set them, so the traveler form can't be completed via tools and Seats & Extras stays gated by validation. Need a select_option / choose-style tool (like burrito's choose_option): open the dropdown, pick the option by label. Open question: does jb-select open on an A/C click (Angular, likely yes) or is it trusted-gated like the react-aria date picker (d408)? If A/C works, this is a straightforward generator/manifest pattern (click the field, click the option); author it and dogfood. Forcing-function catch from the full-funnel live run.

#### 2026-09-02T05:09:53Z

VIABLE: a trusted click on the Gender jb-select opens its jb-flyout with 10 [role=option] entries — so select_option = click the field, then click the option by label (open question of A/C vs trusted-click for the OPEN remains, but Angular jb-select likely responds to A/C unlike the react-aria date picker d408). This is the wall for completing jetblue's traveler form: Gender + DOB(Month/Day/Year) + State are jb-selects; set_passenger fills the 7 native text fields fine (name/email/address/city/zip/phone landed live) but can't touch these, so continue_checkout_step stays on Traveler Details. Next: author select_option in the manifest + map the jb-select/jb-flyout option components, then dogfood to complete the form and reach Seats & Extras.

#### 2026-09-04T02:55:03Z

LIVE FINDING (jetblue checkout jb-select: Gender/Title/Month/Day/Year/Country/State) — these are NOT trusted-input gated; correcting an earlier wrong call (same class as the airport combobox). Synthetic MOUSE click OPENS the listbox but does NOT commit an option (even the runtime clickElement's full pointerdown/mousedown/pointerup/mouseup/click). The KEYBOARD modality commits MAIN-WORLD: click trigger to open (focus moves into the listbox), then ArrowDown/typeahead to the option + Enter — verified live (Gender->Male, Day->3 committed & held via dispatched key events; runtime already has a keypress step op). => select_option is implementable as a main-world runtime primitive (open -> keyboard-select-by-option-text -> Enter); NO host/trusted round-trip needed. Design: (1) target the VISIBLE field instance (Month/Day/Year render responsive desktop+mobile DUPLICATES, e1ce class); (2) navigate deterministically by matching each option's text via ArrowDown rather than typeahead (typeahead worked single-char but was flaky multi-char / long numeric lists like Year); (3) commit Enter, verify trigger text / !jb-invalid.

#### 2026-09-04T03:07:25Z

SUPERSEDES the keyboard note above — vindicates the 'use the same affordance a user does' principle. ROOT CAUSE: the two-click model (click box -> click option) works main-world; the failure was that runtime clickElement dispatches on the RESOLVED node (<jb-select-option>), but a real click hit-tests to an INNER child (jb-select-option > div.body) where the handler lives — an event dispatched on the ancestor never reaches it. Verified live: dispatching the SAME faithful pointer+mouse sequence on document.elementFromPoint(center) commits Gender/Month/Day/Year main-world (incl. the long scrolled Year list, after scrollIntoView). FIX = runtime click primitive, NOT a custom select_option op: clickElement should scrollIntoView({block:'center'}), elementFromPoint at the node center, and dispatch on that topmost element (fallback to the node if null/outside). General (any custom-element widget whose target is an inner child) and likely also helps the 'portal-rendered menu' gap (elementFromPoint is coordinate-based). No arrow keys, no trusted/host round-trip. Corpus still needs jb-select option components mapped so a plain two-click tool can target them.

#### 2026-09-04T04:06:31Z

Resolution path: the clickElement hit-test fix ([sightkick-2bf4](/sightkick/yaks/2b/sightkick-2bf4.md)) means the two-click affordance (open + click option) works main-world — NO custom select_option op needed. Optional/grouped semantic tools land via [sightkick-f849](/sightkick/yaks/f8/sightkick-f849.md). b5fd's original 'select_option tool' framing is obsolete; the remaining jetblue-side work is mapping jb-select option components + authoring grouped set_passenger/set_dob/set_contact_info tools.