/**
 * The interpreter for signal-derived tools: a `Tool.procedure` is a list of
 * steps over named variables (see ir.ts). It acts on the page the way a user
 * does, waits for what the signal says follows, and reports an outcome an agent
 * can act on: done, not_done (nothing was changed) or unknown (a write started,
 * so it may have been saved).
 */
import type { Extractor, PBind, PPart, PPred, PQuery, PStep, PRequest, Tool } from "./ir.js";
import { applyPattern, clickElement, deepQueryAll, extract, interpolate, typeInto } from "./dom.js";
import { isActionable, routeMatches } from "./executor.js";
import { exchanges, networkMark, type Exchange } from "./network.js";
import { evalWhere, exprRefs, renderExpr, type ExprEnv } from "./expr.js";

/** A variable's value: a string, or a list of strings. */
type Value = string | string[];
type Vars = Record<string, Value>;

/** A value as the page-facing text: a list joins with ", " (as a `{{var}}` template does). */
const show = (v: Value): string => (Array.isArray(v) ? v.join(", ") : v);
const sameValue = (a: Value, b: Value): boolean =>
  Array.isArray(a) || Array.isArray(b)
    ? Array.isArray(a) && Array.isArray(b) && a.length === b.length && a.every((x, i) => x === b[i])
    : a === b;

export interface ProcedureResult {
  outcome: "done" | "not_done" | "unknown";
  tool: string;
  /** Every `returns` entry whose variable is bound, by name (a list variable reports as an array). */
  values: Record<string, string | string[]>;
  page: { path: string };
  /** The step that failed: its label, what it wanted (variables substituted) and what the page showed. */
  failed?: { step: string; want: string; saw: string };
  message?: string;
  /** Tools registered after the call that weren't before, and vice versa. Present only when something changed. */
  tools?: { added: string[]; removed: string[] };
  /** True when the call found its end state already holding and did nothing. */
  already?: boolean;
  /** What the runtime did to leave the page as it found it after a failure. */
  tidied?: string;
}

export interface ProcedureOptions {
  signal?: AbortSignal;
  /** Poll interval for waits, ms. */
  pollMs?: number;
  /** How long to wait after the last step before comparing the tool sets, ms. */
  settleMs?: number;
  /** The names of the tools registered right now. */
  tools?: () => Promise<string[]> | string[];
  /** One line per step. */
  log?: (line: string) => void;
}

const DEFAULT_WITHIN_MS = 5000;
const WRITE_METHODS = new Set(["POST", "PUT", "PATCH", "DELETE"]);
const MAX_LISTED = 8;

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

/** A step that did not pass: what it wanted and what the page showed. */
class StepFailure extends Error {
  constructor(
    readonly want: string | undefined,
    readonly saw: string,
  ) {
    super(saw);
  }
}

// ---------------------------------------------------------------------------
// Predicates

function numeric(s: string): number {
  return s.trim() === "" ? NaN : Number(s);
}

function compare(have: string, want: string, op: string, ci: boolean | undefined): boolean {
  switch (op) {
    case "<":
    case "<=":
    case ">":
    case ">=": {
      const a = numeric(have);
      const b = numeric(want);
      if (Number.isNaN(a) || Number.isNaN(b)) return false;
      return op === "<" ? a < b : op === "<=" ? a <= b : op === ">" ? a > b : a >= b;
    }
  }
  if (ci) {
    have = have.toLowerCase();
    want = want.toLowerCase();
  }
  switch (op) {
    case "=":
      return have === want;
    case "!=":
      return have !== want;
    case "^=":
      return have.startsWith(want);
    case "*=":
      return have.includes(want);
    default:
      return false;
  }
}

/**
 * Judge one extracted value against a predicate. Returns the variables after
 * the predicate (a new object when it bound one), or null when it fails. An
 * absent value (undefined) fails every op. With `var` and op "=", an unbound
 * variable is bound from the value instead of compared, unless the value is
 * empty (no candidate); an unbound variable with any other op fails.
 */
function judge(raw: string | undefined, pred: PPred, vars: Vars, canBind = true): Vars | null {
  if (raw === undefined) return null;
  let want: string;
  if (pred.var) {
    const bound = vars[pred.var];
    if (bound === undefined) {
      return canBind && pred.op === "=" && raw !== "" ? { ...vars, [pred.var]: raw } : null;
    }
    want = show(bound);
  } else {
    want = interpolate(pred.value ?? "", vars);
  }
  return compare(raw, want, pred.op, pred.ci) ? vars : null;
}

function judgeAll(preds: PPred[] | undefined, read: (p: PPred) => string | undefined, vars: Vars, canBind = true): Vars | null {
  let v: Vars | null = vars;
  for (const p of preds ?? []) {
    v = judge(read(p), p, v, canBind);
    if (!v) return null;
  }
  return v;
}

// ---------------------------------------------------------------------------
// Queries

