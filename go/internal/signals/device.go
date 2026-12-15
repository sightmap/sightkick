package signals

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	sm "github.com/sightmap/sightmap/go/sightmap"
)

// DeviceBackend drives an app in the iOS Simulator through `sightmap device`. It is the device
// counterpart of CLIBackend: the runner, the planner and the checker don't know which one they have.
//
// What `sightmap device` gives directly: click, fill, key, snapshots with the corpus's components
// and properties, the app's network log (with the corpus's request properties) and console log. What
// it doesn't, the backend does itself, and each is a filed sightmap gap:
//
//   - `expect` and `get` (sightmap-dbdb): it polls `snapshot --json` and evaluates the conditions in
//     device_tree.go;
//   - console records classified against `messages:` (sightmap-a32d): it classifies them with the
//     corpus (MessagesForRecord);
//   - launch arguments (sightmap-69bb): a "page load" is a relaunch, and the URL's query (`fixture`,
//     `fail`, `latency`, `scenario`) is handed to the app as the value of one UserDefaults key, written
//     with `simctl spawn defaults` before the relaunch. Nothing is a URL on a device; the query is
//     the whole of what a load carries. The app hands that query to its server as a session start
//     (`POST /api/__session__?<query>`), which is what a web page does with its own URL's query: a
//     load, on either backend, starts (or re-arms) a session with the load's query.
//
// A session is started by the person, as `sightmap browser start` is: `sightmap device start --app
// X.app --probe --detach --sightmap-dir <corpus>`. `--probe` matters: only its tree nests the app's
// containers, which descendant queries such as `TodoItem[id=$id] TodoCheckbox` need.
type DeviceBackend struct {
	Bin       string // the sightmap binary
	CorpusDir string // absolute; selects the session
	Dir       string // working directory
	Corpus    *sm.Corpus
	// ParamsKey is the UserDefaults key the app reads its launch query from (native/ apps: potemkinParams).
	ParamsKey string

	mu       sync.Mutex
	log      []string
	udid     string
	bundle   string
	params   url.Values // what the app was last launched with
	filled   string     // the query the last `fill` typed into: it holds the keyboard focus
	lastSnap *DeviceSnapshot
}

// DefaultParamsKey is the launch-query key every app under native/ reads (`native/README.md`).
const DefaultParamsKey = "potemkinParams"

func (b *DeviceBackend) record(args []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.log = append(b.log, "sightmap "+strings.Join(quoteArgs(args), " "))
}

// Drain implements Backend.
func (b *DeviceBackend) Drain() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := b.log
	b.log = nil
	return out
}

// device runs `sightmap device ARGS...`. code is its exit status; err only a failure to run it.
func (b *DeviceBackend) device(limit time.Duration, args ...string) (stdout, stderr string, code int, err error) {
	full := append([]string{"device"}, args...)
	b.record(full)
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, b.Bin, append(full, "--sightmap-dir", b.CorpusDir)...)
	cmd.Dir = b.Dir
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	err = cmd.Run()
	var ee *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &ee):
		code, err = ee.ExitCode(), nil
	case ctx.Err() != nil:
		err = fmt.Errorf("sightmap device %s: no answer after %s", args[0], limit)
	}
	return so.String(), strings.TrimSpace(se.String()), code, err
}

// deviceErr turns the one-line error (`error: ...`, then `Next: ...`) a failed command prints into
// an error whose message is the first line.
func deviceErr(stderr string) error {
	line, _, _ := strings.Cut(stderr, "\n")
	return errors.New(strings.TrimPrefix(strings.TrimSpace(line), "error: "))
}

func (b *DeviceBackend) act(args ...string) error {
	_, se, code, err := b.device(cmdLimit, args...)
	if err != nil {
		return err
	}
	if code != 0 {
		return deviceErr(se)
	}
	return nil
}

// Click implements Backend.
func (b *DeviceBackend) Click(q string) error { return b.act("click", q) }

// Hover implements Backend: a touch screen has no pointer to rest over anything.
func (b *DeviceBackend) Hover(q string) error {
	return errors.New("a device has no pointer to hover with: `hover:` is a web act")
}

