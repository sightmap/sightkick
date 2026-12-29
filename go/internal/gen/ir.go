// Package gen compiles a .sightkick/ tool layer against a sightmap corpus
// into sightkick's self-contained IR. Corpus reading, $ref expansion, hierarchy
// flattening, and route matching are delegated to the sightmap reference library
// (github.com/sightmap/sightmap/go/sightmap); this package owns only the tool
// vocabulary and the IR contract.
package gen

// The IR is a self-contained JSON artifact with every corpus reference resolved
// to concrete CSS locators. It is the stable interface the runtime consumes —
// whether directly installed or host-injected — and it never exposes sightmap
// constructs. Field order and json tags define the wire format; keep them in
// sync with the JSON Schema published alongside.

// Extractor describes how to pull a value off a matched element. It is the
// compiled form of a sightmap property `extract:` string (SEP-0010 grammar).
type Extractor struct {
	// Kind is one of: text, raw_text, attr, exists, state (an element's
	// interactive state: Attr names it, e.g. focused, disabled, checked,
	// selected, expanded; the value is "true" or "false"), and, on a request
	// or response: status (the HTTP status), json (From req.body or rsp.body,
	// at the dotted Path; the whole body when Path is empty) and header (From
	// req.headers or rsp.headers, Path the header name). route and query read a
	// URL (procedure steps): on an `at` step the current location, on a request
	// or response the exchange's URL. route: Path names a parameter of the route
	// pattern (`/issue/:issue` at `/issue/WEB-90` gives issue=WEB-90), and there
	// is no value when the path doesn't match. query: Path is a query-string key;
	// a key the URL doesn't carry reads as "" (a value).
	Kind string `json:"kind"`
	// Attr is the attribute name when Kind == "attr", the state when "state".
	Attr string `json:"attr,omitempty"`
	// Within scopes the read to a descendant matching this CSS selector
	// (for a bare-selector extract, or for exists:).
	Within string `json:"within,omitempty"`
	From   string `json:"from,omitempty"`
	Path   string `json:"path,omitempty"`
	// Pattern is a regular expression applied to the extracted value; its first
	// capture group (or the whole match) is the value, and no match is no value.
	Pattern string `json:"pattern,omitempty"`
}

// Pred is one property constraint on a path part: extract a declared property and
// compare it to a (possibly templated) value. Op is "=", "^=", or "*="; CI makes
// the comparison case-insensitive. Compiled from a compquery predicate.
type Pred struct {
	Property  string    `json:"property,omitempty"`
	Extractor Extractor `json:"extractor"`
	Op        string    `json:"op"`
	Value     string    `json:"value"`
	CI        bool      `json:"ci,omitempty"`
}

// PathPart matches a single component in a descendant chain: elements matching
// any of Locators for which every Pred holds.
type PathPart struct {
	Locators []string `json:"locators"`
	Preds    []Pred   `json:"preds,omitempty"`
}

// A Query is a compiled compquery: an ordered descendant chain (Parts) whose LAST
// part is the target, plus an optional 0-based occurrence Index (compquery `#N`)
// selecting among the matches. The runtime resolves it by DOM containment (each
// part scoped within the previous part's matches), so it addresses "the
// OptionButton labelled X within the OptionGroup named Y" without any sightmap
// constructs. It is the single DOM-addressing form: steps, returns, and guards
// all carry a Query (there is deliberately no flat locators/where shorthand).
type Query struct {
	Parts []PathPart `json:"parts"`
	// Index is the 0-based occurrence to select; nil selects the whole match set
	// (single-target ops take the first, collect consumes all).
	Index *int `json:"index,omitempty"`
}

// Field is one output column of a list return (one extracted property per row).
type Field struct {
	Property  string    `json:"property,omitempty"`
	Extractor Extractor `json:"extractor"`
}

