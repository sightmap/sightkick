/**
 * The `where:` expression language, a port of the Go driver's evaluator
 * (go/internal/signals/expr_eval.go). Keep the two in step: a `where` is judged
 * the same way here as there.
 *
 * The language is total, so the only errors are an unbound variable and type
 * misuse (a list ordered with `<`, a scalar where a list is needed).
 */
import type { PExpr } from "./ir.js";

export interface ExprEnv {
  /** A variable's value (by its "<frame>.<capture>" name): a string or a list; undefined when unbound. */
  variable(name: string): string | string[] | undefined;
  /**
   * A bare word that names a field of the element the step matched (an
   * exchange's `status`): its value, "" when the element doesn't carry it. For
   * any other word, undefined: the word is the string itself.
   */
  field?(name: string): string | undefined;
}

type Ev = { k: "s"; s: string } | { k: "n"; n: number } | { k: "b"; b: boolean } | { k: "l"; l: string[] };

const str = (s: string): Ev => ({ k: "s", s });
const num = (n: number): Ev => ({ k: "n", n });
const bool = (b: boolean): Ev => ({ k: "b", b });
const lst = (l: string[]): Ev => ({ k: "l", l });

/** Go's strconv.FormatFloat(n, 'f', -1, 64). */
function formatNumber(n: number): string {
  if (Number.isNaN(n)) return "NaN";
  if (!Number.isFinite(n)) return n > 0 ? "+Inf" : "-Inf";
  const s = String(n);
  if (!/e/i.test(s)) return s;
  // Expand an exponent without losing digits.
  return n.toLocaleString("en-US", { useGrouping: false, maximumFractionDigits: 20 });
}

function text(v: Ev): string {
  switch (v.k) {
    case "n":
      return formatNumber(v.n);
    case "b":
      return String(v.b);
    case "l":
      return ""; // Go's text() of a list is its (empty) scalar
    case "s":
      return v.s;
  }
}

function truthy(v: Ev): boolean {
  switch (v.k) {
    case "b":
      return v.b;
    case "n":
      return v.n !== 0 && !Number.isNaN(v.n); // not a number holds for nothing
    case "s":
      return v.s !== "" && v.s !== "false";
    case "l":
      return false;
  }
}

const notANumber = (v: Ev): boolean => v.k === "n" && Number.isNaN(v.n);

/** strconv.ParseFloat: no surrounding space, no empty string; accepts inf and nan. */
function parseFloatGo(s: string): number | undefined {
  if (/^[+-]?(inf|infinity)$/i.test(s)) return s.startsWith("-") ? -Infinity : Infinity;
  if (/^[+-]?nan$/i.test(s)) return NaN;
  if (!/^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$/.test(s)) return undefined;
  return Number(s);
}

/** A string that is a finite number (ParseFloat accepts it, and it is no infinity or NaN). */
function finiteNumber(s: string): number | undefined {
  const f = parseFloatGo(s.trim());
  return f === undefined || !Number.isFinite(f) ? undefined : f;
}

/** Arithmetic reads a value as a number; anything else is NaN. */
function numOf(v: Ev): number {
  if (v.k === "n") return v.n;
  if (v.k === "s") return finiteNumber(v.s) ?? NaN;
  return NaN;
}

/** Numbers when both sides are numbers, strings otherwise. */
export function compareScalars(op: string, a: string, b: string): boolean {
  let c = 0;
  const fa = parseFloatGo(a);
  const fb = parseFloatGo(b);
  if (fa !== undefined && fb !== undefined) {
    if (fa < fb) c = -1;
    else if (fa > fb) c = 1;
  } else {
    c = a < b ? -1 : a > b ? 1 : 0;
  }
  switch (op) {
    case "==":
      return c === 0;
    case "!=":
      return c !== 0;
    case "<":
      return c < 0;
    case "<=":
      return c <= 0;
    case ">":
      return c > 0;
    case ">=":
      return c >= 0;
  }
  return false;
}

const shortName = (v: string) => v.slice(v.indexOf(".") + 1);

function evalNode(x: PExpr, env: ExprEnv): Ev {
  const args = x.args ?? [];
  switch (x.kind) {
    case "str":
      return str(x.text ?? "");
    case "num":
      return num(x.num ?? 0);
    case "var": {
      const v = env.variable(x.text ?? "");
      if (v === undefined) throw new Error(`$${shortName(x.text ?? "")} is not bound`);
      return Array.isArray(v) ? lst(v) : str(v);
    }
    case "word": {
      const f = env.field?.(x.text ?? "");
      return str(f !== undefined ? f : (x.text ?? ""));
    }
    case "list":
      return lst(args.map((a) => text(evalNode(a, env))));
    case "not": {
      const v = evalNode(args[0]!, env);
      if (notANumber(v)) return bool(false); // nor does its negation
      return bool(!truthy(v));
    }
    case "bin":
      return evalBin(x, env);
    case "call":
      return evalCall(x, env);
  }
  throw new Error(`unknown expression ${JSON.stringify(x.kind)}`);
}

function sameList(a: string[], b: string[]): boolean {
  return a.length === b.length && a.every((v, i) => v === b[i]);
}