// Fill implements Backend. `--clear` replaces the contents, so a rerun sets the same value.
func (b *DeviceBackend) Fill(q, v string) error {
	if err := b.act("fill", q, v, "--clear"); err != nil {
		return err
	}
	b.mu.Lock()
	b.filled = q
	b.mu.Unlock()
	return nil
}

// deviceKeys maps the key names signals use (the web's) to `device key` names.
var deviceKeys = map[string]string{"Enter": "return", "Escape": "escape", "Tab": "tab", "Backspace": "delete", " ": "space",
	"ArrowUp": "up", "ArrowDown": "down", "ArrowLeft": "left", "ArrowRight": "right"}

// Keys implements Backend. `device key` goes to whatever is focused: the field a `fill` just typed
// into already is, and a different `focus` is tapped first.
func (b *DeviceBackend) Keys(key, focus string) error {
	name, ok := deviceKeys[key]
	if !ok {
		name = strings.ToLower(key)
	}
	b.mu.Lock()
	typing := b.filled
	b.mu.Unlock()
	if focus != "" && focus != typing {
		if err := b.act("click", focus); err != nil {
			return err
		}
	}
	return b.act("key", name)
}

// Resize implements Backend: a device has the size it has (`start --device` picks another).
func (b *DeviceBackend) Resize(w, h int) error {
	return errors.New("a simulator can't be resized: pick another `sightmap device start --device`")
}

// History implements Backend.
func (b *DeviceBackend) History(dir string) error {
	return errors.New("a device has no " + dir + " history")
}

// ---------------------------------------------------------------------------
// the session, and loads

type deviceStatus struct {
	Running bool `json:"running"`
	Status  struct {
		UDID      string `json:"udid"`
		BundleID  string `json:"bundleId"`
		AppExited bool   `json:"appExited"`
		Console   struct {
			Streaming bool `json:"streaming"`
		} `json:"console"`
		Network struct {
			Sources []struct {
				Name  string `json:"name"`
				State string `json:"state"`
			} `json:"sources"`
		} `json:"network"`
		Probe *struct {
			State string `json:"state"`
		} `json:"probe"`
	} `json:"status"`
}

func (b *DeviceBackend) status() (*deviceStatus, error) {
	so, se, code, err := b.device(cmdLimit, "status", "--json")
	if err != nil {
		return nil, err
	}
	var env struct {
		OK     bool          `json:"ok"`
		Result *deviceStatus `json:"result"`
	}
	if jerr := json.Unmarshal([]byte(so), &env); jerr != nil || env.Result == nil {
		return nil, fmt.Errorf("device status: %s", firstNonEmpty(se, strings.TrimSpace(so)))
	}
	if code != 0 || !env.Result.Running {
		return nil, errors.New("no running device session: start one with `sightmap device start --app X.app --probe --detach --sightmap-dir " + b.CorpusDir + "`")
	}
	b.mu.Lock()
	b.udid, b.bundle = env.Result.Status.UDID, env.Result.Status.BundleID
	b.mu.Unlock()
	return env.Result, nil
}

func firstNonEmpty(xs ...string) string {
	for _, x := range xs {
		if x != "" {
			return x
		}
	}
	return ""
}

// AppID is the bundle id of the app the session runs, for the runner's base URL (`ios://BUNDLE/`).
func (b *DeviceBackend) AppID() (string, error) {
	st, err := b.status()
	if err != nil {
		return "", err
	}
	return st.Status.BundleID, nil
}

// Live implements the runner's liveness check (LiveChecker): the session is running, the app hasn't
// exited, and the console and a network source are recording. A browser backend proves this by
// logging a line from the page; an app can't be asked to, so the session's own status says it.
func (b *DeviceBackend) Live() error {
	st, err := b.status()
	if err != nil {
		return err
	}
	if st.Status.AppExited {
		return errors.New("the app has exited: its console says why; `sightmap device relaunch` restarts it")
	}
	if !st.Status.Console.Streaming {
		return errors.New("the session is not recording the app's console")
	}
	for _, s := range st.Status.Network.Sources {
		if s.Name == "har" && s.State == "active" {
			return nil
		}
	}
	return errors.New("the session is not recording the app's requests (the HAR source is off: the build needs the get-task-allow entitlement, see `sightmap device status`)")
}

