/**
 * TypeScript mirror of the sightkick IR contract emitted by the Go generator
 * (go/internal/gen/ir.go). This is the firewall: the runtime consumes
 * IR only and never sees a sightmap construct.
 *
 * Keep in sync with the Go structs. (A generated JSON Schema shared by both
 * sides is a planned follow-up; until then these are hand-mirrored.)
 */

export interface Extractor {
  /**
   * `text`, `raw_text`, `attr`, `exists` read an element. `state` reads an
   * element's interactive state (`attr` names it: focused, disabled, checked,
   * selected, expanded) as "true" or "false". On a request/response exchange
   * (procedure steps only): `status` (the HTTP status), `json` (`from`
   * req.body or rsp.body, read at the dotted `path`; the whole body when `path`
   * is empty) and `header` (`from` req.headers or rsp.headers, `path` the
   * header name). `route` and `query` read a URL (procedure steps only): on an
   * `at` step the current location, on a request or response the exchange's
   * URL. `route`: `path` names a parameter of the step's route pattern
   * (`/issue/:issue` at `/issue/WEB-90` gives issue=WEB-90); no value when the
   * path doesn't match the route. `query`: `path` is a query-string key; a key
   * the URL doesn't carry reads as "" (a value).
   */
  kind: "text" | "raw_text" | "attr" | "exists" | "state" | "status" | "json" | "header" | "route" | "query";
  /** The attribute name for `attr`, the state for `state`. */
  attr?: string;
  /** Scopes the read to a descendant matching this CSS selector. */
  within?: string;
  from?: string;
  path?: string;
  /** A regular expression over the extracted value: its first capture group (or the whole match) is the value; no match is no value. */
  pattern?: string;
}

export interface Field {
  property?: string;
  extractor: Extractor;
}

/** One property constraint on a path part (compiled from a compquery predicate). */
export interface Pred {
  property?: string;
  extractor: Extractor;
  op: "=" | "^=" | "*=";
  value: string;
  ci?: boolean;
}

/** One component in a descendant chain: elements matching a locator for which every pred holds. */
export interface PathPart {
  locators: string[];
  preds?: Pred[];
}

/**
 * A compiled compquery: a descendant chain (`parts`) whose LAST part is the
 * target, plus an optional 0-based occurrence `index` selecting among matches
 * (compquery `#N`). Every DOM-addressing site in the IR (steps, returns, guards)
 * speaks this one shape — there is no flat locators/where form.
 */
export interface Query {
  parts: PathPart[];
  index?: number;
}

export interface Step {
  op: "navigate" | "goto" | "fill" | "click" | "waitFor" | "keypress";
  /**
   * For navigate: the destination view. For waitFor: an alternative to `query`
   * — waits for the current route to match `route` instead of a DOM element,
   * for a tool whose last act navigates away (a route match alone is not proof
   * the destination has rendered; pair with a `query`-form waitFor on the next
   * tool's own content when that matters).
   */
  view?: string;
  route?: string;
  /** Target URL for a goto step (a full-page navigation), with {{param}} interpolation. */
  url?: string;
  /** The target, addressed by a compquery. Absent for navigate and goto. */
  query?: Query;
  value?: string;
  /** keypress's key, e.g. "Enter" — targets document.activeElement, no query of its own. */
  key?: string;
  /**
   * Optional skip guard: the runtime skips the step when `when` interpolates to
   * empty. Steps also auto-skip when any {{param}} they interpolate is absent
   * from args (an omitted optional param), so `when` is only needed to gate on a
   * param the step doesn't otherwise reference.
   */
  when?: string;
  timeoutMs?: number;
  /**
   * Semantic label in corpus vocabulary, set by the generator: the source
   * compquery for a query step (e.g. `FormField[label*="First" i] FieldInput`),
   * the destination view name for navigate/goto/waitFor-view, the key for
   * keypress. Provenance/label only — the runtime shows it in fragments and
   * status/error projections but still selects via `query`/`route`/`url`. Absent
   * on IRs generated before this field; renderers fall back to the raw locator.
   */
  target?: string;
}

/**
 * A tool's result, computed after the steps run. `value` reads one property
 * (query -> first match, extractor); `list` maps the query over every match,
 * emitting one `fields`-shaped object per row. The single result mechanism.
 */