/** An element's extracted value; empty is not carried (absent). */
function domValue(el: Element, e: Extractor): string | undefined {
  const v = extract(el, e);
  return v === "" ? undefined : v;
}

interface Match {
  el: Element;
  vars: Vars;
}

function docOrder(a: Element, b: Element): number {
  const p = a.compareDocumentPosition(b);
  return p & 4 ? -1 : p & 2 ? 1 : 0;
}

/** The elements under `scope` matching any of the part's locators, in document order, ignoring predicates. */
function candidates(part: PPart, scope: ParentNode): Element[] {
  const seen = new Set<Element>();
  const out: Element[] = [];
  for (const loc of part.locators) {
    for (const el of deepQueryAll(loc, scope)) {
      if (!seen.has(el)) {
        seen.add(el);
        out.push(el);
      }
    }
  }
  if (part.locators.length > 1) out.sort(docOrder);
  return out;
}

/**
 * Resolve a query outside in: each part's candidates are searched within the
 * previous part's, carrying the variables its predicates bound. A candidate
 * whose subtree has no match contributes nothing. Matches are distinct
 * elements (the first binding wins), in search order. `accept` judges the
 * last part's candidates after their binds (a `where`).
 */
function findMatches(q: PQuery, vars: Vars, opts: { accept?: (v: Vars) => boolean; canBind?: boolean } = {}): Match[] {
  const out: Match[] = [];
  const seen = new Set<Element>();
  const parts = q.parts ?? [];
  const walk = (i: number, scope: ParentNode, v: Vars) => {
    const part = parts[i]!;
    const last = i === parts.length - 1;
    for (const el of candidates(part, scope)) {
      const nv = judgeAll(part.preds, (p) => domValue(el, p.extractor), v, opts.canBind);
      if (!nv) continue;
      if (!last) walk(i + 1, el, nv);
      else if (!seen.has(el) && (!opts.accept || opts.accept(nv))) {
        seen.add(el);
        out.push({ el, vars: nv });
      }
    }
  };
  if (parts.length) walk(0, document, vars);
  if (q.index == null) return out;
  const nth = out[q.index];
  return nth ? [nth] : [];
}

// ---------------------------------------------------------------------------
// Network exchanges

function jsonValue(body: string | undefined, path: string | undefined): string | undefined {
  if (body === undefined) return undefined;
  if (!path) return body;
  let cur: unknown;
  try {
    cur = JSON.parse(body);
  } catch {
    return undefined;
  }
  for (const seg of path.split(".")) {
    if (Array.isArray(cur) && /^\d+$/.test(seg)) cur = cur[Number(seg)];
    else if (cur !== null && typeof cur === "object" && Object.prototype.hasOwnProperty.call(cur, seg)) {
      cur = (cur as Record<string, unknown>)[seg];
    } else return undefined;
  }
  if (cur === undefined || cur === null) return undefined;
  if (typeof cur === "string") return cur;
  if (typeof cur === "number" || typeof cur === "boolean") return String(cur);
  return JSON.stringify(cur);
}

function exchangeValue(ex: Exchange, e: Extractor, route: string): string | undefined {
  let v: string | undefined;
  switch (e.kind) {
    case "route":
    case "query": {
      let search = "";
      try {
        search = new URL(ex.url).search;
      } catch {
        /* no query */
      }
      return urlValue(e, requestPath(route), ex.path, search);
    }
    case "status":
      v = ex.status === undefined ? undefined : String(ex.status);
      break;
    case "json":
      v = jsonValue(e.from === "req.body" ? ex.reqBody : e.from === "rsp.body" ? ex.rspBody : undefined, e.path);
      break;
    case "header": {
      const headers = e.from === "req.headers" ? ex.reqHeaders : e.from === "rsp.headers" ? ex.rspHeaders : undefined;
      v = headers?.[(e.path ?? "").toLowerCase()];
      break;
    }
    default:
      v = undefined;
  }
  return v === undefined || !e.pattern ? v : applyPattern(v, e.pattern);
}

/**
 * Match a path against a route pattern (`/issue/:issue`, `*`, `**`) and return
 * the named parameters, or undefined when it doesn't match. The same glob rules
 * as routeMatches.
 */
function routeParams(pattern: string, path: string): Record<string, string> | undefined {
  const norm = (p: string) => {
    const bare = p.split("#")[0]!.split("?")[0]!;
    const trimmed = bare.length > 1 && bare.endsWith("/") ? bare.slice(0, -1) : bare;
    return trimmed || "/";
  };
  const pat = norm(pattern);
  const pth = norm(path);
  if (pat === "/") return pth === "/" ? {} : undefined;
  const names: (string | undefined)[] = [];
  const rx =
    "^" +
    pat
      .split("/")
      .filter((s) => s.length > 0)
      .map((seg) => {
        if (seg === "**") {
          return "(?:/.+)?"; // no capture group, so no name
        }
        if (seg === "*") {
          names.push(undefined);
          return "/([^/]+)";
        }
        if (seg.startsWith(":")) {
          names.push(seg.slice(1));
          return "/([^/]+)";
        }
        return "/" + seg.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
      })
      .join("") +
    "$";
  const m = new RegExp(rx).exec(pth);
  if (!m) return undefined;
  const out: Record<string, string> = {};
  names.forEach((n, i) => {
    const v = m[i + 1];
    if (n && v !== undefined) {
      try {
        out[n] = decodeURIComponent(v);
      } catch {
        out[n] = v;
      }
    }
  });
  return out;
}