// Probe implements Backend; Live is the real check.
func (b *DeviceBackend) Probe() error { return nil }

// ClearStorage implements Backend: forget the launch query. An app's data is not cleared (a
// simulator has no `reset`, sightmap-69bb); every launch starts a fresh server instance, so the data
// of the previous load is not seen again.
func (b *DeviceBackend) ClearStorage() error {
	if _, err := b.status(); err != nil {
		return err
	}
	b.mu.Lock()
	b.params = nil
	udid, bundle, key := b.udid, b.bundle, b.key()
	b.mu.Unlock()
	// Deleting an absent key fails, which is the state wanted.
	_ = exec.Command("xcrun", "simctl", "spawn", udid, "defaults", "delete", bundle, key).Run()
	return nil
}

func (b *DeviceBackend) key() string {
	if b.ParamsKey != "" {
		return b.ParamsKey
	}
	return DefaultParamsKey
}

// Load implements Backend: the query of rawURL is the launch query; the app is relaunched with it.
// `device relaunch` returns once the app's tree is readable, not once it has loaded its data, so a
// state shown while loading is still observable.
func (b *DeviceBackend) Load(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return err
	}
	if _, err := b.status(); err != nil {
		return err
	}
	q := u.Query()
	b.mu.Lock()
	udid, bundle, key := b.udid, b.bundle, b.key()
	b.params = q
	b.mu.Unlock()
	out, err := exec.Command("xcrun", "simctl", "spawn", udid, "defaults", "write", bundle, key, q.Encode()).CombinedOutput()
	b.record([]string{"(simctl) defaults write " + bundle + " " + key + " " + strconv.Quote(q.Encode())})
	if err != nil {
		return fmt.Errorf("write the launch query: %v: %s", err, strings.TrimSpace(string(out)))
	}
	_, se, code, err := b.device(2*time.Minute, "relaunch")
	if err != nil {
		return err
	}
	if code != 0 {
		return deviceErr(se)
	}
	return nil
}

// Navigate implements Backend: Load, then wait for the screen to stop changing.
func (b *DeviceBackend) Navigate(rawURL string) error {
	if err := b.Load(rawURL); err != nil {
		return err
	}
	deadline := time.Now().Add(8 * time.Second)
	last := ""
	for time.Now().Before(deadline) {
		s, err := b.snapshotText()
		if err == nil && s != "" && s == last {
			return nil
		}
		last = s
		time.Sleep(250 * time.Millisecond)
	}
	return nil
}

// Page implements Backend. A device has no URL; the page is the app, and its query is what it was
// launched with, minus `fixture` (a fixture is applied once: the web removes it from the URL).
func (b *DeviceBackend) Page() (PageInfo, error) {
	st, err := b.status()
	if err != nil {
		return PageInfo{}, err
	}
	b.mu.Lock()
	q := url.Values{}
	for k, v := range b.params {
		if k != "fixture" {
			q[k] = v
		}
	}
	b.mu.Unlock()
	u := "ios://" + st.Status.BundleID + "/"
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	title := ""
	if s, err := b.snapshot(); err == nil {
		title = s.View
	}
	return PageInfo{URL: u, Title: title}, nil
}

// ---------------------------------------------------------------------------
// reading the screen

func (b *DeviceBackend) snapshotRaw() ([]byte, error) {
	so, se, code, err := b.device(cmdLimit, "snapshot", "--json")
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, deviceErr(firstNonEmpty(se, deviceJSONError(so)))
	}
	return []byte(so), nil
}

// deviceJSONError reads the message of a `--json` error envelope.
func deviceJSONError(so string) string {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal([]byte(so), &e)
	return e.Error.Message
}

func (b *DeviceBackend) snapshot() (*DeviceSnapshot, error) {
	raw, err := b.snapshotRaw()
	if err != nil {
		return nil, err
	}
	s, err := ParseDeviceSnapshot(raw)
	if err == nil {
		b.mu.Lock()
		b.lastSnap = s
		b.mu.Unlock()
	}
	return s, err
}

func (b *DeviceBackend) snapshotText() (string, error) {
	raw, err := b.snapshotRaw()
	if err != nil {
		return "", err
	}
	var env struct {
		Result struct {
			Text string `json:"text"`
		} `json:"result"`
	}
	_ = json.Unmarshal(raw, &env)
	return env.Result.Text, nil
}

