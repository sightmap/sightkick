---
id: sightkick-ce6b
title: 'Coverage lint: every value, request outcome, component and signal is reached by a check or marked out of scope'
status: shorn
type: task
priority: 3
created: '2026-12-08T22:34:09Z'
parent: sightkick-ae5a
---

The spec is open-world, so a builder fills silence by inventing (todo-next rebuild: invented ListStatus=error, unspecified failure for load/toggle/delete, unchecked list order, undriven DeleteTodo). Lint over corpus x signals x checks: report signals no check drives, any: branches no check pins, components no signal reads, requests without a failure outcome, and (once sightmap declares value sets) declared values no check sees and values a check sees that aren't declared. Each can be marked out of scope explicitly. Prove on todo-next: lint flags the rebuild's gaps on the pre-fix design.

#### 2026-12-08T22:43:02Z

*signals-design · kind: move · from: hairy · to: shaving · thread: ksQQANpW1ROXRWmVe1i-j6eRDJLOAKrZr5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: hairy -> shaving

#### 2026-12-09T00:09:41Z

*signals-design*

Built: `sightkick signals lint <app> --coverage` (sightkick cd46cbf; potemkin 4b62164d).

Decision: a flag on lint, not a new command. Coverage reads the same Loaded design lint already resolves, shares its table style, and a clean resolve is its precondition (skipped while there are errors). Default lint is unchanged. Findings are warnings (exit 0); --strict implies --coverage and exits non-zero while any is open.

Findings: unchecked (signal no check drives/judges/reaches via a driven signal); unpinned (an any: branch the policy never takes and no check performs WITH an observed effect after it, or a one: arm no check names via the branch yield); no-failure (corpus request no signal observes with a failing status); unordered (list-read component where no checked signal uses seq/before/sorted_by/same_relative_order); unread (corpus component/request/view/message or property no signal reads; reading through another's property counts); stale-scope (an out-of-scope entry that excuses nothing).

Marker, one rule in one place: a top-level out-of-scope: list in the signals file. Each entry is "<kind>: <subject or [subjects]>" plus a required why:. Subjects resolve like any name (did-you-mean); a component entry for unread also covers its properties. JSON: coverage.findings / coverage.outOfScope.

Subtle rule: for any:, a check merely pressing the branch is not enough. BlankIsIgnored presses Enter to see nothing happen; that must not count as pinning "Enter submits". A caused event counts only if a later non-negated observation (response, request, appear, vanish, navigate, state) follows it in the flattened drive. This is what catches the planted Enter bug's escape route.

Proof on todo-next. Pre-rebuild design (before e65e7660/525caa72; delete-removes-the-row and list-is-oldest-first absent): unchecked DeleteTodo + Tidy; unordered TodoItem; no-failure ListTodos/UpdateTodo/DeleteTodo/ClearCompleted; 7 unread. Before ad2a9647 (no add-with-enter check) additionally: unpinned SubmitTodo, any: branch #2 (key: Enter in NewTodoField). Golden: testdata/todo-next.coverage.txt. Current design: every finding fixed or listed. Fixed: failed list load (the gap both builders hit) now has ListStatus status=error, the corpus says those are all the values, signal LoadFails + check load-fails-says-so, app change in TodoApp.tsx. Listed with reasons: Tidy; failed toggle/delete/clear; static copy; list wrapper. lint --strict exits 0. 11/11 checks pass twice on the reference app (sightmap built from sightmap/go, sightkick from generator/, vite on 57003); reverting only TodoApp.tsx fails load-fails-says-so with the status stuck on loading.

Seam: coverage.go valueFindings() and the comment above coverageKinds: TODO(sightmap-2ff2), declared values no check reaches / observed values not declared.

For Joel to decide / not done: (1) failed toggle/delete/clear are excused as unspecified, not designed: decide the behaviour or keep the excuse. (2) unread is noisy on copy (labels, placeholder); I excused 7 in todo-next. Maybe a default for static-copy properties once sightmap can mark them. (3) no-failure counts only a response: with a failing status literal; a wildcard response (*[status=500]) doesn't cover a named request. (4) unchecked treats a signal reached only via without: as judged; arguable. (5) Not yet looked at: scenarios no check arms, checks that assert nothing. (6) Pre-existing: npm run typecheck fails in village/plumb and tsconfig.node.json (missing marked / lucide-preact); todo-next typechecks ok. (7) examples/burrito/.sightkick/item.yaml had an uncommitted Login tool in the sightkick worktree that is not mine; I left it out of the commit.

#### 2026-12-09T00:09:47Z

*signals-design · kind: move · from: shaving · to: shorn · thread: ksQQANpW1ROXRWmVe1i-j6eRDJLOAKrZr5IBxBCA0aLJyrhJPreUvVwLftHG*

moved: shaving -> shorn