/** The route and query extractors, over a URL read against a route pattern. */
function urlValue(e: Extractor, route: string, pathname: string, search: string): string | undefined {
  let v: string | undefined;
  if (e.kind === "route") v = routeParams(route, pathname)?.[e.path ?? ""];
  else if (e.kind === "query") v = new URLSearchParams(search).get(e.path ?? "") ?? "";
  else return undefined;
  return v === undefined || !e.pattern ? v : applyPattern(v, e.pattern);
}

function requestPath(route: string): string {
  return route.replace(/^[a-z][a-z0-9+.-]*:\/\/[^/]+/i, "");
}

function requestMatches(req: PRequest, ex: Exchange): boolean {
  if (req.method && req.method.toUpperCase() !== ex.method) return false;
  return routeMatches(requestPath(req.route), ex.path);
}

// ---------------------------------------------------------------------------
// Keys

const MODIFIERS: Record<string, "ctrlKey" | "metaKey" | "shiftKey" | "altKey" | "controlOrMeta"> = {
  control: "ctrlKey",
  ctrl: "ctrlKey",
  meta: "metaKey",
  cmd: "metaKey",
  command: "metaKey",
  shift: "shiftKey",
  alt: "altKey",
  option: "altKey",
  controlormeta: "controlOrMeta",
  ctrlormeta: "controlOrMeta",
};

function isMac(): boolean {
  return typeof navigator !== "undefined" && String(navigator.platform ?? "").includes("Mac");
}

/** Parse "ControlOrMeta+Shift+Enter" into the key and its modifier flags. */
function parseChord(chord: string): { key: string; init: KeyboardEventInit } {
  let mods: string[];
  let key: string;
  if (chord.length > 1 && chord.endsWith("++")) {
    key = "+";
    mods = chord.slice(0, -2).split("+");
  } else {
    const i = chord.lastIndexOf("+");
    key = i > 0 ? chord.slice(i + 1) : chord;
    mods = i > 0 ? chord.slice(0, i).split("+") : [];
  }
  const init: KeyboardEventInit = { key, bubbles: true, cancelable: true };
  for (const m of mods.filter(Boolean)) {
    const flag = MODIFIERS[m.toLowerCase()];
    if (!flag) throw new StepFailure(undefined, `unknown key modifier "${m}" in "${chord}"`);
    init[flag === "controlOrMeta" ? (isMac() ? "metaKey" : "ctrlKey") : flag] = true;
  }
  return { key, init };
}

// ---------------------------------------------------------------------------
// Words for failures

/** The corpus-ish name of a part: the value of a `[attr="Name"]` locator, else the locator. */
function partName(part: PPart): string {
  if (part.name) return part.name;
  const loc = part.locators[0] ?? "*";
  const m = /^\[[\w-]+\s*=\s*["']?([^"'\]]+)["']?\]$/.exec(loc);
  return m ? m[1]! : loc;
}

function clip(s: string, n = 40): string {
  return s.length > n ? s.slice(0, n - 1) + "…" : s;
}

/** An element as the page shows it: its part name and the predicate properties it carries. */
function describeElement(el: Element, part: PPart): string {
  const props: string[] = [];
  const seen = new Set<string>();
  for (const p of part.preds ?? []) {
    const key = p.property ?? p.extractor.attr ?? p.extractor.kind;
    if (seen.has(key)) continue;
    seen.add(key);
    const v = extract(el, p.extractor);
    if (v !== "") props.push(`${key}=${clip(v)}`);
  }
  return [partName(part), ...props].join(" ");
}

function listElements(els: Element[], part: PPart): string {
  const shown = els.slice(0, MAX_LISTED).map((el) => describeElement(el, part));
  const more = els.length > MAX_LISTED ? ` (+${els.length - MAX_LISTED} more)` : "";
  return shown.join("; ") + more;
}

/**
 * What the page shows for a query that didn't match: the elements that match
 * the last part's locators (predicates ignored), each with the properties it
 * carries, so an agent can see "Urgent is already checked". With none, it says
 * so and names the deepest ancestor part that did match.
 */