function evalBin(x: PExpr, env: ExprEnv): Ev {
  const args = x.args ?? [];
  const op = x.text ?? "";
  const l = evalNode(args[0]!, env);
  // and/or short-circuit: it spares evaluating a branch whose variables may be unbound.
  if (op === "and") return truthy(l) ? bool(truthy(evalNode(args[1]!, env))) : bool(false);
  if (op === "or") return truthy(l) ? bool(true) : bool(truthy(evalNode(args[1]!, env)));
  const r = evalNode(args[1]!, env);
  if (op === "+" || op === "-") {
    const a = numOf(l);
    let b = numOf(r);
    if (op === "-") b = -b;
    return num(a + b);
  }
  if (notANumber(l) || notANumber(r)) return bool(false);
  if (l.k === "l" || r.k === "l") {
    if (op !== "==" && op !== "!=") throw new Error(`a list can't be ordered with ${op}`);
    const eq = l.k === r.k && l.k === "l" && r.k === "l" && sameList(l.l, r.l);
    return bool(eq === (op === "=="));
  }
  return bool(compareScalars(op, text(l), text(r)));
}

const ARITY: Record<string, number> = {
  trim: 1,
  lower: 1,
  len: 1,
  contains: 2,
  first: 1,
  disjoint: 2,
  count: 1,
  seq: 2,
  set: 2,
  sorted_by: 2,
  before: 3,
  same_relative_order: 2,
};

function evalCall(x: PExpr, env: ExprEnv): Ev {
  const fn = x.text ?? "";
  const argv = (x.args ?? []).map((a) => evalNode(a, env));
  if (!(fn in ARITY)) throw new Error(`unknown function ${JSON.stringify(fn)}`);
  if (argv.length < ARITY[fn]!) throw new Error(`${fn}() needs ${ARITY[fn]} arguments`);
  const list = (i: number): string[] => {
    const a = argv[i]!;
    if (a.k !== "l") throw new Error(`${fn}() argument ${i + 1} must be a list`);
    return a.l;
  };
  const t = (i: number) => text(argv[i]!);
  switch (fn) {
    case "trim":
      return str(t(0).trim());
    case "lower":
      return str(t(0).toLowerCase());
    case "len":
      return num([...t(0)].length);
    case "contains":
      // A list contains a member; a string contains a substring.
      return bool(argv[0]!.k === "l" ? list(0).includes(t(1)) : t(0).includes(t(1)));
    case "first":
      return str(list(0)[0] ?? "");
    case "disjoint": {
      const ys = list(1);
      return bool(!list(0).some((v) => ys.includes(v)));
    }
    case "count":
      return num(list(0).length);
    case "seq":
      return bool(sameList(list(0), list(1)));
    case "set": {
      const want = list(1);
      return bool(list(0).every((v) => want.includes(v)));
    }
    case "sorted_by": {
      const xs = list(0);
      const desc = t(1) === "desc";
      for (let i = xs.length - 1; i >= 1; i--) {
        const less = desc ? compareScalars(">", xs[i]!, xs[i - 1]!) : compareScalars("<", xs[i]!, xs[i - 1]!);
        if (less) return bool(false);
      }
      return bool(true);
    }
    case "before": {
      const xs = list(0);
      const i = xs.indexOf(t(1));
      const j = xs.indexOf(t(2));
      return bool(i >= 0 && j >= 0 && i < j);
    }
    case "same_relative_order": {
      const xs = list(0);
      const ys = list(1);
      return bool(sameList(xs.filter((v) => ys.includes(v)), ys.filter((v) => xs.includes(v))));
    }
  }
  throw new Error(`unknown function ${JSON.stringify(fn)}`);
}

/** Judge a `where` expression. Throws on an unbound variable or type misuse. */
export function evalWhere(expr: PExpr, env: ExprEnv): boolean {
  const v = evalNode(expr, env);
  if (v.k !== "b") throw new Error("not a condition");
  return v.b;
}

/** The expression as authored, with `$name` for a variable. */
export function renderExpr(x: PExpr): string {
  const args = x.args ?? [];
  const sub = (a: PExpr) => (a.kind === "bin" ? `(${renderExpr(a)})` : renderExpr(a));
  switch (x.kind) {
    case "str":
      return JSON.stringify(x.text ?? "");
    case "num":
      return formatNumber(x.num ?? 0);
    case "var":
      return `$${shortName(x.text ?? "")}`;
    case "word":
      return x.text ?? "";
    case "list":
      return `[${args.map(renderExpr).join(", ")}]`;
    case "not":
      return `not ${sub(args[0]!)}`;
    case "call":
      return `${x.text}(${args.map(renderExpr).join(", ")})`;
    case "bin": {
      const side = (a: PExpr) => (a.kind === "bin" && !(a.text === x.text && (x.text === "and" || x.text === "or")) ? `(${renderExpr(a)})` : renderExpr(a));
      return `${side(args[0]!)} ${x.text} ${side(args[1]!)}`;
    }
  }
  return "?";
}

/** The variables and the bare words an expression mentions, in order of appearance. */
export function exprRefs(x: PExpr, out: { vars: string[]; words: string[] } = { vars: [], words: [] }) {
  if (x.kind === "var" && x.text && !out.vars.includes(x.text)) out.vars.push(x.text);
  if (x.kind === "word" && x.text && !out.words.includes(x.text)) out.words.push(x.text);
  for (const a of x.args ?? []) exprRefs(a, out);
  return out;
}
