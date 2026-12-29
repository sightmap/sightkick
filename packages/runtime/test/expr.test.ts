import { describe, it, expect } from "vitest";
import type { PExpr } from "../src/ir.js";
import { compareScalars, evalWhere, exprRefs, renderExpr, type ExprEnv } from "../src/expr.js";

// The evaluator is a port of go/internal/signals/expr_eval.go: these cases are
// that file's rules, one by one.

const S = (text: string): PExpr => ({ kind: "str", text });
const N = (num: number): PExpr => ({ kind: "num", num });
const V = (text: string): PExpr => ({ kind: "var", text });
const W = (text: string): PExpr => ({ kind: "word", text });
const L = (...args: PExpr[]): PExpr => ({ kind: "list", args });
const C = (text: string, ...args: PExpr[]): PExpr => ({ kind: "call", text, args });
const B = (text: string, l: PExpr, r: PExpr): PExpr => ({ kind: "bin", text, args: [l, r] });
const NOT = (x: PExpr): PExpr => ({ kind: "not", args: [x] });

type Vars = Record<string, string | string[]>;
const env = (vars: Vars = {}, fields: Record<string, string> = {}): ExprEnv => ({
  variable: (n) => vars[n],
  field: (n) => fields[n],
});
const holds = (x: PExpr, vars: Vars = {}, fields: Record<string, string> = {}) => evalWhere(x, env(vars, fields));

describe("where: scalars", () => {
  it("compares as numbers when both sides are numbers, else as strings", () => {
    expect(holds(B("<", S("5"), S("10")))).toBe(true);
    expect(holds(B("<", S("abc"), S("abd")))).toBe(true);
    expect(holds(B("<", S("5"), S("abc")))).toBe(true); // "5" < "abc" as strings
    expect(holds(B("==", S("1.0"), S("1")))).toBe(true);
    expect(holds(B("==", S("1.0"), S("x")))).toBe(false);
    expect(holds(B("!=", V("0.a"), V("0.b")), { "0.a": "WEB-3", "0.b": "WEB-3" })).toBe(false);
    expect(holds(B(">=", N(3), S("3")))).toBe(true);
    expect(compareScalars("<", "", "1")).toBe(true); // "" is no number: strings
  });

  it("a bare word is a literal, or a field of the matched exchange", () => {
    expect(holds(B("==", W("done"), S("done")))).toBe(true);
    expect(holds(B("==", W("status"), N(500)), {}, { status: "500" })).toBe(true);
    expect(holds(B("==", W("status"), N(500)), {}, { status: "200" })).toBe(false);
    // Without a field of that name it is just the word.
    expect(holds(B("==", W("status"), S("status")))).toBe(true);
  });

  it("truthiness: empty, false and 0 are false; and/or short-circuit", () => {
    expect(holds(NOT(S("")))).toBe(true);
    expect(holds(NOT(S("false")))).toBe(true);
    expect(holds(NOT(N(0)))).toBe(true);
    expect(holds(NOT(S("x")))).toBe(false);
    // The right side would throw (unbound) but is never evaluated.
    expect(holds(B("and", S(""), V("0.nope")))).toBe(false);
    expect(holds(B("or", S("x"), V("0.nope")))).toBe(true);
    expect(() => holds(B("or", S(""), V("0.nope")))).toThrow("$nope is not bound");
    expect(holds(B("and", S("x"), S("y")))).toBe(true);
  });

  it("an unbound variable is an error", () => {
    expect(() => holds(B("==", V("1.id"), S("x")))).toThrow("$id is not bound");
  });
});

describe("where: arithmetic", () => {
  it("+ and - on numbers", () => {
    expect(holds(B("==", B("+", S("2"), N(3)), N(5)))).toBe(true);
    expect(holds(B("==", B("-", S("10"), S("4")), N(6)))).toBe(true);
    expect(holds(B("<", B("-", V("0.a"), V("0.b")), N(1)), { "0.a": "5", "0.b": "5" })).toBe(true);
  });

  it("non-numbers give NaN, and a comparison with NaN is false, != included", () => {
    const nan = B("+", S("abc"), N(1));
    expect(holds(B("==", nan, N(1)))).toBe(false);
    expect(holds(B("!=", nan, N(1)))).toBe(false);
    expect(holds(B("<", nan, N(1)))).toBe(false);
    expect(holds(NOT(nan))).toBe(false); // nor does its negation
    expect(holds(B("!=", B("+", S("inf"), N(1)), N(1)))).toBe(false); // an infinity isn't a number either
  });
});