function sawForQuery(q: PQuery, vars: Vars): string {
  const parts = q.parts ?? [];
  const last = parts[parts.length - 1];
  if (!last) return "an empty query";
  const els = candidates(last, document);
  if (els.length) return listElements(els, last);
  let msg = `no ${partName(last)} on the page`;
  if (parts.length > 1) {
    for (let i = parts.length - 2; i >= 0; i--) {
      if (findMatches({ parts: parts.slice(0, i + 1) }, vars).length) {
        return `${msg}; the deepest ancestor that matched is ${partName(parts[i]!)}`;
      }
    }
    msg += `; none of its ancestors matched either (starting at ${partName(parts[0]!)})`;
  }
  return msg;
}

function sawForExchanges(since: number, req: PRequest, matching: Set<number>): string {
  const recent = exchanges().filter((e) => e.seq > since);
  if (!recent.length) return "no requests since the last action";
  const line = (e: Exchange) => {
    const state = e.failed ? "failed" : e.end === undefined ? "pending" : String(e.status);
    const note = matching.has(e.seq) ? " (matches, but its conditions were not met)" : "";
    return `${e.method} ${e.path} ${state}${note}`;
  };
  void req;
  const shown = recent.slice(-MAX_LISTED).map(line).join("; ");
  return recent.length > MAX_LISTED ? `${shown} (last ${MAX_LISTED} of ${recent.length})` : shown;
}

// ---------------------------------------------------------------------------
// `where`

/**
 * A step's `where`, judged per candidate. It remembers the last candidate it
 * rejected, with the bindings it was judged over, so a timeout can say why:
 * `where: $next != $id with next=WEB-3, id=WEB-3`.
 */
class WhereCheck {
  private rejected: string | undefined;
  constructor(private step: PStep) {}

  /** Forget the last poll's rejection. */
  reset(): void {
    this.rejected = undefined;
  }

  accept(vars: Vars, field?: (name: string) => string | undefined): boolean {
    const expr = this.step.where;
    if (!expr) return true;
    const env: ExprEnv = { variable: (n) => vars[n], field };
    let error: string | undefined;
    try {
      if (evalWhere(expr, env)) return true;
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    }
    const refs = exprRefs(expr);
    const withs = [
      ...refs.vars.filter((v) => vars[v] !== undefined).map((v) => `${v.slice(v.indexOf(".") + 1)}=${showList(vars[v]!)}`),
      ...refs.words.filter((w) => field?.(w) !== undefined).map((w) => `${w}=${field!(w)}`),
    ];
    this.rejected = `where: ${renderExpr(expr)}` + (error ? ` (${error})` : "") + (withs.length ? ` with ${withs.join(", ")}` : "");
    return false;
  }

  /** Why the last candidate was rejected, if one was. */
  saw(): string | undefined {
    return this.rejected;
  }
}

/** A value for a trace: a list in brackets. */
const showList = (v: Value): string => (Array.isArray(v) ? `[${v.join(", ")}]` : v);

// ---------------------------------------------------------------------------
// The run

interface Run {
  tool: Tool;
  vars: Vars;
  opts: Required<Pick<ProcedureOptions, "pollMs">> & ProcedureOptions;
  /** Network mark of the most recent act (the tool's start before any). */
  actMark: number;
  /** Network mark just before the first act. */
  firstActMark: number | undefined;
  /** Exchanges an earlier observe step already matched. */
  consumed: Set<number>;
  /** span id -> network mark when it began. */
  spans: Map<string, number>;
}

interface Waited<T> {
  value?: T;
  /** The condition held at least once (relevant to holdMs). */
  everHeld: boolean;
}

/**
 * Poll `probe` (a value means the condition holds) until it has held for
 * `holdMs` and `afterMs` have passed since the start, or the deadline. The
 * deadline bounds when the condition first holds; a hold that has begun runs
 * to its end. `afterMs` delays acceptance: a condition that holds earlier is
 * not counted until then. The deadline is never earlier than `afterMs`.
 */
async function waitFor<T>(
  run: Run,
  step: PStep,
  probe: () => T | undefined,
  { hold = 0, after = 0 } = {},
): Promise<Waited<T>> {
  const poll = run.opts.pollMs;
  const start = Date.now();
  const deadline = start + Math.max(step.withinMs || DEFAULT_WITHIN_MS, after + poll);
  let heldSince = 0;
  let everHeld = false;
  for (;;) {
    if (run.opts.signal?.aborted) throw new StepFailure(undefined, "the call was aborted");
    const now = Date.now();
    const v = now - start >= after ? probe() : undefined;
    if (v !== undefined) {
      everHeld = true;
      heldSince ||= now;
      if (now - heldSince >= hold) return { value: v, everHeld };
    } else {
      heldSince = 0;
    }
    if (!heldSince && now >= deadline) return { everHeld };
    await sleep(heldSince ? Math.max(1, Math.min(poll, hold - (now - heldSince))) : poll);
  }
}

