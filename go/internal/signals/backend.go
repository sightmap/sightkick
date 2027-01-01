package signals

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Backend is a live session the runner drives. The CLI implementation shells
// out to `sightmap browser`; tests substitute a scripted one. Everything the
// runner knows about the page it learns through these methods.
type Backend interface {
	// Click, Hover, Fill and Keys perform caused events. Queries are
	// component queries with every capture already substituted. Hover moves
	// the pointer over the target and leaves it there, for what a page shows
	// only while it is hovered.
	Click(query string) error
	Hover(query string) error
	Fill(query, value string) error
	Keys(key, focus string) error
	// Load navigates to url and returns once the new document has replaced
	// the old one, without waiting for the page to settle: a state the app
	// shows while it loads must still be observable.
	Load(url string) error
	// Navigate is Load that also waits for the page to load and settle: for
	// resetting, where nothing is being observed.
	Navigate(url string) error
	History(dir string) error // "back" or "forward"
	ClearStorage() error
	// Resize sets the viewport. It persists across navigation and storage
	// clears, so a runner resizes once before the page it is about to judge.
	Resize(width, height int) error

	// Expect waits for the conditions on a query and reports what it saw when
	// they don't hold.
	Expect(query string, o ExpectOpts) (ExpectResult, error)
	// Get reads properties off every match, in document order. A property
	// the page doesn't carry is absent from the row.
	Get(query string, props []string) ([]map[string]string, error)
	Page() (PageInfo, error)

	// Network and Console read the session daemon's logs, oldest first.
	Network() ([]NetEntry, error)
	Console() ([]ConsoleEntry, error)

	// Probe makes the page write a line to the console, for logsLive.
	Probe() error

	// Drain returns the commands run since the last call, for the trace.
	Drain() []string
}

// LiveChecker is a Backend that knows whether its logs are recording without a round trip through
// the app. The runner asks it instead of writing a probe line and waiting for it (Backend.Probe).
type LiveChecker interface{ Live() error }

// Fetcher is a Backend that can call an endpoint from the page, with the page's
// own session (cookies): what an `http:` binding does.
type Fetcher interface {
	Fetch(method, path, body string) (status int, err error)
}

// InterceptRule is one request the driver answers or delays itself: a corpus
// request, and what happens to it (a `driver:` binding).
type InterceptRule struct {
	Request string
	Status  int
	DelayMs int
	Abort   bool
	// Nth, when set, limits the rule to the nth matching request (1 is the
	// first): the earlier ones go through untouched, and only that one is
	// answered. 0 is every match.
	Nth int
}

// Interceptor is a Backend that can intercept requests (sightmap's
// `browser intercept`). Clear removes every rule this session added.
type Interceptor interface {
	Intercept(r InterceptRule) (id string, err error)
	InterceptClear() error
}

// PointClicker is a Backend that can click at absolute viewport coordinates
// (CSS pixels): what `click: Q` with `at:` needs, once the runner has worked
// out where in Q's box the point is.
type PointClicker interface {
	ClickAt(x, y int) error
}

// Focuser is a Backend that can move keyboard focus: what `focus:` and `blur:`
// cause. Queries have every capture substituted, like a click's.
type Focuser interface {
	// Focus gives the element keyboard focus without clicking it.
	Focus(query string) error
	// Blur moves focus off the element, when it has it.
	Blur(query string) error
}

// Historian is a Backend that can say how the page's most recent navigation
// changed the session history: what a `{history: ...}` state is about.
type Historian interface {
	// WatchHistory starts recording navigations from the start of every
	// document. It comes before the navigation to be judged: one that has
	// happened already is not seen.
	WatchHistory() error
	// LastNavigation is "pushed", "replaced", "reloaded" or "traversed" (Back
	// or Forward), or "" when the page isn't recording.
	LastNavigation() (string, error)
}

// How a page changed its own history (Event.Nav, Navigation.Type).
const (
	NavPushed    = "pushed"
	NavReplaced  = "replaced"
	NavTraversed = "traversed"
	// NavLanded is not a navigation: it is the page the record begins on (what
	// setup left, or the first document of a capture). It tells `{at: VIEW}`
	// where the page was before anything the record holds happened, and is
	// otherwise not an event: no `navigate:` matches it and nobody did it.
	NavLanded = "landed"
)

