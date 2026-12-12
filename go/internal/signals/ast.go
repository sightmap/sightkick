// Package signals reads the signal notation (docs: the sightkick farm's
// signals-and-procedures dok): signals, scenarios, environments and checks from
// every .sightkick/*.yaml, resolves each name against a sightmap corpus, and
// reports what every signal can do in every environment. Nothing here runs a
// signal, and nothing here reaches the IR or the runtime.
package signals

import "time"

// Kind is the head of a pattern node: an operator, a signal reference, an event
// or a state.
type Kind string

const (
	// Operators.
	KSeq  Kind = "seq"
	KNext Kind = "next"
	KEach Kind = "each"
	KOne  Kind = "one"
	KAny  Kind = "any"
	KOpt  Kind = "opt"
	KRep  Kind = "rep"
	// KSignal is a reference to another signal (`signal: NAME`, `with:`).
	KSignal Kind = "signal"
	// Events.
	KClick    Kind = "click"
	KInput    Kind = "input"
	KKey      Kind = "key"
	KSubmit   Kind = "submit"
	KNavigate Kind = "navigate"
	KRequest  Kind = "request"
	KResponse Kind = "response"
	KMessage  Kind = "message"
	KAppear   Kind = "appear"
	KVanish   Kind = "vanish"
	KReload   Kind = "reload"
	KBack     Kind = "back"
	KForward  Kind = "forward"
	KEnd      Kind = "end"
	KScenario Kind = "scenario"
	// KState is a zero-width assertion.
	KState Kind = "state"
)

var (
	operatorKinds = []Kind{KSeq, KNext, KEach, KOne, KAny, KOpt, KRep}
	eventKinds    = []Kind{KClick, KInput, KKey, KSubmit, KNavigate, KRequest, KResponse, KMessage, KAppear, KVanish, KReload, KBack, KForward, KEnd, KScenario}
)

// causableKinds are the events a driver can perform. Everything else is only
// ever observed. Which of them a given environment can really cause is the
// environment's `causes:`.
var causableKinds = map[Kind]bool{
	KClick: true, KInput: true, KKey: true, KSubmit: true, KNavigate: true,
	KReload: true, KBack: true, KForward: true, KEnd: true, KScenario: true,
}

func (k Kind) isComposite() bool {
	switch k {
	case KSeq, KNext, KEach, KOne, KAny, KOpt, KRep:
		return true
	}
	return false
}

// Node is one element of a pattern. Which fields are set depends on Kind:
//
//	seq next each one any  Children
//	opt rep                Children (exactly one); rep also Min, Max
//	signal                 Name, With
//	click input submit     Query (input also Value)
//	appear vanish          Query
//	key                    Name (the key), In
//	navigate               Query (a view, or *)
//	request response       Query (a request, or *)
//	message                Query (a message, or *)
//	scenario               Scen
//	state                  State
//
// The modifiers (As, Within, After, Hold, Where, Gate, Without) may sit on any
// node they make sense for. Drive nodes of a check also carry Arm.
type Node struct {
	Pos  Pos
	Kind Kind

	Children []*Node
	Min, Max *int

	Name  string
	Query *Query
	In    *Query
	Value *Val
	With  []Bind
	State *State
	Scen  []ScenStep
	Arm   []ScenStep

	As      string
	Within  *Timing
	After   *Timing
	Hold    *Timing
	Where   *Expr
	Gate    *State
	Without []*Node
}

// Describe renders the node's head the way it was written, for messages.
func (n *Node) Describe() string {
	switch {
	case n.Kind.isComposite():
		return string(n.Kind)
	case n.Kind == KSignal:
		return "signal: " + n.Name
	case n.Kind == KKey:
		return "key: " + n.Name
	case n.Kind == KState && n.State != nil:
		return "state: " + n.State.Describe()
	case n.Kind == KScenario:
		return "scenario: " + describeScen(n.Scen)
	case n.Query != nil:
		return string(n.Kind) + ": " + n.Query.Raw
	}
	return string(n.Kind)
}

// QueryKind says what a Query names.
type QueryKind string