export interface Return {
  description?: string;
  kind: "value" | "list";
  query?: Query;
  extractor?: Extractor;
  fields?: Record<string, Field>;
}

export interface SchemaProp {
  type: string;
  description?: string;
  enum?: string[];
}

export interface InputSchema {
  type: "object";
  properties: Record<string, SchemaProp>;
  required?: string[];
}

export interface EnsureView {
  view: string;
  route: string;
}

/**
 * A guidance breadcrumb attached to a tool's result: "after this, consider
 * <tool>". Compiled from the journey graph. `when: "now"` means it's callable on
 * the current view; `"after_navigation"` means it becomes available once this
 * tool navigates (see `view`).
 */
export interface Suggestion {
  tool: string;
  reason?: string;
  when: "now" | "after_navigation";
  view?: string;
}

/**
 * A per-tool idempotency guard. The runtime SKIPS the tool's steps when the
 * guard holds: `present` holds when an element matches (effect already applied),
 * `absent` when none do.
 */
export interface Guard {
  kind: "present" | "absent";
  query: Query;
}

export interface Tool {
  name: string;
  description?: string;
  mode: "live" | "api";
  inputSchema: InputSchema;
  ensureView?: EnsureView;
  guard?: Guard;
  steps: Step[];
  returns?: Return;
  guidance?: Suggestion[];
  /**
   * Gates registration of a signal-derived tool: registered while the current
   * path matches `route` (the view its `offered:` precondition is at). Absent:
   * offered on every page.
   */
  offered?: EnsureView;
  /** A signal-derived tool's body: when set, the runtime runs it instead of `steps`. */
  procedure?: Procedure;
}

// ---------------------------------------------------------------------------
// Signal-derived tools
//
// A procedure is a signal inverted for the environment that offers the tool,
// flattened into a list of steps over named variables. A variable is
// "<frame>.<capture>": frame 0 is the exported signal, and each `signal:` call
// it makes gets a frame of its own. The caller's arguments bind their variables
// before the first step; every other variable is bound by the run: a state's
// predicate with `var` set binds it from the first match (or, when it is
// already bound, only matches that value), and so does a request's.

/** Names one variable for the caller. `role` is "param", "read" or "result". */
export interface ProcVar {
  name: string;
  var: string;
  role: "param" | "read" | "result";
  required?: boolean;
}

/** What a signal-derived tool runs. */
export interface Procedure {
  signal: string;
  /** Map the tool's arguments onto variables. Role is "param" or "read" (a read the caller may pin). */
  params: ProcVar[];
  /** The values the result reports, by name: every argument (as supplied or as the page chose it) and every result. */
  returns: ProcVar[];
  steps: PStep[];
  /**
   * What the page must show before the tool starts: a named precondition's
   * states, judged at once. When one doesn't hold the call does nothing and
   * says which, by the precondition's name.
   */
  requires?: { name: string; steps: PStep[] };
  /**
   * The tool's end state, over its arguments: when every one of these states
   * holds before the call, it does nothing and reports `already`.
   */
  already?: PStep[];
}

/**
 * One step of a procedure. `op` discriminates:
 *
 * - act: a caused event. `kind` is click, hover, focus, blur, input (`value`, a
 *   template, typed into `query`), key (`key`, e.g. "ControlOrMeta+Enter",
 *   pressed in `in` or else the focused element) or submit.
 * - state: wait until `query` has a match whose predicates hold (`negate`:
 *   until it has none), then bind the first match's variables. `holdMs` keeps
 *   it holding that long; `afterMs`: not sooner than that.
 * - at: wait until the path matches `route` (the view `view`) and `preds`
 *   (over route and query extractors) hold, then bind.
 * - observe: `kind` response or request waits for a network exchange with
 *   `request` (method and route) that began after the last act, whose `preds`
 *   hold, and binds its variables; appear and vanish wait for `query` to match
 *   or stop matching; navigate waits for `route` and `preds` like `at`.
 * - enter: a `signal:` call begins. Each bind sets `to` from `from` (a
 *   variable, when it is bound) or from `value` (a template).
 * - list: read `extractor` off every match of `query` (document order, absent
 *   values skipped) and bind the list to `var`. The query's preds filter but
 *   never bind. Without `where` it reads once and always holds (an empty list
 *   is a value); with `where` it polls until `where` holds over the list.
 * - span: record "now" under the id `span`; always passes.
 * - without: `kind` request or response, with `request`, `preds`, `where` and
 *   `fields` as in observe: fails if any matching exchange began after span
 *   `span`'s mark (for response, and completed), judged when the step runs.
 * - leave: it ends. Each bind unifies `to` with `from`: `from` unbound is
 *   skipped, `to` unbound takes `from`'s value, and two different values fail.
 *
 * `withinMs` bounds every wait (0: the default, 5000). `label` is the step in
 * the corpus's words, with variables as `$name`, for traces and errors.
 */