// Navigation is one change the page made to its session history inside a
// document: a router's `pushState`, a redirect's `replaceState`, Back or
// Forward between entries of the same document.
type Navigation struct {
	Type string // NavPushed, NavReplaced or NavTraversed
	URL  string // where the page went, absolute
	At   time.Time
}

// NavigationLog is a Historian that also keeps every navigation the page makes
// rather than only the latest, so a record can say where the page was at each
// moment (`{at: VIEW}`) and not just where the driver sent it.
type NavigationLog interface {
	Historian
	// BeginNavigations forgets the log (what the page did before the record is
	// not the record's) and returns the page's URL, read in the same call: a
	// navigation is either already in that URL or in the log that follows, and
	// none falls between them.
	BeginNavigations() (url string, err error)
	// DrainNavigations returns the navigations since the last call (or since
	// watching began), oldest first, and forgets them. A document's log goes
	// with the document: a driver that is about to replace the page reads it
	// first.
	DrainNavigations() ([]Navigation, error)
}

// ErrNoNavigationLog is what a driver binding reports when the sightmap binary has no
// `navigations list`, the daemon's log of how each tab's page got where it is.
var ErrNoNavigationLog = errors.New("not supported by this sightmap: it has no `navigations list` (sightmap v0.45.0 or newer keeps the page's navigation log)")

// ErrNoIntercept is what a driver binding reports when the sightmap binary has
// no `browser intercept` verb.
var ErrNoIntercept = errors.New("not supported by this sightmap: it has no `browser intercept` verb")

// ExpectOpts are what a state asks `browser expect` for: the conditions on the last
// component of the query, and the timing.
type ExpectOpts struct {
	Props     []string // NAME=VALUE (also NAME!=VALUE; NAME= means absent)
	Gone      bool
	Timeout   time.Duration
	For       time.Duration
	NotBefore time.Duration
	URL       string // page path glob
}

// ExpectResult is the outcome of an expect. Msg is what the CLI said when it
// didn't hold (the want and what it saw).
type ExpectResult struct {
	OK  bool
	Msg string
}

// PageInfo is `browser get page`.
type PageInfo struct {
	URL   string `json:"url"`
	Title string `json:"title"`
}

// NetEntry is one request in the daemon's network log, with the corpus names
// that classify it and the properties the daemon extracted from its bodies.
type NetEntry struct {
	Index        int         `json:"index"`
	Method       string      `json:"method"`
	URL          string      `json:"url"`
	Status       int         `json:"status"`
	Ts           int64       `json:"ts"`
	DurationMs   int64       `json:"durationMs"`
	ResourceType string      `json:"resourceType"`
	Matches      []string    `json:"matches"`
	Props        []PropValue `json:"props"`
}

// ConsoleEntry is one console record.
type ConsoleEntry struct {
	Index   int         `json:"index"`
	Level   string      `json:"level"`
	Text    string      `json:"text"`
	Ts      int64       `json:"ts"`
	Matches []string    `json:"matches"`
	Props   []PropValue `json:"props"`
}

// PropValue is a daemon-extracted property.
type PropValue struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// At is when the response arrived: the daemon stamps a request when it is
// sent, and says how long the answer took.
func (e NetEntry) At() time.Time {
	return time.UnixMilli(e.Ts + e.DurationMs)
}

// Path is the URL's path.
func (e NetEntry) Path() string {
	if u, err := url.Parse(e.URL); err == nil {
		return u.Path
	}
	return e.URL
}

// ---------------------------------------------------------------------------
// the sightmap CLI

// CLIBackend drives a session through the `sightmap` binary. Every call names
// the corpus dir, which selects the session; the daemon's own HTTP server is
// read directly for the logs.
type CLIBackend struct {
	Bin       string // the sightmap binary
	CorpusDir string // absolute
	Dir       string // working directory for sightmap
	// Human, when set, makes the acts human-like: a pause between one act and the
	// next, and `--human --seed N` on each sightmap input command.
	Human *HumanPace

	mu       sync.Mutex
	log      []string
	watching bool  // the sightmap has the navigation log (checked once)
	navSeq   int64 // the last entry of it that a record has read
}

func (b *CLIBackend) record(args []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.log = append(b.log, "sightmap "+strings.Join(quoteArgs(args), " "))
}

func quoteArgs(args []string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		if a == "" || strings.ContainsAny(a, " \t\n'\"$\\[]*") {
			a = strconv.Quote(a)
		}
		out[i] = a
	}
	return out
}