const (
	QComponent QueryKind = "component"
	QRequest   QueryKind = "request"
	QView      QueryKind = "view"
	QMessage   QueryKind = "message"
)

// Query is a component query (or, for the other kinds, a single name with the
// same predicate syntax). Component queries are parsed by sightmap's compquery.
type Query struct {
	Pos   Pos
	Raw   string
	Kind  QueryKind
	Wild  bool // `*`: any request or message, any view
	Parts []QPart
	Index int // -1 when unset
}

// QPart is one component of a query chain.
type QPart struct {
	Name  string
	Preds []QPred
}

// QPred is one `[prop op value]`.
type QPred struct {
	Prop string
	Op   string
	CI   bool
	Val  *Val
}

// Val is a value written in a pattern: a literal, a capture (`$x`), a string
// with captures inside it, or (in scenarios) one with `{{param}}` templates.
type Val struct {
	Raw        string
	Capture    string   // the whole value is `$name`
	Interp     []string // `$name`s inside a longer string: uses, never bindings
	Templates  []string // `{{name}}`s
	Structured bool     // a list or mapping literal (a list parameter's value)
	// Fixtures are the `$fixture.NAME.ENTITY.N.FIELD` references written in the
	// value. Load resolves them and writes the fixture's value into Raw, so
	// everything downstream (plans, runs, recognition) sees a literal.
	Fixtures []*FixtureRef
}

// Bind is one `k: v` of a `with:`.
type Bind struct {
	Pos Pos
	Key string
	Val *Val
}

// StateForm is the shape of a state.
type StateForm string

const (
	SQuery   StateForm = "query"
	SAt      StateForm = "at"
	SStorage StateForm = "storage"
	SHistory StateForm = "history"
	SList    StateForm = "list"
)

// State is a level: true while it holds.
type State struct {
	Pos    Pos
	Form   StateForm
	Query  *Query // query, at (a view with route parameters), list
	Negate bool

	StorageKey string
	Path       string
	Equals     *Val
	Absent     bool

	History string // replaced | pushed

	Field string // list: the property read from every match
	As    string // list: the capture that receives the values
}

// Describe renders the state as written.
func (s *State) Describe() string {
	raw := ""
	if s.Query != nil {
		raw = s.Query.Raw
	}
	switch s.Form {
	case SQuery:
		return raw
	case SAt:
		return "{at: " + raw + "}"
	case SStorage:
		return "{storage: " + s.StorageKey + "}"
	case SHistory:
		return "{history: " + s.History + "}"
	case SList:
		return "{list: " + raw + ", field: " + s.Field + "}"
	}
	return string(s.Form)
}

// ScenStep arms or clears a scenario.
type ScenStep struct {
	Pos   Pos
	Name  string
	Clear bool
	Arg   *Val            // `fail: /api/x`: the single parameter
	Args  map[string]*Val // `{path: /api/x, ms: 5}`
}

func describeScen(steps []ScenStep) string {
	var s string
	for i, st := range steps {
		if i > 0 {
			s += ", "
		}
		if st.Clear {
			s += "clear " + st.Name
		} else {
			s += st.Name
		}
	}
	return s
}

// Timing is `within:`, `after:` or `hold:`.
type Timing struct {
	Dur  time.Duration
	Raw  string
	From string // `from: NAME`: an `as:` anchor; empty means the previous element
}

// Yield is one output of a signal.
type Yield struct {
	Pos    Pos
	Name   string
	Branch bool     // `branch`: the name of the matching `one:` arm
	Caps   []string // captures the value reads
	Single string   // the value is exactly `$Single`
}

// Signal is a named pattern.
type Signal struct {
	Pos         Pos
	Name        string
	Description string
	Match       *Node
	Yields      []Yield
	YieldsSet   bool // `yields:` was written
	Anchor      string
	Matches     string

	// Filled by analysis.
	Captures []*Capture
	Refs     []string // signals this one refers to
	Cyclic   bool
}

// Scenario is a fault or data condition a harness can arm.
type Scenario struct {
	Pos     Pos
	Name    string
	Params  []string
	ArmURL  string
	ArmWhen string
	Effects []*Node
}

