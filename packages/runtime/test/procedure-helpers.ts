import type { Extractor, PBind, PPart, PPred, PQuery, PStep, ProcVar, Tool } from "../src/ir.js";
import { runProcedure, type ProcedureOptions } from "../src/procedure.js";

// Hand-written IR fixtures for signal-derived tools. The DOM addresses by
// data-c="Name" and reads by data attributes, the way a compiled corpus would
// compile its components and properties to locators and extractors.

export const attr = (a: string): Extractor => ({ kind: "attr", attr: a });
export const stateOf = (a: string): Extractor => ({ kind: "state", attr: a });
export const loc = (name: string) => `[data-c="${name}"]`;

export function pred(
  property: string,
  extractor: Extractor,
  op: PPred["op"],
  o: { var?: string; value?: string; ci?: boolean } = {},
): PPred {
  return { property, extractor, op, ...o };
}

export const part = (name: string, preds: PPred[] = []): PPart => ({ locators: [loc(name)], ...(preds.length ? { preds } : {}) });
export const query = (parts: PPart[], index?: number): PQuery => ({ parts, ...(index === undefined ? {} : { index }) });

export const state = (label: string, parts: PPart[], extra: Partial<PStep> = {}): PStep => ({
  op: "state",
  label,
  query: query(parts),
  ...extra,
});
export const act = (kind: string, label: string, parts: PPart[], extra: Partial<PStep> = {}): PStep => ({
  op: "act",
  kind,
  label,
  query: query(parts),
  ...extra,
});
export const bind = (to: string, from?: string, value?: string): PBind => ({ to, ...(from ? { from } : {}), ...(value ? { value } : {}) });

export const pv = (name: string, v: string, role: ProcVar["role"] = "param", required = false): ProcVar => ({
  name,
  var: v,
  role,
  ...(required ? { required } : {}),
});

export function tool(steps: PStep[], o: { name?: string; params?: ProcVar[]; returns?: ProcVar[] } = {}): Tool {
  return {
    name: o.name ?? "t",
    mode: "live",
    inputSchema: { type: "object", properties: {} },
    steps: [],
    procedure: { signal: "s", params: o.params ?? [], returns: o.returns ?? [], steps },
  };
}

export const run = (t: Tool, args: Record<string, unknown> = {}, o: ProcedureOptions = {}) =>
  runProcedure(t, args, { pollMs: 5, settleMs: 0, log: () => undefined, ...o });

export const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));