/** Substitute bound variables into a step's label: `{{f.c}}` and `$name`. */
function substitute(label: string, step: PStep, run: Run): string {
  const vars = run.vars;
  const frames = new Set<string>();
  const note = (id: string | undefined) => {
    if (id) frames.add(id.split(".")[0]!);
  };
  const noteTemplate = (t: string | undefined) => {
    for (const m of (t ?? "").matchAll(/\{\{\s*([\w.]+)\s*\}\}/g)) note(m[1]);
  };
  const notePreds = (preds: PPred[] | undefined) => {
    for (const p of preds ?? []) {
      note(p.var);
      noteTemplate(p.value);
    }
  };
  for (const q of [step.query, step.in]) for (const part of q?.parts ?? []) notePreds(part.preds);
  notePreds(step.preds);
  note(step.var);
  noteTemplate(step.value);
  for (const b of step.binds ?? []) {
    note(b.to);
    note(b.from);
  }
  const byName = (name: string): string | undefined => {
    const get = (k: string) => (vars[k] === undefined ? undefined : show(vars[k]!));
    for (const f of frames) if (get(`${f}.${name}`) !== undefined) return get(`${f}.${name}`);
    for (const pv of [...(run.tool.procedure?.params ?? []), ...(run.tool.procedure?.returns ?? [])]) {
      if (pv.name === name && get(pv.var) !== undefined) return get(pv.var);
    }
    const keys = Object.keys(vars)
      .filter((k) => k.endsWith(`.${name}`))
      .sort((a, b) => parseInt(a) - parseInt(b));
    return keys.length ? get(keys[0]!) : undefined;
  };
  return label
    .replace(/\{\{\s*([\w.]+)\s*\}\}/g, (m, k: string) => (vars[k] === undefined ? m : show(vars[k]!)))
    .replace(/\$([A-Za-z_]\w*)/g, (m, n: string) => byName(n) ?? m);
}

function stepLabel(step: PStep): string {
  return step.label || [step.op, step.kind].filter(Boolean).join(" ");
}

/** The first actionable match, else the first match, waiting for one to exist. */
async function findTarget(run: Run, step: PStep, q: PQuery): Promise<Match> {
  const { value } = await waitFor(run, step, () => {
    const ms = findMatches(q, run.vars);
    return ms.find((m) => isActionable(m.el)) ?? ms[0];
  });
  if (!value) throw new StepFailure(undefined, sawForQuery(q, run.vars));
  return value;
}

async function runAct(run: Run, step: PStep): Promise<void> {
  const vars = run.vars;
  const kind = step.kind ?? "";
  // Everything the act causes starts after this mark.
  const mark = networkMark();
  run.firstActMark ??= mark;
  run.actMark = mark;

  if (kind === "key") {
    const { key, init } = parseChord(interpolate(step.key ?? "", vars));
    if (!key) throw new StepFailure(undefined, "no key given");
    let el: Element | null = null;
    if (step.in) {
      const m = await findTarget(run, step, step.in);
      Object.assign(vars, m.vars);
      el = m.el;
      (el as HTMLElement).focus?.();
    } else {
      el = document.activeElement ?? document.body;
    }
    el.dispatchEvent(new KeyboardEvent("keydown", init));
    el.dispatchEvent(new KeyboardEvent("keyup", { ...init, cancelable: false }));
    return;
  }

  if (!step.query) throw new StepFailure(undefined, `${kind || "act"} has no target`);
  const m = await findTarget(run, step, step.query);
  Object.assign(vars, m.vars);
  const el = m.el as HTMLElement;
  switch (kind) {
    case "click":
      await clickElement(el);
      return;
    case "hover": {
      const make = (type: string, bubbles: boolean): Event =>
        type.startsWith("pointer") && typeof PointerEvent !== "undefined"
          ? new PointerEvent(type, { bubbles, composed: true, pointerType: "mouse", isPrimary: true, pointerId: 1 })
          : new MouseEvent(type, { bubbles, composed: true });
      el.dispatchEvent(make("pointerover", true));
      el.dispatchEvent(make("mouseover", true));
      el.dispatchEvent(make("pointerenter", false));
      el.dispatchEvent(make("mouseenter", false));
      return;
    }
    case "focus":
      el.focus();
      return;
    case "blur":
      el.blur();
      return;
    case "input":
      typeInto(el, interpolate(step.value ?? "", vars));
      return;
    case "submit": {
      const form = el instanceof HTMLFormElement ? el : el.closest("form");
      if (!form) throw new StepFailure(undefined, `${partName(step.query.parts[step.query.parts.length - 1]!)} is not in a form`);
      if (typeof form.requestSubmit === "function") form.requestSubmit();
      else form.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
      return;
    }
    default:
      throw new StepFailure(undefined, `unsupported act "${kind}"`);
  }
}

