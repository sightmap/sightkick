---
"@sightmap/sightkick": minor
---

Run signals and checks against a native iOS app through `sightmap device`. An environment says
`platform: ios`; `sightkick signals run --env test-ios` performs a signal in it, and `sightkick signals
check --on test-ios` runs the checks of any environment there, with the same corpus names and the same
signals. The backend drives with `click`/`fill`/`key`, reads the screen from `snapshot --json` (waiting
for a state and reading properties are done over the tree, as `device` has no `expect` or `get`), reads
the app's requests and console from `network list` and `console list` (classifying log lines against the
corpus's `messages:`), and loads by relaunching the app with its launch query (`fixture`, `fail`,
`latency`, `scenario`) written to the app's `potemkinParams` default. A check the iOS environment can't
perform (it names an event the environment doesn't `causes:`, or a scenario it doesn't arm) is reported
`skip` and never fails the run; so is every style check. An iOS environment that names a viewport is a
lint error. `device` needs a session started with `sightmap device start --app X.app --probe --detach
--sightmap-dir <corpus>` and an app built with the `get-task-allow` entitlement.