// Step is one imperative action in a tool. Op discriminates the shape; unused
// fields are omitted. Ops: navigate, goto, fill, click, waitFor, keypress.
// fill/click always carry a Query; goto carries a URL template instead.
// waitFor carries EITHER a Query (wait for a DOM match — the common case) OR a
// View+Route (wait for the route alone, for a tool whose last act navigates
// away and has no view-scoped content of its own to wait on). A route match is
// not proof the destination has hydrated — see docs/spec's hydration note —
// so prefer the Query form whenever a real target component exists to wait on;
// the View form exists for the navigating tool itself, not as a general
// substitute. keypress carries a Key and no Query — it targets whatever a
// preceding fill/click left focused, matching the CLI's own keypress command.
// Reads are not steps — a tool's result is declared by Returns.
type Step struct {
	Op    string `json:"op"`
	View  string `json:"view,omitempty"`
	Route string `json:"route,omitempty"`
	URL   string `json:"url,omitempty"`
	Query *Query `json:"query,omitempty"`
	Value string `json:"value,omitempty"`
	Key   string `json:"key,omitempty"`
	// Target is the step's semantic label in CORPUS vocabulary: the source
	// compquery for a query step (e.g. `FormField[label*="First" i] FieldInput`),
	// the destination view name for navigate/goto/waitFor-view, the key for
	// keypress. It is provenance/label only — an opaque handle the runtime shows in
	// fragments and error/status projections so an agent composes in component/view
	// names instead of raw locators/URLs. The runtime never RESOLVES it (it selects
	// via Query/Route/URL as before), so the IR firewall holds: this is the same
	// category as a tool name, not a sightmap construct the runtime interprets.
	Target string `json:"target,omitempty"`
	// When is an optional skip guard: the runtime skips the step when When
	// interpolates to empty (an omitted param). Steps also auto-skip when any
	// {{param}} they interpolate is absent from args, so When is only needed to
	// gate on a param the step doesn't otherwise reference.
	When      string `json:"when,omitempty"`
	TimeoutMs int    `json:"timeoutMs,omitempty"`
}

// Return describes a tool's result, computed after the steps run. Kind "value"
// reads one property (Query -> first match, Extractor); kind "list" maps Query
// over every match, emitting one Fields-shaped object per row. This is the
// single result mechanism (there is no collect step).
type Return struct {
	Description string           `json:"description,omitempty"`
	Kind        string           `json:"kind"` // value | list
	Query       *Query           `json:"query,omitempty"`
	Extractor   *Extractor       `json:"extractor,omitempty"`
	Fields      map[string]Field `json:"fields,omitempty"`
}

// SchemaProp is one MCP-style JSON Schema property.
type SchemaProp struct {
	Type        string   `json:"type"`
	Description string   `json:"description,omitempty"`
	Enum        []string `json:"enum,omitempty"`
}

// InputSchema is the MCP tool input schema (minimal subset).
type InputSchema struct {
	Type       string                `json:"type"` // always "object"
	Properties map[string]SchemaProp `json:"properties"`
	Required   []string              `json:"required,omitempty"`
}

// EnsureView is a tool's idempotent self-positioning precondition.
type EnsureView struct {
	View  string `json:"view"`
	Route string `json:"route"`
}

// Suggestion is one guidance breadcrumb attached to a tool's result: "after this,
// consider <tool>". Compiled from the journey graph.
type Suggestion struct {
	Tool   string `json:"tool"`
	Reason string `json:"reason,omitempty"`
	// "now" = callable on the current view; "after_navigation" = becomes available
	// once this tool navigates (see View).
	When string `json:"when"`
	View string `json:"view,omitempty"`
}

// Guard is a per-tool idempotency check. The runtime SKIPS the tool's steps when
// the guard holds: kind "present" holds when an element matches (the effect is
// already applied), kind "absent" when none do.
type Guard struct {
	Kind  string `json:"kind"` // present | absent
	Query *Query `json:"query"`
}

// Tool is one compiled, callable action.
type Tool struct {
	Name        string       `json:"name"`
	Description string       `json:"description,omitempty"`
	Mode        string       `json:"mode"` // live | api
	InputSchema InputSchema  `json:"inputSchema"`
	EnsureView  *EnsureView  `json:"ensureView,omitempty"`
	Guard       *Guard       `json:"guard,omitempty"`
	Steps       []Step       `json:"steps"`
	Returns     *Return      `json:"returns,omitempty"`
	Guidance    []Suggestion `json:"guidance,omitempty"`
	// Offered gates registration on a signal-derived tool: registered while the
	// current path matches Route (the view its `offered:` precondition is at).
	// Absent: offered on every page.
	Offered *EnsureView `json:"offered,omitempty"`
	// Procedure is a signal-derived tool's body (a `tools:` entry with
	// `signal:`): when set, the runtime runs it instead of Steps.
	Procedure *Procedure `json:"procedure,omitempty"`
}