/** state, and observe appear/vanish: wait for a query to match (or, negated, to stop matching). */
async function runQueryWait(run: Run, step: PStep, negate: boolean): Promise<void> {
  const q = step.query;
  if (!q) throw new StepFailure(undefined, "no query");
  let lastMatches: Match[] = [];
  const where = new WhereCheck(step);
  const { value, everHeld } = await waitFor(
    run,
    step,
    () => {
      where.reset();
      lastMatches = findMatches(q, run.vars, { accept: (v) => where.accept(v) });
      if (negate) return lastMatches.length === 0 ? [] : undefined;
      return lastMatches.length ? lastMatches : undefined;
    },
    { hold: step.holdMs ?? 0, after: step.afterMs ?? 0 },
  );
  if (!value) {
    const parts = q.parts ?? [];
    const last = parts[parts.length - 1];
    let saw: string;
    if (where.saw() && !lastMatches.length) saw = where.saw()!;
    else if (negate && lastMatches.length && last) saw = `still present: ${listElements(lastMatches.map((m) => m.el), last)}`;
    else saw = sawForQuery(q, run.vars);
    if (everHeld && step.holdMs) saw += ` (it held, but not for ${step.holdMs}ms)`;
    throw new StepFailure(undefined, saw);
  }
  if (!negate && value[0]) Object.assign(run.vars, value[0].vars);
}

/** at, and observe navigate: wait for the path to match the route and the preds (over its parameters and query) to hold. */
async function runRoute(run: Run, step: PStep): Promise<void> {
  const route = step.route ?? "";
  const where = new WhereCheck(step);
  const { value } = await waitFor(run, step, () => {
    where.reset();
    if (!routeMatches(route, location.pathname)) return undefined;
    const v = judgeAll(step.preds, (p) => urlValue(p.extractor, route, location.pathname, location.search), run.vars);
    return v && where.accept(v) ? v : undefined;
  });
  if (!value) {
    if (where.saw()) throw new StepFailure(undefined, where.saw()!);
    const here = location.pathname + location.search;
    throw new StepFailure(undefined, routeMatches(route, location.pathname) ? `the URL is ${here}, which doesn't carry what the step needs` : `the path is ${here}`);
  }
  Object.assign(run.vars, value);
}

/** A bare word in a `where` that names one of the step's fields reads it off the exchange ("" when it carries none). */
function exchangeFields(step: PStep, ex: Exchange, route: string): (name: string) => string | undefined {
  return (name) => {
    const e = step.fields?.[name];
    return e ? (exchangeValue(ex, e, route) ?? "") : undefined;
  };
}

/** Does the exchange match the step's request, preds and where? Returns the variables it binds. */
function judgeExchange(run: Run, step: PStep, req: PRequest, ex: Exchange, where: WhereCheck): Vars | undefined {
  const nv = judgeAll(step.preds, (p) => exchangeValue(ex, p.extractor, req.route), run.vars);
  if (!nv) return undefined;
  return where.accept(nv, exchangeFields(step, ex, req.route)) ? nv : undefined;
}

async function runNetwork(run: Run, step: PStep): Promise<void> {
  const req = step.request;
  if (!req) throw new StepFailure(undefined, "no request");
  const wantResponse = step.kind === "response";
  const nearMisses = new Set<number>();
  const where = new WhereCheck(step);
  const { value } = await waitFor(run, step, () => {
    where.reset();
    for (const ex of exchanges()) {
      if (ex.seq <= run.actMark || run.consumed.has(ex.seq) || !requestMatches(req, ex)) continue;
      if (wantResponse && (ex.end === undefined || ex.failed)) continue;
      const nv = judgeExchange(run, step, req, ex, where);
      if (nv) return { ex, vars: nv };
      nearMisses.add(ex.seq);
    }
    return undefined;
  });
  if (!value) {
    const listing = sawForExchanges(run.actMark, req, nearMisses);
    throw new StepFailure(undefined, where.saw() ? `${where.saw()}; ${listing}` : listing);
  }
  run.consumed.add(value.ex.seq);
  Object.assign(run.vars, value.vars);
}

/** `without`: no matching exchange began after the span's mark. Judged now, at the end of the span. */
function runWithout(run: Run, step: PStep): void {
  const req = step.request;
  if (!req) throw new StepFailure(undefined, "no request");
  const mark = run.spans.get(step.span ?? "");
  if (mark === undefined) throw new StepFailure(undefined, `there is no span "${step.span}"`);
  const wantResponse = step.kind === "response";
  const where = new WhereCheck(step);
  for (const ex of exchanges()) {
    if (ex.seq <= mark || !requestMatches(req, ex)) continue;
    if (wantResponse && (ex.end === undefined || ex.failed)) continue;
    if (judgeExchange(run, step, req, ex, where)) {
      const state = ex.failed ? "failed" : ex.end === undefined ? "pending" : String(ex.status);
      throw new StepFailure(`no ${substitute(stepLabel(step), step, run)} during the span`, `${ex.method} ${ex.path} ${state}`);
    }
  }
}