describe("where: lists", () => {
  it("== and != compare element-wise", () => {
    expect(holds(B("==", V("0.xs"), L(S("a"), S("b"))), { "0.xs": ["a", "b"] })).toBe(true);
    expect(holds(B("==", V("0.xs"), L(S("b"), S("a"))), { "0.xs": ["a", "b"] })).toBe(false);
    expect(holds(B("!=", V("0.xs"), L(S("a"))), { "0.xs": ["a", "b"] })).toBe(true);
    expect(holds(B("==", V("0.xs"), S("a")), { "0.xs": ["a"] })).toBe(false); // a list is not a string
  });

  it("a list can't be ordered", () => {
    expect(() => holds(B("<", L(S("a")), L(S("b"))))).toThrow("a list can't be ordered with <");
  });

  it("list literals stringify their members", () => {
    expect(holds(C("seq", L(N(1), S("b")), L(S("1"), S("b"))))).toBe(true);
  });
});

describe("where: functions", () => {
  const xs = V("0.xs");
  const vars = { "0.xs": ["c", "a", "b"] };
  it("trim, lower, len (runes), contains", () => {
    expect(holds(B("==", C("trim", S("  hi ")), S("hi")))).toBe(true);
    expect(holds(B("==", C("lower", S("HeLLo")), S("hello")))).toBe(true);
    expect(holds(B("==", C("len", S("héllo")), N(5)))).toBe(true);
    expect(holds(B("==", C("len", S("😀😀")), N(2)))).toBe(true);
    expect(holds(C("contains", S("hello"), S("ell")))).toBe(true);
    expect(holds(C("contains", S("hello"), S("")))).toBe(true);
    expect(holds(C("contains", S("hello"), S("ELL")))).toBe(false);
    expect(holds(C("contains", xs, S("a")), vars)).toBe(true);
    expect(holds(C("contains", xs, S("zz")), vars)).toBe(false);
  });

  it("first, count, disjoint, seq, set", () => {
    expect(holds(B("==", C("first", xs), S("c")), vars)).toBe(true);
    expect(holds(B("==", C("first", L()), S("")))).toBe(true);
    expect(holds(B("==", C("count", xs), N(3)), vars)).toBe(true);
    expect(holds(C("disjoint", xs, L(S("x"), S("y"))), vars)).toBe(true);
    expect(holds(C("disjoint", xs, L(S("x"), S("a"))), vars)).toBe(false);
    expect(holds(C("disjoint", L(), xs), vars)).toBe(true);
    expect(holds(C("seq", xs, L(S("c"), S("a"), S("b"))), vars)).toBe(true);
    expect(holds(C("seq", xs, L(S("a"), S("b"), S("c"))), vars)).toBe(false);
    expect(holds(C("set", L(S("a"), S("b")), xs), vars)).toBe(true);
    expect(holds(C("set", L(S("a"), S("z")), xs), vars)).toBe(false);
    expect(holds(C("set", L(), xs), vars)).toBe(true); // vacuously
  });

  it("sorted_by orders numbers as numbers, asc by default", () => {
    expect(holds(C("sorted_by", L(S("2"), S("10"), S("30")), S("asc")))).toBe(true);
    expect(holds(C("sorted_by", L(S("2"), S("10"), S("30")), W("desc")))).toBe(false);
    expect(holds(C("sorted_by", L(S("30"), S("10"), S("2")), W("desc")))).toBe(true);
    expect(holds(C("sorted_by", L(S("a"), S("a")), S("asc")))).toBe(true);
    expect(holds(C("sorted_by", L(), S("desc")))).toBe(true);
  });

  it("before, same_relative_order", () => {
    expect(holds(C("before", xs, S("c"), S("b")), vars)).toBe(true);
    expect(holds(C("before", xs, S("b"), S("c")), vars)).toBe(false);
    expect(holds(C("before", xs, S("c"), S("zz")), vars)).toBe(false);
    expect(holds(C("same_relative_order", L(S("a"), S("x"), S("b")), L(S("b"), S("a"))))).toBe(false);
    expect(holds(C("same_relative_order", L(S("a"), S("x"), S("b")), L(S("a"), S("y"), S("b"))))).toBe(true);
  });

  it("a scalar where a list is needed, an unknown function and a short call are errors", () => {
    expect(() => holds(C("count", S("x")))).toThrow("count() argument 1 must be a list");
    expect(() => holds(C("nope", S("x")))).toThrow('unknown function "nope"');
    expect(() => holds(C("before", L()))).toThrow("before() needs 3 arguments");
  });

  it("an expression that is not a condition is an error", () => {
    expect(() => holds(S("x"))).toThrow("not a condition");
  });
});

describe("where: rendering", () => {
  it("renders as authored, with $name, and lists the variables and words", () => {
    const x = B("and", B("!=", V("0.next"), V("0.id")), C("contains", W("status"), S("2")));
    expect(renderExpr(x)).toBe('($next != $id) and contains(status, "2")');
    expect(renderExpr(B("!=", V("0.next"), V("0.id")))).toBe("$next != $id");
    expect(renderExpr(B("<", B("+", V("0.a"), N(1)), N(3)))).toBe("($a + 1) < 3");
    expect(exprRefs(x)).toEqual({ vars: ["0.next", "0.id"], words: ["status"] });
  });
});