// Drain implements Backend.
func (b *CLIBackend) Drain() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := b.log
	b.log = nil
	return out
}

// run runs one subcommand. code is its exit status; err is only for a failure
// to run it at all.
func (b *CLIBackend) run(limit time.Duration, args ...string) (stdout, stderr string, code int, err error) {
	return b.runFlagsAt(limit, len(args), args...)
}

// runFlagsAt is run with the session-selecting flag put before args[at:]
// instead of after all of them: a command whose last arguments are positional
// values (after a `--` terminator) takes its flags before them.
func (b *CLIBackend) runFlagsAt(limit time.Duration, at int, args ...string) (stdout, stderr string, code int, err error) {
	b.record(args)
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, b.Bin, withCorpusDir(args, b.CorpusDir, at)...)
	cmd.Dir = b.Dir
	cmd.Stdin = nil
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	err = cmd.Run()
	var ee *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &ee):
		code, err = ee.ExitCode(), nil
	case ctx.Err() != nil:
		err = fmt.Errorf("sightmap %s: no answer after %s", args[0:min(len(args), 2)], limit)
	}
	return so.String(), strings.TrimSpace(se.String()), code, err
}

// withCorpusDir adds the session-selecting `--sightmap-dir` to a command's
// arguments, before args[at:] (at == len(args): at the end). The caller says
// where, because only it knows which `--` is a terminator and which is a value.
func withCorpusDir(args []string, dir string, at int) []string {
	out := append([]string(nil), args[:at]...)
	out = append(out, "--sightmap-dir", dir)
	return append(out, args[at:]...)
}

const cmdLimit = 60 * time.Second

// act runs a command that must succeed.
func (b *CLIBackend) act(args ...string) error {
	_, se, code, err := b.run(cmdLimit, args...)
	if err != nil {
		return err
	}
	if code != 0 {
		return errors.New(se)
	}
	return nil
}

// input runs a command that sends input to the page, paced and humanised when
// b.Human is set.
func (b *CLIBackend) input(args ...string) error {
	if b.Human != nil {
		args = append(args, b.Human.next()...)
	}
	return b.act(args...)
}

func (b *CLIBackend) Click(q string) error { return b.input("browser", "click", q) }
func (b *CLIBackend) Hover(q string) error { return b.input("browser", "hover", q) }

// ClickAt implements PointClicker over `browser click --x --y`, which clicks
// whatever is at the point. A point outside the viewport would click nothing, so
// it is an error here.
func (b *CLIBackend) ClickAt(x, y int) error {
	so, se, code, err := b.run(cmdLimit, "browser", "eval", "--timeout-ms", "3000", "innerWidth+','+innerHeight")
	if err != nil {
		return err
	}
	if code != 0 {
		return errors.New(se)
	}
	var w, h int
	if _, err := fmt.Sscanf(strings.Trim(strings.TrimSpace(lastLine(so)), `"`), "%d,%d", &w, &h); err != nil {
		return fmt.Errorf("the viewport size could not be read from %q", strings.TrimSpace(so))
	}
	if x < 0 || y < 0 || x >= w || y >= h {
		return fmt.Errorf("the point (%d,%d) is outside the %dx%d viewport", x, y, w, h)
	}
	return b.input("browser", "click", "--x", strconv.Itoa(x), "--y", strconv.Itoa(y))
}

// Focus and Blur implement Focuser over `browser focus` and `browser blur`.
func (b *CLIBackend) Focus(q string) error { return b.act("browser", "focus", q) }
func (b *CLIBackend) Blur(q string) error  { return b.act("browser", "blur", q) }

func (b *CLIBackend) Fill(q, v string) error {
	// --clear replaces the field's contents, so a rerun sets the same value.
	return b.input("browser", "fill", q, v, "--clear")
}
func (b *CLIBackend) Keys(key, focus string) error {
	args := []string{"browser", "keys", key}
	if focus != "" {
		args = append(args, "--focus", focus)
	}
	return b.input(args...)
}

// HumanPace paces the acts of a procedure the way a person spaces them (`signals
// run --human`): a short, varied pause before every act but the first, and a seed
// for each act's own human-like motion, which sightmap carries out (`--human
// --seed N`). The pause between acts is sightkick's; the pointer path, scroll and
// typing within one act are sightmap's. Everything comes from one seed, so a run
// can be repeated.
type HumanPace struct {
	rng   *rand.Rand
	acted bool
	// Sleep waits out a pause; tests replace it.
	Sleep func(time.Duration)
}