/** list: read an extractor off every match, in document order, skipping elements that carry no value. */
async function runList(run: Run, step: PStep): Promise<void> {
  const q = step.query;
  if (!q || !step.extractor || !step.var) throw new StepFailure(undefined, "a list needs a query, an extractor and a variable");
  const ex = step.extractor;
  const read = (): string[] => {
    const out: string[] = [];
    for (const m of findMatches(q, run.vars, { canBind: false })) {
      const v = domValue(m.el, ex);
      if (v !== undefined) out.push(v);
    }
    return out;
  };
  const where = new WhereCheck(step);
  if (!step.where) {
    run.vars[step.var] = read();
    return;
  }
  const { value } = await waitFor(run, step, () => {
    where.reset();
    const list = read();
    return where.accept({ ...run.vars, [step.var!]: list }) ? list : undefined;
  });
  if (!value) throw new StepFailure(undefined, where.saw() ?? "the list never held");
  run.vars[step.var] = value;
}

function runEnter(run: Run, binds: PBind[]): void {
  for (const b of binds) {
    const from = b.from ? run.vars[b.from] : undefined;
    if (from !== undefined) run.vars[b.to] = from;
    else if (b.value) {
      const v = interpolate(b.value, run.vars);
      if (v !== "") run.vars[b.to] = v;
    }
  }
}

/** The name the caller knows a variable by, else the variable. */
function nameOf(run: Run, v: string): string {
  const pv = [...(run.tool.procedure?.params ?? []), ...(run.tool.procedure?.returns ?? [])].find((p) => p.var === v);
  return pv ? pv.name : v;
}

function runLeave(run: Run, binds: PBind[]): void {
  for (const b of binds) {
    const from = b.from ? run.vars[b.from] : undefined;
    if (from === undefined) continue;
    const to = run.vars[b.to];
    if (to === undefined) run.vars[b.to] = from;
    else if (!sameValue(to, from)) {
      throw new StepFailure(`${nameOf(run, b.to)} = ${showList(to)}`, `${nameOf(run, b.from!)} = ${showList(from)}`);
    }
  }
}

async function runStep(run: Run, step: PStep): Promise<void> {
  switch (step.op) {
    case "act":
      return runAct(run, step);
    case "state":
      return runQueryWait(run, step, !!step.negate);
    case "at":
      return runRoute(run, step);
    case "observe":
      switch (step.kind) {
        case "response":
        case "request":
          return runNetwork(run, step);
        case "appear":
          return runQueryWait(run, step, false);
        case "vanish":
          return runQueryWait(run, step, true);
        case "navigate":
          return runRoute(run, step);
      }
      throw new StepFailure(undefined, `unsupported observe "${step.kind}"`);
    case "enter":
      return runEnter(run, step.binds ?? []);
    case "leave":
      return runLeave(run, step.binds ?? []);
    case "list":
      return runList(run, step);
    case "span":
      run.spans.set(step.span ?? "", networkMark());
      return;
    case "without":
      return runWithout(run, step);
  }
  throw new StepFailure(undefined, `unsupported step "${(step as PStep).op}"`);
}

/**
 * Run a signal-derived tool against the live page. Never throws: every way it
 * can fail is an outcome with the step, what it wanted and what the page showed.
 */
/** An end state in words: the label without its `state: ` head, with `no` before an absence. */
function endState(step: PStep, run: Run): string {
  const label = substitute(stepLabel(step), step, run).replace(/^state:\s*/, "");
  return step.negate ? `no ${label}` : label;
}

/** A write request (POST, PUT, PATCH, DELETE) began after the mark. */
function wroteSince(mark: number): boolean {
  return exchanges().some((e) => e.seq > mark && WRITE_METHODS.has(e.method));
}

function pressEscape(): void {
  const el = (document.activeElement as HTMLElement | null) ?? document.body;
  el.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", code: "Escape", bubbles: true, cancelable: true }));
  el.dispatchEvent(new KeyboardEvent("keyup", { key: "Escape", code: "Escape", bubbles: true, cancelable: true }));
}

/**
 * Judge states as the page is now, waiting at most withinMs for each: the
 * first that doesn't hold, with what it wanted and what the page showed, or
 * undefined when all hold. Bindings stay in a copy: a check binds nothing.
 */
async function checkNow(run: Run, steps: PStep[], withinMs: number): Promise<{ want: string; saw: string } | undefined> {
  const probe: Run = { ...run, vars: { ...run.vars } };
  for (const s of steps) {
    const step = { ...s, withinMs, holdMs: 0, afterMs: 0 };
    try {
      await runStep(probe, step);
    } catch (e) {
      const f = e instanceof StepFailure ? e : new StepFailure(undefined, String(e));
      return { want: f.want ?? substitute(stepLabel(s), s, probe), saw: f.saw };
    }
  }
  return undefined;
}