export interface PStep {
  op: "act" | "state" | "at" | "observe" | "enter" | "leave" | "list" | "span" | "without";
  kind?: string;
  label?: string;
  query?: PQuery;
  in?: PQuery;
  value?: string;
  key?: string;
  negate?: boolean;
  withinMs?: number;
  holdMs?: number;
  afterMs?: number;
  view?: string;
  route?: string;
  request?: PRequest;
  preds?: PPred[];
  binds?: PBind[];
  /**
   * A condition over the step's variables, judged per candidate after that
   * candidate's binds (see PExpr): on state, appear/vanish and observe, the
   * step holds for the first candidate whose predicates and `where` hold
   * together; on `at`, after the route and preds match.
   */
  where?: PExpr;
  /** list: the extractor read off every match of `query`. */
  extractor?: Extractor;
  /** list: the variable bound to the resulting list. */
  var?: string;
  /** span: the id to record "now" under. without: the span whose mark it measures from. */
  span?: string;
  /** Observe request/response: named extractors over the matched exchange, which a bare word in `where` reads. */
  fields?: Record<string, Extractor>;
}

/**
 * A `where:` expression tree. `var`: `text` is a variable ("0.next"). `word`: a
 * bare name: a key of the step's `fields` reads that field of the matched
 * exchange, any other is the literal string `text`. `bin`: `text` is and, or,
 * ==, !=, <, <=, >, >=, + or -. `call`: `text` is the function, over `args`.
 * Evaluated as the Go driver does (go/internal/signals/expr_eval.go).
 */
export interface PExpr {
  kind: "str" | "num" | "var" | "word" | "call" | "list" | "bin" | "not";
  text?: string;
  num?: number;
  args?: PExpr[];
}

/** A Query whose predicates may bind variables. */
export interface PQuery {
  parts: PPart[];
  index?: number;
}

/** A PathPart with binding predicates. */
export interface PPart {
  /** The component's corpus name, for messages only. */
  name?: string;
  locators: string[];
  preds?: PPred[];
}

/**
 * Extracts a value and compares it. `op` is =, !=, ^=, *=, <, <=, > or >= (the
 * orderings compare numbers). `value` is a template (`{{0.id}}` reads a
 * variable). When `var` is set the value is that variable alone: with op "=",
 * an unbound `var` is bound from the match instead of compared. A value the
 * element doesn't carry fails every comparison.
 */
export interface PPred {
  property?: string;
  extractor: Extractor;
  op: "=" | "!=" | "^=" | "*=" | "<" | "<=" | ">" | ">=";
  value?: string;
  var?: string;
  ci?: boolean;
}

/** A corpus request: what a network exchange must be to match. */
export interface PRequest {
  name: string;
  method?: string;
  route: string;
}

/** One variable set on entering, or unified on leaving, a call. */
export interface PBind {
  to: string;
  from?: string;
  value?: string;
}

export interface ViewRef {
  name: string;
  route: string;
}

export interface IR {
  version: number;
  name: string;
  views: ViewRef[];
  tools: Tool[];
  // The journey graph deliberately stays out of the IR. Per-tool `guidance`
  // (Suggestion[] above) is its run-time projection — what a one-tool-at-a-time
  // consumer needs to decide what to try next; the whole-graph view (journey
  // names, descriptions, ordered steps) belongs to the plan-time reader
  // (`sightkick outline`/`explain`), which reads the manifest directly rather
  // than the IR. It also isn't free to add: stored plans hash `sightkick
  // build`'s stdout (scripts/run-plan.mjs), so a new IR field stales every
  // frozen plan.
}