// NewHumanPace returns a pace seeded with seed.
func NewHumanPace(seed int64) *HumanPace {
	return &HumanPace{rng: rand.New(rand.NewSource(seed)), Sleep: time.Sleep}
}

// Gap draws the pause before the next act: a lognormal with a median of 600 ms,
// held between 150 ms and 3 s (a glance at what changed, a moment to find the
// next thing).
func (h *HumanPace) Gap() time.Duration {
	d := time.Duration(float64(600*time.Millisecond) * math.Exp(0.5*h.rng.NormFloat64()))
	return max(150*time.Millisecond, min(3*time.Second, d))
}

// next pauses when an act came before, and returns the flags for the act about to
// run.
func (h *HumanPace) next() []string {
	if h.acted {
		h.Sleep(h.Gap())
	}
	h.acted = true
	return []string{"--human", "--seed", strconv.FormatInt(h.rng.Int63()|1, 10)}
}
func (b *CLIBackend) Resize(w, h int) error {
	return b.act("browser", "tabs", "resize", strconv.Itoa(w), strconv.Itoa(h))
}
func (b *CLIBackend) ClearStorage() error { return b.act("browser", "clear-storage") }

// loadMarker is set on the page before a navigation starts. It is gone once
// the new document has replaced the old, which is how Load knows the page it
// is looking at is the new one.
const loadMarker = "__sightkickLoad"