export async function runProcedure(
  tool: Tool,
  args: Record<string, unknown> = {},
  options: ProcedureOptions = {},
): Promise<ProcedureResult> {
  const proc = tool.procedure;
  const log = options.log ?? ((line: string) => console.info(`[sightkick] ${line}`));
  const run: Run = {
    tool,
    vars: {},
    opts: { ...options, pollMs: options.pollMs ?? 100 },
    actMark: networkMark(),
    firstActMark: undefined,
    consumed: new Set(),
    spans: new Map(),
  };
  const toolNames = async (): Promise<string[] | undefined> => {
    try {
      return options.tools ? await options.tools() : undefined;
    } catch {
      return undefined;
    }
  };
  const before = await toolNames();

  let failed: ProcedureResult["failed"];
  let already = false;
  // The write the server confirmed, if one did: a failure after it is a check
  // that didn't hold, not a change that may be missing.
  let saved: string | undefined;
  const steps = proc?.steps ?? [];
  try {
    if (!proc) throw new StepFailure("a procedure", "this tool has none");
    for (const p of proc.params ?? []) {
      const v = args[p.name];
      if (v !== undefined && v !== null) run.vars[p.var] = String(v);
      else if (p.required) throw new StepFailure(p.name, "not supplied");
    }
    // What the tool needs of the page before it starts, judged now.
    if (proc.requires?.steps.length) {
      const miss = await checkNow(run, proc.requires.steps, 300);
      if (miss) {
        failed = {
          step: `requires ${proc.requires.name}`,
          want: `${proc.requires.name}: ${miss.want}`,
          saw: miss.saw,
        };
        log(`${tool.name} needs ${failed.want} — saw ${failed.saw}`);
      }
    }
    // The end state already holds: nothing to do.
    if (!failed && proc.already?.length && !(await checkNow(run, proc.already, 1))) {
      already = true;
      log(`${tool.name}: already so (${proc.already.map((s) => endState(s, run)).join("; ")})`);
    }
    for (let i = 0; i < steps.length && !failed && !already; i++) {
      const step = steps[i]!;
      const label = stepLabel(step);
      const t0 = Date.now();
      try {
        await runStep(run, step);
      } catch (e) {
        const f = e instanceof StepFailure ? e : new StepFailure(undefined, `error: ${e instanceof Error ? e.message : String(e)}`);
        failed = { step: label, want: f.want ?? substitute(label, step, run), saw: f.saw };
        log(`${tool.name} step ${i + 1}/${steps.length} FAILED: ${failed.want} — saw ${failed.saw}`);
        break;
      }
      log(`${tool.name} step ${i + 1}/${steps.length} ok: ${substitute(label, step, run)} (${Date.now() - t0}ms)`);
      if (step.op === "observe" && step.kind === "response" && WRITE_METHODS.has((step.request?.method ?? "").toUpperCase())) {
        saved = substitute(label, step, run);
      }
    }
  } catch (e) {
    const f = e instanceof StepFailure ? e : new StepFailure(undefined, String(e));
    failed = { step: "arguments", want: f.want ?? "the call to be valid", saw: f.saw };
    log(`${tool.name} FAILED: ${failed.want} — ${failed.saw}`);
  }

  // A call that failed after acting, with nothing saved, may have left a picker,
  // a menu or the palette open: close it, as a person would, so the next call
  // starts from the page the agent saw. Wait out the settle first: an edit the
  // app saves on a debounce must not be discarded before its write starts.
  await sleep(options.settleMs ?? 300);
  let tidied: string | undefined;
  if (failed && !saved && run.firstActMark !== undefined && !wroteSince(run.firstActMark)) {
    pressEscape();
    tidied = "pressed Escape to close what the call had opened";
    log(`${tool.name}: ${tidied}`);
    // Let an SPA route change register its tools before comparing.
    await sleep(options.settleMs ?? 300);
  }

  const values: ProcedureResult["values"] = {};
  for (const r of proc?.returns ?? []) {
    const v = run.vars[r.var];
    if (v !== undefined) values[r.name] = v;
  }

  let outcome: ProcedureResult["outcome"] = "done";
  if (failed) {
    const first = run.firstActMark;
    const wrote = first !== undefined && wroteSince(first);
    outcome = saved ? "done" : wrote ? "unknown" : "not_done";
  }

  const result: ProcedureResult = { outcome, tool: tool.name, values, page: { path: location.pathname } };
  if (tidied) result.tidied = tidied;
  if (already) {
    result.already = true;
    result.message = `already so, nothing to do: ${(proc?.already ?? []).map((s) => endState(s, run)).join("; ")}`;
  }
  if (failed) {
    result.failed = failed;
    result.message = saved
      ? `${tool.name} was saved (${saved}), but then "${failed.want}" didn't hold: saw ${failed.saw}`
      : `${tool.name} stopped at "${failed.want}": saw ${failed.saw}` +
        (outcome === "unknown" ? "; a write request had started, so the change may have been saved" : "");
  }
  const after = await toolNames();
  if (before && after) {
    const was = new Set(before);
    const is = new Set(after);
    const added = after.filter((n) => !was.has(n));
    const removed = before.filter((n) => !is.has(n));
    if (added.length || removed.length) result.tools = { added, removed };
  }
  return result;
}