// ---------------------------------------------------------------------------
// Signal-derived tools
//
// A procedure is a signal inverted for the environment that offers the tool,
// flattened into a list of steps over named variables. A variable is
// "<frame>.<capture>": frame 0 is the exported signal, and each `signal:` call
// it makes gets a frame of its own. The caller's arguments bind their variables
// before the first step; every other variable is bound by the run: a state's
// predicate with Var set binds it from the first match (or, when it is already
// bound, only matches that value), and so does a request's.

// Procedure is what a signal-derived tool runs.
type Procedure struct {
	Signal string `json:"signal"`
	// Params map the tool's arguments onto variables. Role is "param" (the
	// signal's parameter) or "read" (a read the caller may pin).
	Params []ProcVar `json:"params"`
	// Returns are the values the result reports, by name: every argument (as
	// supplied or as the page chose it) and every result the signal yields.
	// Role is "param", "read" or "result".
	Returns []ProcVar `json:"returns"`
	Steps   []PStep   `json:"steps"`
	// Requires is what the page must show before the tool starts: a named
	// precondition's states, judged at once. When one doesn't hold, the call
	// does nothing and says which, by the precondition's name.
	Requires *Requires `json:"requires,omitempty"`
	// Already is the tool's end state over its arguments: when every one of
	// these states holds before the call, it does nothing and says so.
	Already []PStep `json:"already,omitempty"`
}

// Requires names a precondition and the states it holds.
type Requires struct {
	Name  string  `json:"name"`
	Steps []PStep `json:"steps"`
}

// ProcVar names one variable for the caller.
type ProcVar struct {
	Name     string `json:"name"`
	Var      string `json:"var"`
	Role     string `json:"role"`
	Required bool   `json:"required,omitempty"`
}

// PStep is one step of a procedure. Op discriminates:
//
//   - act: a caused event. Kind is click, hover, focus, blur, input (Value, a
//     template, typed into Query), key (Key, e.g. "ControlOrMeta+Enter",
//     pressed in In or else the focused element) or submit.
//   - state: wait until Query has a match whose predicates hold (Negate: until
//     it has none), then bind the first match's variables. Hold keeps it
//     holding for HoldMs; After: not sooner than AfterMs.
//   - at: wait until the path matches Route (the view View).
//   - observe: Kind response or request waits for a network exchange with
//     Request (method and route) that began after the last act, whose Preds
//     hold, and binds its variables; appear and vanish wait for Query to
//     match or stop matching; navigate waits for Route like at.
//   - list: read Extractor off every match of Query (document order, absent
//     values skipped) and bind the list to Var. The query's preds filter but
//     never bind. Without Where it reads once and always holds (an empty list
//     is a value); with Where it polls until Where holds over the list.
//   - span: record "now" under the id Span; always passes.
//   - without: Kind request or response, with Request, Preds, Where and Fields
//     as in observe: fails if any matching exchange began after span Span's
//     mark (for response, and completed), judged when the step runs.
//   - enter: a `signal:` call begins. Each bind sets To from From (a variable,
//     when it is bound) or from Value (a template).
//   - leave: it ends. Each bind unifies To with From: From unbound is skipped,
//     To unbound takes From's value, and two different values fail.
//
// WithinMs bounds every wait (0: the default, 5000). Label is the step in the
// corpus's words, with variables as `$name`, for traces and errors.
type PStep struct {
	Op       string    `json:"op"`
	Kind     string    `json:"kind,omitempty"`
	Label    string    `json:"label,omitempty"`
	Query    *PQuery   `json:"query,omitempty"`
	In       *PQuery   `json:"in,omitempty"`
	Value    string    `json:"value,omitempty"`
	Key      string    `json:"key,omitempty"`
	Negate   bool      `json:"negate,omitempty"`
	WithinMs int       `json:"withinMs,omitempty"`
	HoldMs   int       `json:"holdMs,omitempty"`
	AfterMs  int       `json:"afterMs,omitempty"`
	View     string    `json:"view,omitempty"`
	Route    string    `json:"route,omitempty"`
	Request  *PRequest `json:"request,omitempty"`
	Preds    []PPred   `json:"preds,omitempty"`
	Binds    []PBind   `json:"binds,omitempty"`
	// Where is a condition over the step's variables, judged per candidate after
	// that candidate's binds: on state, appear/vanish and observe the step holds
	// for the first candidate whose Preds and Where hold together; on at, after
	// the route and preds match.
	Where *PExpr `json:"where,omitempty"`
	// Fields name extractors over the matched exchange (observe request/response,
	// without), which a bare word in Where reads.
	Fields map[string]Extractor `json:"fields,omitempty"`
	// Extractor and Var are a list step's read and the variable it binds.
	Extractor *Extractor `json:"extractor,omitempty"`
	Var       string     `json:"var,omitempty"`
	// Span names a span: recorded by a span step, measured from by a without step.
	Span string `json:"span,omitempty"`
}