// Load starts the navigation with `eval`, which returns as soon as it is under
// way. `browser navigate` waits for the page to load and settle, which would
// swallow exactly the states a signal asks about while the page loads.
func (b *CLIBackend) Load(u string) error {
	js, _ := json.Marshal(u)
	if err := b.act("browser", "eval", "--timeout-ms", "5000", "window."+loadMarker+"=1; location.assign("+string(js)+"); 'ok'"); err != nil {
		return err
	}
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		// A read in the middle of a navigation may fail: that is "not yet".
		so, _, code, err := b.run(10*time.Second, "browser", "eval", "--timeout-ms", "3000", "typeof window."+loadMarker+" === 'undefined' && document.readyState !== 'loading'")
		if err == nil && code == 0 && strings.TrimSpace(lastLine(so)) == "true" {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("the page did not finish replacing itself after navigating to %s", u)
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return lines[len(lines)-1]
}

// probeText is what Probe logs.
const probeText = "sightkick-probe"

// Probe implements Backend.
func (b *CLIBackend) Probe() error {
	return b.act("browser", "eval", "console.debug('"+probeText+"'); 'ok'")
}

// Fetch implements Fetcher: the call is made by the page, so it carries the
// page's cookies (an instance of the app's server).
func (b *CLIBackend) Fetch(method, path, body string) (int, error) {
	m, _ := json.Marshal(method)
	pth, _ := json.Marshal(path)
	init := "{method:" + string(m) + ",credentials:'same-origin'"
	if body != "" {
		bj, _ := json.Marshal(body)
		init += ",headers:{'content-type':'application/json'},body:" + string(bj)
	}
	init += "}"
	so, se, code, err := b.run(cmdLimit, "browser", "eval", "--timeout-ms", "10000", "(async()=>{const r=await fetch("+string(pth)+","+init+");return r.status})()")
	if err != nil {
		return 0, err
	}
	if code != 0 {
		return 0, errors.New(se)
	}
	n, perr := strconv.Atoi(strings.TrimSpace(lastLine(so)))
	if perr != nil {
		return 0, fmt.Errorf("fetch %s %s: no status in %q", method, path, strings.TrimSpace(so))
	}
	return n, nil
}

// Intercept implements Interceptor over `sightmap browser intercept add`.
func (b *CLIBackend) Intercept(r InterceptRule) (string, error) {
	args := []string{"browser", "intercept", "add", r.Request}
	if r.Status > 0 {
		args = append(args, "--status", strconv.Itoa(r.Status))
	}
	if r.DelayMs > 0 {
		args = append(args, "--delay", strconv.Itoa(r.DelayMs))
	}
	if r.Abort {
		args = append(args, "--abort")
	}
	if r.Nth > 0 {
		args = append(args, "--skip", strconv.Itoa(r.Nth-1), "--times", "1")
	}
	so, se, code, err := b.run(cmdLimit, args...)
	if err != nil {
		return "", err
	}
	// An older sightmap prints "unknown subcommand" and exits 0, so stderr is
	// read whatever the status; and a rule that was added prints its id.
	if strings.Contains(se, `unknown subcommand "intercept"`) {
		return "", ErrNoIntercept
	}
	if code != 0 {
		return "", errors.New(se)
	}
	id := strings.TrimSpace(so)
	if id == "" {
		return "", fmt.Errorf("sightmap added no rule (it printed no id): %s", firstLine(se))
	}
	return id, nil
}

// InterceptClear implements Interceptor.
func (b *CLIBackend) InterceptClear() error {
	_, se, code, err := b.run(cmdLimit, "browser", "intercept", "clear")
	if err != nil {
		return err
	}
	if code != 0 || strings.Contains(se, "unknown subcommand") {
		return errors.New(se)
	}
	return nil
}

// Navigate implements Backend.
func (b *CLIBackend) Navigate(u string) error { return b.act("browser", "navigate", u) }

func (b *CLIBackend) History(dir string) error {
	if dir != "back" && dir != "forward" {
		return fmt.Errorf("history %q", dir)
	}
	// sightmap's own verb waits for the page to arrive and fails when the history
	// has no entry that way; an older sightmap has no such verb.
	_, se, code, err := b.run(cmdLimit, "browser", dir)
	if err != nil {
		return err
	}
	if strings.Contains(se, `unknown subcommand "`+dir+`"`) {
		return b.act("browser", "eval", "history."+dir+"(); 'ok'")
	}
	if code != 0 {
		return errors.New(strings.TrimPrefix(se, "sightmap browser: "))
	}
	return nil
}

// navEntry is one entry of the daemon's navigation log (`sightmap navigations list --json`):
// how a tab's page got to a URL. Kinds are loaded, reloaded, pushed, replaced and traversed;
// SameDocument says the page stayed in one document (a router's push or replace, Back between
// entries of one document) rather than getting a new one.
type navEntry struct {
	Seq          int64  `json:"seq"`
	URL          string `json:"url"`
	Kind         string `json:"kind"`
	TS           int64  `json:"ts"`
	SameDocument bool   `json:"sameDocument"`
}

// navigationLog reads the daemon's navigation log, oldest first: what came after seq (0: all
// of it), or only the last n entries when n > 0. An old sightmap has no such command.
func (b *CLIBackend) navigationLog(after int64, last int) ([]navEntry, error) {
	args := []string{"navigations", "list", "--json"}
	if after > 0 {
		args = append(args, "--after", strconv.FormatInt(after, 10))
	}
	if last > 0 {
		args = append(args, "--limit", strconv.Itoa(last))
	}
	so, se, code, err := b.run(cmdLimit, args...)
	if err != nil {
		return nil, err
	}
	if code != 0 {
		if strings.Contains(se, "unknown command") {
			return nil, ErrNoNavigationLog
		}
		return nil, errors.New(firstLine(strings.TrimPrefix(se, "sightmap: ")))
	}
	var ans struct {
		Entries []navEntry `json:"entries"`
	}
	if err := json.Unmarshal([]byte(so), &ans); err != nil {
		return nil, fmt.Errorf("the page's navigation log: unexpected output %q", firstLine(so))
	}
	return ans.Entries, nil
}

// WatchHistory implements Historian. The daemon keeps the log of every navigation of every
// tab from the moment it attached, before the app's own code runs (a redirect during boot
// is there), so nothing is registered: this only says whether the sightmap has the log.
func (b *CLIBackend) WatchHistory() error {
	b.mu.Lock()
	done := b.watching
	b.mu.Unlock()
	if done {
		return nil
	}
	if _, err := b.navigationLog(0, 1); err != nil {
		return err
	}
	b.mu.Lock()
	b.watching = true
	b.mu.Unlock()
	return nil
}

// LastNavigation implements Historian: how the page's most recent navigation changed the
// session history. A load is a push of a new entry; "" when the log holds nothing yet.
func (b *CLIBackend) LastNavigation() (string, error) {
	es, err := b.navigationLog(0, 1)
	if err != nil || len(es) == 0 {
		return "", err
	}
	if k := es[len(es)-1].Kind; k != "loaded" {
		return k, nil
	}
	return NavPushed, nil
}

// BeginNavigations implements NavigationLog. What the page did before is not the record's:
// the log is read from here on, and the page's URL is the last entry's, in the same read, so
// a navigation is either in that URL or in the log that follows and none falls between.
func (b *CLIBackend) BeginNavigations() (string, error) {
	es, err := b.navigationLog(0, 1)
	if err != nil {
		return "", err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.navSeq = 0
	if len(es) == 0 {
		return "", nil
	}
	b.navSeq = es[len(es)-1].Seq
	return es[len(es)-1].URL, nil
}

// DrainNavigations implements NavigationLog: what the page did inside a document since the
// last call. A load, a reload and a Back that brought up another document are the driver's
// own events, not the page's, so they are not here.
func (b *CLIBackend) DrainNavigations() ([]Navigation, error) {
	b.mu.Lock()
	after := b.navSeq
	b.mu.Unlock()
	es, err := b.navigationLog(after, 0)
	if err != nil {
		return nil, err
	}
	var out []Navigation
	for _, e := range es {
		if e.Seq > after {
			after = e.Seq
		}
		if !e.SameDocument {
			continue
		}
		out = append(out, Navigation{Type: e.Kind, URL: e.URL, At: time.UnixMilli(e.TS)})
	}
	b.mu.Lock()
	b.navSeq = after
	b.mu.Unlock()
	return out, nil
}

// Storage implements StorageReader with `sightmap browser storage get NAME`:
// the value (a JSON path into a JSON value works, and an exact key containing
// dots wins over a path into a shorter one), whether anything is stored there.
func (b *CLIBackend) Storage(name string) (string, bool, error) {
	// The name is positional, after a `--`, so the session flag goes before it.
	so, se, code, err := b.runFlagsAt(cmdLimit, 3, "browser", "storage", "get", "--", name)
	if err != nil {
		return "", false, err
	}
	if code != 0 {
		msg := strings.TrimPrefix(strings.TrimSpace(se), "sightmap browser: ")
		// sightmap says "storage get: no localStorage "KEY"" for a key that
		// isn't there and "... with no .path" for a path that isn't in the value:
		// both are an absence. Anything else (storage not readable on this page,
		// an old sightmap with no such verb) is an error.
		if strings.HasPrefix(msg, "storage get: no localStorage ") || strings.Contains(msg, ", with no .") {
			return "", false, nil
		}
		return "", false, fmt.Errorf("reading storage %s: %s", name, firstLine(msg))
	}
	return strings.TrimSuffix(so, "\n"), true, nil
}

// withProps adds props (NAME=VALUE, NAME!=VALUE; NAME= means absent or empty, NAME!= present
// and not empty) to the last component of the query q as predicates, before an occurrence
// index: sightmap's `browser expect` takes what must hold of a component in its query, and
// knows `visible`, `text`, `focused`, `value` and the box by name beside the corpus's own
// properties.
func withProps(q string, props []string) (string, error) {
	if q == "" {
		return "", fmt.Errorf("expect: %s needs a component query", props[0])
	}
	index := ""
	if m := queryIndexRe.FindString(q); m != "" {
		q, index = q[:len(q)-len(m)], m
	}
	var b strings.Builder
	b.WriteString(q)
	for _, p := range props {
		// The first "=" is the operator, so a value may itself hold "!=" or "=".
		i := strings.IndexByte(p, '=')
		if i <= 0 {
			return "", fmt.Errorf("expect: %q is not NAME=VALUE or NAME!=VALUE", p)
		}
		name, val, op := p[:i], p[i+1:], "="
		if name[len(name)-1] == '!' {
			name, op = name[:len(name)-1], "!="
		}
		fmt.Fprintf(&b, "[%s%s%s]", name, op, quoteVal(val))
	}
	return b.String() + index, nil
}

// queryIndexRe is the occurrence index that ends a component query (`Row#2`).
var queryIndexRe = regexp.MustCompile(`#[0-9]+$`)

// Expect implements Backend.
func (b *CLIBackend) Expect(q string, o ExpectOpts) (ExpectResult, error) {
	args := []string{"browser", "expect"}
	if len(o.Props) > 0 {
		var err error
		if q, err = withProps(q, o.Props); err != nil {
			return ExpectResult{}, err
		}
	}
	if q != "" {
		args = append(args, q)
	}
	if o.Gone {
		args = append(args, "--gone")
	}
	if o.URL != "" {
		args = append(args, "--url", o.URL)
	}
	switch {
	case o.For > 0:
		args = append(args, "--for", strconv.Itoa(Ms(o.For)))
	default:
		args = append(args, "--timeout-ms", strconv.Itoa(Ms(o.Timeout)))
	}
	if o.NotBefore > 0 {
		args = append(args, "--not-before", strconv.Itoa(Ms(o.NotBefore)))
	}
	_, se, code, err := b.run(o.Timeout+o.For+cmdLimit, args...)
	if err != nil {
		return ExpectResult{}, err
	}
	if code != 0 {
		msg := strings.TrimPrefix(se, "sightmap browser: ")
		if Ms(o.Timeout) <= 1 && o.For == 0 {
			// An untimed state is read once; say so rather than "timed out after 1ms".
			msg = strings.Replace(msg, "expect: timed out after 1ms", "expect: did not hold when read", 1)
		}
		return ExpectResult{Msg: msg}, nil
	}
	return ExpectResult{OK: true}, nil
}

// Get implements Backend. `get` fails on a query that matches nothing; that
// is an empty list here.
func (b *CLIBackend) Get(q string, props []string) ([]map[string]string, error) {
	cnt, _, code, err := b.run(cmdLimit, "browser", "get", q, "--count")
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, fmt.Errorf("get %s: the page could not be read", q)
	}
	if n, _ := strconv.Atoi(strings.TrimSpace(cnt)); n == 0 {
		return nil, nil
	}
	so, se, code, err := b.run(cmdLimit, "browser", "get", q, "--props", strings.Join(props, ","), "--limit", "0")
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, errors.New(strings.TrimPrefix(se, "sightmap browser: "))
	}
	var rows []map[string]string
	for _, line := range strings.Split(strings.TrimSpace(so), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var raw map[string]any
		if err := json.Unmarshal([]byte(line), &raw); err != nil {
			return nil, fmt.Errorf("get %s: unexpected output %q", q, line)
		}
		row := map[string]string{}
		for k, v := range raw {
			if v != nil {
				row[k] = fmt.Sprint(v)
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// Page implements Backend.
func (b *CLIBackend) Page() (PageInfo, error) {
	so, se, code, err := b.run(cmdLimit, "browser", "get", "page")
	if err != nil {
		return PageInfo{}, err
	}
	if code != 0 {
		return PageInfo{}, errors.New(se)
	}
	var p PageInfo
	return p, json.Unmarshal([]byte(strings.TrimSpace(so)), &p)
}

// sessionPort reads the daemon's HTTP port from the session file. The rule is
// sightmap's (browser.ReadSessionInfo, SessionFilePath): a JSON object with
// `serverPort`, in the corpus dir. It is restated here because that package
// drags in the whole CDP client.
func sessionPort(corpusDir string) (int, error) {
	data, err := os.ReadFile(filepath.Join(corpusDir, ".session"))
	if err != nil {
		return 0, errors.New("no running session: start one with `sightmap browser start --detach --sightmap-dir " + corpusDir + "`")
	}
	var info struct {
		ServerPort int `json:"serverPort"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(data), &info); err != nil || info.ServerPort <= 0 {
		return 0, errors.New("the session file has no serverPort (a legacy session?): restart it")
	}
	return info.ServerPort, nil
}

func (b *CLIBackend) devtools(path string, out any) error {
	port, err := sessionPort(b.CorpusDir)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://localhost:%d%s", port, path))
	if err != nil {
		return fmt.Errorf("reach the session daemon: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("daemon %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	return json.Unmarshal(body, out)
}

// Network implements Backend.
func (b *CLIBackend) Network() ([]NetEntry, error) {
	var r struct {
		Entries []NetEntry `json:"entries"`
	}
	err := b.devtools("/devtools/network", &r)
	return r.Entries, err
}

// Console implements Backend.
func (b *CLIBackend) Console() ([]ConsoleEntry, error) {
	var r struct {
		Entries []ConsoleEntry `json:"entries"`
	}
	err := b.devtools("/devtools/console", &r)
	return r.Entries, err
}

func parseStringList(s string) ([]string, error) {
	var xs []string
	if err := json.Unmarshal([]byte(s), &xs); err != nil {
		return nil, fmt.Errorf("a list parameter is a JSON array of strings: %v", err)
	}
	return xs, nil
}