func (b *DeviceBackend) snapshotHolds(c DeviceConds) (bool, string, error) {
	s, err := b.snapshot()
	if err != nil {
		return false, "", err
	}
	return s.Evaluate(c)
}

// Expect implements Backend, as `sightmap browser expect` does for a page: wait until the conditions
// hold (Timeout), hold continuously (For), or hold only after a delay (NotBefore). The screen is
// read by snapshot; a read that fails because the app is still starting is "not yet".
func (b *DeviceBackend) Expect(q string, o ExpectOpts) (ExpectResult, error) {
	c := DeviceConds{Query: q, Gone: o.Gone}
	for _, p := range o.Props {
		pc, err := parsePropCond(p)
		if err != nil {
			return ExpectResult{}, err
		}
		c.Props = append(c.Props, pc)
	}
	if o.URL != "" {
		// A device has no URL: the page is the app. "On this page" is "the app shows a screen the
		// corpus knows", which is as much as a route says here.
		return b.waitScreen(o)
	}
	start := time.Now()
	budget := o.Timeout
	if o.For > 0 {
		budget = o.For
	}
	untimed := Ms(o.Timeout) <= 1 && o.For == 0
	for {
		readAt := time.Now()
		ok, saw, err := b.snapshotHolds(c)
		el := time.Since(start)
		switch {
		case err != nil:
			saw = err.Error()
			ok = false
		case o.For > 0:
			if !ok {
				return ExpectResult{Msg: fmt.Sprintf("expect: stopped holding after %dms: %s", el.Milliseconds(), saw)}, nil
			}
			if el >= o.For {
				return ExpectResult{OK: true}, nil
			}
			time.Sleep(50 * time.Millisecond)
			continue
		case ok && el < o.NotBefore:
			return ExpectResult{Msg: fmt.Sprintf("expect: held after %dms, before the earliest it may (%dms)", el.Milliseconds(), o.NotBefore.Milliseconds())}, nil
		case ok:
			return ExpectResult{OK: true}, nil
		}
		// A read that began inside the budget and ended after it saw the screen at some moment
		// inside it, but not necessarily the last: a snapshot normally takes 30 ms and, as the
		// app's tree changes, `--probe` can take a second. One more read settles what the screen
		// showed once the budget was up, so the wait never fails on the read's own latency.
		if el >= budget && readAt.Sub(start) < budget && !untimed {
			continue
		}
		if untimed || el >= budget {
			if untimed {
				return ExpectResult{Msg: "expect: timed out after 1ms: " + saw}, nil
			}
			return ExpectResult{Msg: fmt.Sprintf("expect: timed out after %dms: %s", budget.Milliseconds(), saw)}, nil
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// waitScreen waits for the app to show a screen at all.
func (b *DeviceBackend) waitScreen(o ExpectOpts) (ExpectResult, error) {
	deadline := time.Now().Add(o.Timeout)
	for {
		if s, err := b.snapshot(); err == nil && s.View != "" {
			return ExpectResult{OK: true}, nil
		}
		if time.Now().After(deadline) {
			return ExpectResult{Msg: "expect: no screen of the corpus is showing"}, nil
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Get implements Backend: `get` fails on a query that matches nothing; that is an empty list here.
func (b *DeviceBackend) Get(q string, props []string) ([]map[string]string, error) {
	s, err := b.snapshot()
	if err != nil {
		return nil, err
	}
	return s.Get(q, props)
}

// ---------------------------------------------------------------------------
// the logs

type deviceNet struct {
	Index      int      `json:"index"`
	Time       string   `json:"time"`
	Method     string   `json:"method"`
	URL        string   `json:"url"`
	Status     int      `json:"status"`
	DurationMs int64    `json:"durationMs"`
	Source     string   `json:"source"`
	Matches    []string `json:"matches"`
	Props      []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"props"`
}

// Network implements Backend: the app's requests, oldest first. A `summary` entry (status and timing
// only: the build lacks get-task-allow) has no URL, so it names no request and is dropped.
func (b *DeviceBackend) Network() ([]NetEntry, error) {
	so, se, code, err := b.device(cmdLimit, "network", "list", "--json", "--limit", "1000")
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, deviceErr(firstNonEmpty(se, deviceJSONError(so)))
	}
	var env struct {
		Result struct {
			Entries []deviceNet `json:"entries"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(so), &env); err != nil {
		return nil, fmt.Errorf("device network list: unexpected output: %v", err)
	}
	var out []NetEntry
	for _, e := range env.Result.Entries {
		if e.URL == "" {
			continue
		}
		t, _ := parseDeviceTime(e.Time)
		ne := NetEntry{Index: e.Index, Method: e.Method, URL: e.URL, Status: e.Status, Ts: t.UnixMilli(), DurationMs: e.DurationMs, Matches: e.Matches}
		for _, p := range e.Props {
			ne.Props = append(ne.Props, PropValue{Name: p.Name, Value: p.Value})
		}
		out = append(out, ne)
	}
	return out, nil
}

type deviceLog struct {
	Index     int    `json:"index"`
	Time      string `json:"time"`
	Level     string `json:"level"`
	Source    string `json:"source"`
	Subsystem string `json:"subsystem"`
	Message   string `json:"message"`
}

// Console implements Backend: the app's log, oldest first, each record classified against the
// corpus's `messages:` (the device log carries no classification, sightmap-a32d), with its level
// translated to the corpus's: the app's own `info`/`debug` records are LOG, `default` is WARN (os_log
// has no warning level; the app logs one at `default`), `error` and `fault` are ERROR, stdout is LOG
// and stderr ERROR. An app that has exited is an uncaught exception: iOS has no other kind, so a
// record at level `exception` says the process died.
func (b *DeviceBackend) Console() ([]ConsoleEntry, error) {
	so, se, code, err := b.device(cmdLimit, "console", "list", "--json", "--limit", "5000")
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, deviceErr(firstNonEmpty(se, deviceJSONError(so)))
	}
	var env struct {
		Result struct {
			Entries []deviceLog `json:"entries"`
			Last    int         `json:"last"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(so), &env); err != nil {
		return nil, fmt.Errorf("device console list: unexpected output: %v", err)
	}
	b.mu.Lock()
	bundle := b.bundle
	b.mu.Unlock()
	var out []ConsoleEntry
	last := 0
	for _, e := range env.Result.Entries {
		t, _ := parseDeviceTime(e.Time)
		c := ConsoleEntry{Index: e.Index, Level: deviceLevel(e, bundle), Text: e.Message, Ts: t.UnixMilli()}
		b.classify(&c)
		out = append(out, c)
		last = max(last, e.Index+1)
	}
	if st, err := b.status(); err == nil && st.Status.AppExited {
		c := ConsoleEntry{Index: max(last, env.Result.Last+1), Level: "exception", Text: "the app process exited unexpectedly", Ts: time.Now().UnixMilli()}
		b.classify(&c)
		out = append(out, c)
	}
	return out, nil
}

func (b *DeviceBackend) classify(c *ConsoleEntry) {
	if b.Corpus == nil {
		return
	}
	for _, m := range b.Corpus.MessagesForRecord(sm.Message{Index: c.Index, Level: c.Level, Text: c.Text, Ts: c.Ts}) {
		c.Matches = append(c.Matches, m.Name)
		for _, p := range m.Properties {
			c.Props = append(c.Props, PropValue{Name: p.Name, Value: p.Value})
		}
	}
}

func deviceLevel(e deviceLog, bundle string) string {
	switch e.Source {
	case "stdout":
		return "log"
	case "stderr":
		return "error"
	}
	ownRecord := bundle != "" && strings.HasPrefix(e.Subsystem, bundle)
	switch e.Level {
	case "info":
		return "info"
	case "debug":
		return "debug"
	case "error", "fault":
		return "error"
	case "default":
		if ownRecord {
			return "warn"
		}
		return "log"
	}
	return e.Level
}

// parseDeviceTime reads the two stamps the device logs carry: RFC 3339 (network, stdout) and os_log's
// local `2006-01-02 15:04:05.000000-0700`.
func parseDeviceTime(s string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999-0700"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("unrecognized time %q", s)
}