// PExpr is a `where:` expression tree. Kind is str, num, var (Text is a variable
// such as "0.next"), word (a bare name: a key of the step's Fields reads that
// field of the matched exchange, any other is the literal Text), call (Text is
// the function, over Args), list, bin (Text is and, or, ==, !=, <, <=, >, >=, +
// or -) or not. It is evaluated as go/internal/signals/expr_eval.go does.
type PExpr struct {
	Kind string   `json:"kind"`
	Text string   `json:"text,omitempty"`
	Num  float64  `json:"num,omitempty"`
	Args []*PExpr `json:"args,omitempty"`
}

// PQuery is Query with predicates that may bind variables.
type PQuery struct {
	Parts []PPart `json:"parts"`
	Index *int    `json:"index,omitempty"`
}

// PPart is PathPart with binding predicates.
type PPart struct {
	// Name is the component's corpus name, for messages only.
	Name     string   `json:"name,omitempty"`
	Locators []string `json:"locators"`
	Preds    []PPred  `json:"preds,omitempty"`
}

// PPred extracts a value and compares it. Op is =, !=, ^=, *=, <, <=, > or >=
// (the orderings compare numbers). Value is a template (`{{0.id}}` reads a
// variable). When Var is set the value is that variable alone: with Op "=", an
// unbound Var is bound from the match instead of compared. A value the
// element doesn't carry fails every comparison.
type PPred struct {
	Property  string    `json:"property,omitempty"`
	Extractor Extractor `json:"extractor"`
	Op        string    `json:"op"`
	Value     string    `json:"value,omitempty"`
	Var       string    `json:"var,omitempty"`
	CI        bool      `json:"ci,omitempty"`
}

// PRequest is a corpus request: what a network exchange must be to match.
type PRequest struct {
	Name   string `json:"name"`
	Method string `json:"method,omitempty"`
	Route  string `json:"route"`
}

// PBind is one variable set on entering or unified on leaving a call.
type PBind struct {
	To    string `json:"to"`
	From  string `json:"from,omitempty"`
	Value string `json:"value,omitempty"`
}

// ViewRef is the minimal corpus projection the runtime needs for positioning.
type ViewRef struct {
	Name  string `json:"name"`
	Route string `json:"route"`
}

// IR is the whole compiled artifact.
type IR struct {
	Version int       `json:"version"`
	Name    string    `json:"name"`
	Views   []ViewRef `json:"views"`
	Tools   []Tool    `json:"tools"`
	// The journey graph deliberately stays out of the IR. Per-tool Guidance
	// (Tool.Guidance above) is its run-time projection — what a one-tool-at-a-time
	// consumer needs to decide what to try next; the whole-graph view (journey
	// names, descriptions, ordered steps) belongs to the plan-time reader
	// (sightkick outline/explain, see outline.go), which reads the Manifest
	// directly rather than the IR. It also isn't free to add: stored plans hash
	// `sightkick build`'s stdout (scripts/run-plan.mjs), so a new IR field
	// stales every frozen plan.
}
