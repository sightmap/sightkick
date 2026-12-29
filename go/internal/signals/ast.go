// Package signals reads the signal notation (docs: the sightkick farm's
// signals-and-procedures dok): signals, scenarios, environments and checks from
// every .sightkick/*.yaml, resolves each name against a sightmap corpus, and
// reports what every signal can do in every environment. Nothing here runs a
// signal, and nothing here reaches the IR or the runtime.
package signals

import (
	"fmt"
	"time"
)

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
	KFocus    Kind = "focus"
	KBlur     Kind = "blur"
	KHover    Kind = "hover"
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
	// KEdge is not a pattern element: it is the event a dense record derives
	// from two consecutive samples, which `appear:` and `vanish:` match.
	KEdge Kind = "edge"
	// KState is a zero-width assertion.
	KState Kind = "state"
)

var (
	operatorKinds = []Kind{KSeq, KNext, KEach, KOne, KAny, KOpt, KRep}
	eventKinds    = []Kind{KClick, KFocus, KBlur, KHover, KInput, KKey, KSubmit, KNavigate, KRequest, KResponse, KMessage, KAppear, KVanish, KReload, KBack, KForward, KEnd}
)

// causableKinds are the events a driver can perform. Everything else is only
// ever observed. Which of them a given environment can really cause is the
// environment's `causes:`.
var causableKinds = map[Kind]bool{
	KClick: true, KFocus: true, KBlur: true, KHover: true, KInput: true, KKey: true, KSubmit: true, KNavigate: true,
	KReload: true, KBack: true, KForward: true, KEnd: true,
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
//	click focus blur hover Query (click also At)
//	input submit           Query (input also Value)
//	appear vanish          Query
//	key                    Name (the key), In
//	navigate               Query (a view, or *)
//	request response       Query (a request, or *)
//	message                Query (a message, or *)
//	state                  State
//
// The modifiers (As, Within, After, Hold, Where, Gate, Without) may sit on any
// node they make sense for.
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
	// At is where in the element's box a click lands (click only): fractions
	// of its width and height from the top left. Nil clicks its center.
	At *Point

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
	case n.Query != nil:
		d := string(n.Kind) + ": " + n.Query.Raw
		if n.At != nil {
			d += fmt.Sprintf(" at (%g, %g)", n.At.X, n.At.Y)
		}
		return d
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
// with captures inside it, or (in conditions and bindings) one with `{{param}}`
// templates.
type Val struct {
	Raw        string
	Capture    string   // the whole value is `$name`
	Interp     []string // `$name`s inside a longer string: uses, never bindings
	Templates  []string // `{{name}}`s
	Structured bool     // a list or mapping literal (a list parameter's value)
}

// Bind is one `k: v` of a `with:`, or of a call-site `yields:` (Yield), which
// binds the same way but may only name a yield of the callee.
type Bind struct {
	Pos   Pos
	Key   string
	Val   *Val
	Yield bool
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
		out := "{storage: " + s.StorageKey
		if s.Path != "" {
			out += ", path: " + s.Path
		}
		switch {
		case s.Absent:
			out += ", absent: true"
		case s.Equals != nil:
			out += ", equals: " + s.Equals.Raw
		}
		return out + "}"
	case SHistory:
		return "{history: " + s.History + "}"
	case SList:
		return "{list: " + raw + ", field: " + s.Field + "}"
	}
	return string(s.Form)
}

// Point is a place in an element's box, as fractions of its width and height
// from the top left corner: {0, 0} is the corner, {0.5, 0.5} the center.
type Point struct{ X, Y float64 }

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

// Platforms an environment can drive (SEP-0014's `platform`, the values sightkick can run).
const (
	PlatformWeb = "web"
	PlatformIOS = "ios"
)

// Size is a browser viewport in CSS pixels.
type Size struct{ W, H int }

// Environment says what can be caused and observed, and how each precondition
// is established and each condition caused there (its bindings).
type Environment struct {
	Pos      Pos
	Name     string
	Causes   []string
	Observes []string
	// Establish binds a precondition name to how this environment reaches it;
	// Condition binds a condition name to how it is caused here (precond.go).
	Establish map[string]*Binding
	Condition map[string]*Binding
	// Order lists the names in written order, for reports.
	EstablishOrder []string
	ConditionOrder []string
	// Viewport is the browser size the environment runs at; nil leaves the browser as it is.
	Viewport *Size
	// Platform is what the environment drives: "" or "web" is `sightmap browser`, "ios" is
	// `sightmap device` in the iOS Simulator (device.go).
	Platform string
	// Offers lists what the environment presents to an agent: `tools` registers
	// the design's `tools:` (tools.go).
	Offers []string

	// Extends names the environment this one builds on (`extends:`), with the
	// place it is written. Loading resolves it: after that the environment holds
	// what it inherited (extend.go), and own says which of its single-valued
	// keys it set itself.
	Extends    string
	ExtendsPos Pos
	own        map[string]bool
	// skipCheck holds the inherited bindings that need no second look in this
	// environment (extend.go).
	skipCheck map[*Binding]bool
}

// Check is drive plus judge.
type Check struct {
	Pos    Pos
	Name   string
	Env    string
	Drive  *Node
	Expect *Node
	// Given is the precondition the drive starts from; Condition the
	// conditions it runs under (precond.go).
	Given     string
	GivenPos  Pos
	Condition []*CondUse
	Without   []*Node
	// XFail says the check is expected to fail today, and why. A check that
	// fails as expected is reported `xfail` and doesn't fail the run; one that
	// passes is `xpass`, which does (the marker is stale).
	XFail string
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
	Corpus        string // the `corpus:` key, if any
	Signals       []*Signal
	Preconditions []*Precondition
	Conditions    []*Condition
	Environments  []*Environment
	Checks        []*Check
	OutOfScope    []*Scope
	Tools         []*Tool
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

// cause is what a walk through a pattern has made the procedure do so far.
// It decides whether a `navigate:` is the driver's own load or the page's
// answer, and whether a state is read before acting or observed after.
type cause uint8

const (
	causeNone cause = iota // nothing yet
	causeLoad              // the last thing done was a page load (navigate, reload)
	causeAct               // the last thing done was an action: a click, a key, back...
)

// any says whether the procedure has done something.
func (c cause) any() bool { return c != causeNone }

// merge is the state after either of two branches: an action in one of them
// is an action, since a navigation after it may be its consequence.
func (c cause) merge(o cause) cause { return max(c, o) }

// causedNow says whether a leaf event is something the procedure does, given
// what it did before. A click, hover, input, key, submit, reload, back,
// forward or end is always done. A navigation is a load the driver performs
// unless the last thing done was an action: after a click it is that click's
// consequence, and only observed. So a flow can start with a navigation and
// load another view later (navigate, assert, navigate, assert), while
// `click: Link` then `navigate: View` still reads "the link took you there".
func causedNow(k Kind, so cause) bool {
	switch k {
	case KClick, KFocus, KBlur, KHover, KInput, KKey, KSubmit, KReload, KBack, KForward, KEnd:
		return true
	case KNavigate:
		return so != causeAct
	}
	return false
}

// after is the state once an element of kind k has been walked: unchanged
// unless the element is something the procedure does.
func (c cause) after(k Kind) cause {
	switch {
	case !causedNow(k, c):
		return c
	case k == KNavigate || k == KReload:
		return causeLoad
	}
	return causeAct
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