// Platforms an environment can drive (SEP-0014's `platform`, the values sightkick can run).
const (
	PlatformWeb = "web"
	PlatformIOS = "ios"
)

// Environment says what can be caused and observed, and which scenarios can be armed.
type Environment struct {
	Pos       Pos
	Name      string
	Causes    []string
	Observes  []string
	Scenarios []string
	// Viewport names the size (style.yaml's `viewports:`) the environment runs at.
	Viewport string
	// Platform is what the environment drives: "" or "web" is `sightmap browser`, "ios" is
	// `sightmap device` in the iOS Simulator (device.go).
	Platform string
}

// Check is drive plus judge.
type Check struct {
	Pos     Pos
	Name    string
	Env     string
	Drive   *Node
	Expect  *Node
	Without []NameRef
	Arm     []ScenStep // `scenario:` on the check: armed before driving
	// XFail says the check is expected to fail today, and why. A check that
	// fails as expected is reported `xfail` and doesn't fail the run; one that
	// passes is `xpass`, which does (the marker is stale).
	XFail string
	// Fixture names the dataset the check assumes: the app is reset to it
	// before the drive. Empty means the default (`seed`, fixtures.go).
	Fixture    string
	FixturePos Pos
}

// NameRef is a name with a place.
type NameRef struct {
	Pos  Pos
	Name string
}

// Scope is one `out-of-scope:` entry: a coverage finding the author has
// decided not to close, and why. Kind is the finding's kind and Subjects what
// it is about, so an entry reads like the findings it excuses.
type Scope struct {
	Pos      Pos
	Kind     string // one of coverageKinds
	Subjects []string
	Why      string
}

// Doc is everything read from a .sightkick/ directory.
type Doc struct {
	Corpus string // the `corpus:` key, if any
	// StyleFile is the `style-file:` key: a style layer (style.go) kept outside the
	// tool layer, as a path relative to the .sightkick/ directory. Load reads it as
	// one more file of the layer.
	StyleFile    string
	StyleFilePos Pos
	Signals      []*Signal
	Scenarios    []*Scenario
	Environments []*Environment
	Checks       []*Check
	OutOfScope   []*Scope
	// Fixtures are the named datasets of fixtures.go.
	Fixtures []*Fixture
	// Style is the style layer (style.go); nil when the app declares none.
	Style *StyleDoc
}

// Capture is a `$name` the signal binds.
type Capture struct {
	Name string
	Kind CaptureKind
	// Of is what a list holds (param, result or read).
	Of      CaptureKind
	Pos     Pos
	Source  string // the element that binds it
	Derived bool   // a part's parameter, exposed as `Part.name`
	InRep   bool
	Yielded bool
}

// CaptureKind is what a capture becomes in a procedure (dok §7).
type CaptureKind string

const (
	CParam  CaptureKind = "param"
	CResult CaptureKind = "result"
	CRead   CaptureKind = "read"
	CList   CaptureKind = "list"
	// CBranch is a yield that names the matching `one:` arm. It is a result
	// where the arm can only be observed, and a parameter where a scenario
	// can cause it, so it is neither until an environment is chosen.
	CBranch CaptureKind = "branch"
)

// causedNow says whether a leaf event is something the procedure does, given
// whether it already did something. A click, input, key, submit, reload, back,
// forward or end is always done. A navigation is done only when nothing was
// done before it (the load that starts the flow); after a caused event it is
// that event's consequence, and only observed.
func causedNow(k Kind, causedSoFar bool) bool {
	switch k {
	case KClick, KInput, KKey, KSubmit, KReload, KBack, KForward, KEnd:
		return true
	case KNavigate:
		return !causedSoFar
	}
	return false
}

// walkNodes visits n and everything under it, including `without:` patterns,
// which it flags.
func walkNodes(n *Node, fn func(n *Node, inWithout bool)) {
	var rec func(n *Node, w bool)
	rec = func(n *Node, w bool) {
		if n == nil {
			return
		}
		fn(n, w)
		for _, c := range n.Children {
			rec(c, w)
		}
		for _, c := range n.Without {
			rec(c, true)
		}
	}
	rec(n, false)
}
