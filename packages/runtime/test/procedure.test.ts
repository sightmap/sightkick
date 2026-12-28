import { describe, it, expect, beforeEach, vi } from "vitest";
import type { PStep } from "../src/ir.js";
import { act, attr, bind, part, pred, pv, query, run, sleep, state, stateOf, tool } from "./procedure-helpers.js";

const prop = (p: string, ex = attr("data-prop")) => pred("property", ex, "=", { value: p });

const issues = `
  <div data-c="IssueRow" data-issue="WEB-1">
    <span data-c="Chip" data-prop="status" data-val="Todo">Todo</span>
  </div>
  <div data-c="IssueRow" data-issue="WEB-2">
    <span data-c="Chip" data-prop="priority" data-val="High">High</span>
    <span data-c="Chip" data-prop="status" data-val="Done">Done</span>
  </div>
  <div data-c="IssueRow" data-issue="WEB-3">
    <span data-c="Chip" data-prop="priority" data-val="Urgent">Urgent</span>
  </div>`;

const chipQuery = [
  part("IssueRow", [pred("issue", attr("data-issue"), "=", { var: "0.issue" })]),
  part("Chip", [
    pred("property", attr("data-prop"), "=", { value: "priority" }),
    pred("value", attr("data-val"), "=", { var: "0.label" }),
  ]),
];

beforeEach(() => {
  document.body.innerHTML = "";
  vi.restoreAllMocks();
});

describe("variables", () => {
  beforeEach(() => {
    document.body.innerHTML = issues;
  });

  it("binds a variable from the first match and reports it by name", async () => {
    const t = tool([state("a priority chip", chipQuery)], {
      returns: [pv("issue", "0.issue", "read"), pv("value", "0.label", "result")],
    });
    const r = await run(t);
    expect(r.outcome).toBe("done");
    // Outside in: WEB-1 has no priority chip, so its candidate is dropped.
    expect(r.values).toEqual({ issue: "WEB-2", value: "High" });
  });

  it("a pinned read narrows the match, and the page's choice is reported when not supplied", async () => {
    const t = tool([state("chip", chipQuery)], {
      params: [pv("issue", "0.issue", "read")],
      returns: [pv("issue", "0.issue", "read"), pv("value", "0.label", "result")],
    });
    const r = await run(t, { issue: "WEB-3" });
    expect(r.values).toEqual({ issue: "WEB-3", value: "Urgent" });
  });

  it("a bound variable constrains a later step", async () => {
    const t = tool(
      [
        state("first chip", chipQuery),
        // $label is now bound to High, so only a chip with that value matches.
        state("a Done chip with the same row", [
          part("IssueRow", [pred("issue", attr("data-issue"), "=", { var: "0.issue" })]),
          part("Chip", [pred("value", attr("data-val"), "=", { value: "{{0.label}}" })]),
        ]),
      ],
      { returns: [pv("value", "0.label", "result")] },
    );
    expect((await run(t)).outcome).toBe("done");
  });

  it("an omitted optional read stays unbound; a missing required param fails before any step", async () => {
    const t = tool([state("chip", chipQuery)], { params: [pv("issue", "0.issue", "read", true)] });
    const r = await run(t);
    expect(r.outcome).toBe("not_done");
    expect(r.failed).toMatchObject({ step: "arguments", want: "issue", saw: "not supplied" });
  });

  it("stringifies a numeric argument", async () => {
    document.body.innerHTML = `<div data-c="N" data-n="42"></div>`;
    const t = tool([state("n", [part("N", [pred("n", attr("data-n"), "=", { var: "0.n" })])])], {
      params: [pv("n", "0.n")],
      returns: [pv("n", "0.n")],
    });
    expect((await run(t, { n: 42 })).values).toEqual({ n: "42" });
  });

  it("index picks the Nth match", async () => {
    const t = tool(
      [{ op: "state", label: "second chip", query: query([part("Chip", [pred("value", attr("data-val"), "=", { var: "0.v" })])], 1) }],
      { returns: [pv("v", "0.v", "result")] },
    );
    expect((await run(t)).values.v).toBe("High");
  });
});

describe("predicate operators", () => {
  beforeEach(() => {
    document.body.innerHTML = `
      <div data-c="Item" data-name="Alpha Beta" data-n="5" data-e=""></div>`;
  });
  const holds = async (p: ReturnType<typeof pred>) =>
    (await run(tool([state("item", [part("Item", [p])], { withinMs: 40 })]))).outcome === "done";
  const name = attr("data-name");
  const n = attr("data-n");

  it("string comparisons, with ci", async () => {
    expect(await holds(pred("name", name, "=", { value: "Alpha Beta" }))).toBe(true);
    expect(await holds(pred("name", name, "=", { value: "alpha beta" }))).toBe(false);
    expect(await holds(pred("name", name, "=", { value: "alpha beta", ci: true }))).toBe(true);
    expect(await holds(pred("name", name, "!=", { value: "Gamma" }))).toBe(true);
    expect(await holds(pred("name", name, "!=", { value: "Alpha Beta" }))).toBe(false);
    expect(await holds(pred("name", name, "^=", { value: "ALPHA", ci: true }))).toBe(true);
    expect(await holds(pred("name", name, "*=", { value: "ha B" }))).toBe(true);
    expect(await holds(pred("name", name, "*=", { value: "zzz" }))).toBe(false);
  });

  it("orderings compare numbers; NaN fails", async () => {
    expect(await holds(pred("n", n, "<", { value: "10" }))).toBe(true);
    expect(await holds(pred("n", n, "<", { value: "5" }))).toBe(false);
    expect(await holds(pred("n", n, "<=", { value: "5" }))).toBe(true);
    expect(await holds(pred("n", n, ">", { value: "4" }))).toBe(true);
    expect(await holds(pred("n", n, ">=", { value: "6" }))).toBe(false);
    // "5" < "10" would be false as strings; as numbers it holds.
    expect(await holds(pred("name", name, "<", { value: "10" }))).toBe(false);
    expect(await holds(pred("n", n, "<", { value: "abc" }))).toBe(false);
  });

  it("a value the element doesn't carry fails every op, != included", async () => {
    const absent = attr("data-nope");
    const empty = attr("data-e");
    for (const op of ["=", "!=", "^=", "*=", "<", ">="] as const) {
      expect(await holds(pred("x", absent, op, { value: "1" }))).toBe(false);
      expect(await holds(pred("x", empty, op, { value: "1" }))).toBe(false);
    }
  });

  it("an empty value is not a candidate to bind", async () => {
    const t = tool([state("item", [part("Item", [pred("e", attr("data-e"), "=", { var: "0.e" })])], { withinMs: 40 })]);
    expect((await run(t)).outcome).toBe("not_done");
  });

  it("an unbound var with an op other than = fails", async () => {
    const t = tool([state("item", [part("Item", [pred("n", attr("data-n"), ">", { var: "0.n" })])], { withinMs: 40 })]);
    expect((await run(t)).outcome).toBe("not_done");
  });

  it("a bound var is compared with the op", async () => {
    const t = tool([state("item", [part("Item", [pred("n", attr("data-n"), ">=", { var: "0.n" })])], { withinMs: 30 })], {
      params: [pv("n", "0.n")],
    });
    expect((await run(t, { n: 3 })).outcome).toBe("done");
    expect((await run(t, { n: 9 })).outcome).toBe("not_done");
  });
});

describe("state extractors", () => {
  beforeEach(() => {
    document.body.innerHTML = `
      <div data-c="Box" id="box"><input id="inner"></div>
      <button data-c="Btn" id="dis" disabled></button>
      <button data-c="Btn" id="aria" aria-disabled="true"></button>
      <input data-c="Chk" id="chk" type="checkbox" checked>
      <div data-c="Chk" id="achk" aria-checked="true"></div>
      <div data-c="Sel" aria-selected="true"></div>
      <div data-c="Exp" aria-expanded="true"></div>
      <div data-c="Exp" id="collapsed" aria-expanded="false"></div>
      <div data-c="Tag" data-t="issue-123-open"></div>`;
  });
  const hasState = async (name: string, st: string, value: "true" | "false", sel?: string) => {
    const parts = [part(name, [pred(st, stateOf(st), "=", { value })])];
    const t = tool([state(`${name} ${st}=${value}`, parts, { withinMs: 30 })]);
    return (await run(t)).outcome === "done";
  };

  it("focused: the element or a descendant is the active element", async () => {
    expect(await hasState("Box", "focused", "false")).toBe(true);
    (document.getElementById("inner") as HTMLInputElement).focus();
    expect(await hasState("Box", "focused", "true")).toBe(true);
    (document.getElementById("inner") as HTMLInputElement).blur();
    expect(await hasState("Box", "focused", "true")).toBe(false);
  });

  it("disabled, checked, selected, expanded read the property or the aria attribute", async () => {
    expect(await hasState("Btn", "disabled", "true")).toBe(true);
    const both = tool([
      state("two disabled buttons", [part("Btn", [pred("d", stateOf("disabled"), "=", { value: "true" })])], { withinMs: 30 }),
    ]);
    expect((await run(both)).outcome).toBe("done");
    expect(await hasState("Chk", "checked", "true")).toBe(true);
    expect(await hasState("Sel", "selected", "true")).toBe(true);
    expect(await hasState("Exp", "expanded", "true")).toBe(true);
    expect(await hasState("Exp", "expanded", "false")).toBe(true);
    expect(await hasState("Sel", "expanded", "true")).toBe(false);
  });

  it("a pattern takes the first capture group, or the whole match; no match is no value", async () => {
    const ex = (pattern: string) => ({ ...attr("data-t"), pattern });
    const bound = async (pattern: string) => {
      const t = tool([state("tag", [part("Tag", [pred("t", ex(pattern), "=", { var: "0.t" })])], { withinMs: 30 })], {
        returns: [pv("t", "0.t", "result")],
      });
      return run(t);
    };
    expect((await bound("issue-(\\d+)")).values.t).toBe("123");
    expect((await bound("issue-\\d+")).values.t).toBe("issue-123");
    expect((await bound("nope-(\\d+)")).outcome).toBe("not_done");
  });
});

describe("waits", () => {
  it("waits for an element that appears later, and reports a timeout with saw", async () => {
    setTimeout(() => (document.body.innerHTML = `<div data-c="Late" data-v="x"></div>`), 30);
    const t = tool([state("late", [part("Late", [pred("v", attr("data-v"), "=", { value: "x" })])], { withinMs: 500 })]);
    expect((await run(t)).outcome).toBe("done");

    const t2 = tool([state("never", [part("Never")], { withinMs: 30 })]);
    const r = await run(t2);
    expect(r.outcome).toBe("not_done");
    expect(r.failed?.saw).toContain("no Never on the page");
  });

  it("negate waits until there is no match", async () => {
    document.body.innerHTML = `<div data-c="Spinner"></div>`;
    setTimeout(() => (document.body.innerHTML = ""), 30);
    const t = tool([state("no spinner", [part("Spinner")], { negate: true, withinMs: 500 })]);
    expect((await run(t)).outcome).toBe("done");
  });

  it("negate times out while a match remains and says what is still there", async () => {
    document.body.innerHTML = `<div data-c="Spinner" data-s="busy"></div>`;
    const t = tool([state("no spinner", [part("Spinner", [pred("s", attr("data-s"), "=", { value: "busy" })])], { negate: true, withinMs: 30 })]);
    const r = await run(t);
    expect(r.outcome).toBe("not_done");
    expect(r.failed?.saw).toBe("still present: Spinner s=busy");
  });

  it("withinMs bounds the wait (the default is 5000)", async () => {
    const t0 = Date.now();
    await run(tool([state("never", [part("Never")], { withinMs: 60 })]));
    const took = Date.now() - t0;
    expect(took).toBeGreaterThanOrEqual(55);
    expect(took).toBeLessThan(400);
  });

  it("holdMs: it must keep holding", async () => {
    document.body.innerHTML = `<div data-c="Flash"></div>`;
    const t = tool([state("flash", [part("Flash")], { holdMs: 60, withinMs: 200 })]);
    const t0 = Date.now();
    expect((await run(t)).outcome).toBe("done");
    expect(Date.now() - t0).toBeGreaterThanOrEqual(55);

    // It goes away before the hold is over.
    document.body.innerHTML = `<div data-c="Flash"></div>`;
    setTimeout(() => (document.body.innerHTML = ""), 30);
    const r = await run(tool([state("flash", [part("Flash")], { holdMs: 120, withinMs: 150 })]));
    expect(r.outcome).toBe("not_done");
    expect(r.failed?.saw).toContain("it held, but not for 120ms");
  });

  it("afterMs: not before that", async () => {
    document.body.innerHTML = `<div data-c="Ready"></div>`;
    const t0 = Date.now();
    const r = await run(tool([state("ready", [part("Ready")], { afterMs: 80 })]));
    expect(r.outcome).toBe("done");
    expect(Date.now() - t0).toBeGreaterThanOrEqual(75);
  });

  it("an aborted call stops waiting", async () => {
    const ac = new AbortController();
    setTimeout(() => ac.abort(), 20);
    const t0 = Date.now();
    const r = await run(tool([state("never", [part("Never")])]), {}, { signal: ac.signal });
    expect(Date.now() - t0).toBeLessThan(500);
    expect(r.failed?.saw).toContain("aborted");
  });
});

describe("at / navigate", () => {
  it("waits for the route, and binds from route and query extractors", async () => {
    history.pushState({}, "", "/issue/WEB-90?tab=activity");
    const preds = [
      pred("issue", { kind: "route", path: "issue" }, "=", { var: "0.issue" }),
      pred("tab", { kind: "query", path: "tab" }, "=", { var: "0.tab" }),
    ];
    const t = tool([{ op: "at", label: "issue page", route: "/issue/:issue", preds }], {
      returns: [pv("issue", "0.issue", "read"), pv("tab", "0.tab", "read")],
    });
    expect((await run(t)).values).toEqual({ issue: "WEB-90", tab: "activity" });

    // A key the URL doesn't carry reads as "" (a value), so [q=] can match.
    const q = tool([{ op: "observe", kind: "navigate", route: "/issue/:issue", preds: [pred("q", { kind: "query", path: "q" }, "=", { value: "" })] }]);
    expect((await run(q)).outcome).toBe("done");
    // ...but it is not a candidate to bind.
    const b = tool([{ op: "at", route: "/issue/:issue", withinMs: 30, preds: [pred("q", { kind: "query", path: "q" }, "=", { var: "0.q" })] }]);
    expect((await run(b)).outcome).toBe("not_done");
  });

  it("fails with the path it saw when the route never matches", async () => {
    history.pushState({}, "", "/other");
    const r = await run(tool([{ op: "at", label: "issue page", route: "/issue/:id", withinMs: 30 }]));
    expect(r.failed?.saw).toBe("the path is /other");
  });

  it("a route pred that doesn't match keeps the step waiting", async () => {
    history.pushState({}, "", "/issue/WEB-1");
    const t = tool([{ op: "at", route: "/issue/:issue", withinMs: 30, preds: [pred("issue", { kind: "route", path: "issue" }, "=", { value: "WEB-2" })] }]);
    expect((await run(t)).outcome).toBe("not_done");
  });
});

describe("enter / leave", () => {
  const step = (op: "enter" | "leave", binds: PStep["binds"]): PStep => ({ op, binds });

  it("enter copies from a bound variable, else from a templated value", async () => {
    const t = tool(
      [
        step("enter", [bind("1.id", "0.id"), bind("1.tag", "0.nope", "v-{{0.id}}"), bind("1.skip", "0.nope")]),
      ],
      { params: [pv("id", "0.id")], returns: [pv("a", "1.id"), pv("b", "1.tag"), pv("c", "1.skip")] },
    );
    expect((await run(t, { id: "7" })).values).toEqual({ a: "7", b: "v-7" });
  });

  it("leave: unbound from is skipped, unbound to takes from, equal passes", async () => {
    // 1.y and 1.z come from the call (bound by enter); 1.x is never bound, so it is skipped.
    const full = tool(
      [
        step("enter", [bind("1.y", undefined, "why"), bind("1.z", "0.z")]),
        step("leave", [bind("0.x", "1.x"), bind("0.y", "1.y"), bind("0.z", "1.z")]),
      ],
      { params: [pv("z", "0.z")], returns: [pv("x", "0.x"), pv("y", "0.y"), pv("z", "0.z")] },
    );
    const r = await run(full, { z: "zed" });
    expect(r.outcome).toBe("done");
    expect(r.values).toEqual({ y: "why", z: "zed" });
  });

  it("leave fails when both are bound and differ, with want and saw", async () => {
    const t = tool(
      [step("enter", [bind("1.v", undefined, "High")]), { ...step("leave", [bind("0.v", "1.v")]), label: "the call ends" }],
      { params: [pv("value", "0.v")] },
    );
    const r = await run(t, { value: "Urgent" });
    expect(r.outcome).toBe("not_done");
    expect(r.failed).toEqual({ step: "the call ends", want: "value = Urgent", saw: "1.v = High" });
  });
});

describe("act", () => {
  it("click, input, focus, blur, hover and submit", async () => {
    document.body.innerHTML = `
      <form data-c="Form"><input data-c="Field"><button data-c="Go" type="submit">Go</button></form>
      <div data-c="Hov"></div>`;
    const seen: string[] = [];
    const field = document.querySelector("input")!;
    document.querySelector("form")!.addEventListener("submit", (e) => {
      e.preventDefault();
      seen.push("submit:" + field.value);
    });
    document.querySelector("button")!.addEventListener("click", (e) => {
      e.preventDefault();
      seen.push("click");
    });
    const hov = document.querySelector('[data-c="Hov"]')!;
    for (const ev of ["pointerover", "mouseover", "pointerenter", "mouseenter"]) hov.addEventListener(ev, () => seen.push(ev));
    field.addEventListener("focus", () => seen.push("focus"));
    field.addEventListener("blur", () => seen.push("blur"));

    const t = tool(
      [
        act("focus", "focus", [part("Field")]),
        act("input", "type", [part("Field")], { value: "hi {{0.who}}" }),
        act("blur", "blur", [part("Field")]),
        act("hover", "hover", [part("Hov")]),
        act("click", "click", [part("Go")]),
        act("submit", "submit", [part("Field")]),
      ],
      { params: [pv("who", "0.who")] },
    );
    const r = await run(t, { who: "bob" });
    expect(r.outcome).toBe("done");
    expect(field.value).toBe("hi bob");
    expect(seen).toEqual(expect.arrayContaining(["focus", "blur", "pointerover", "mouseover", "pointerenter", "mouseenter", "click", "submit:hi bob"]));
  });

  it("key presses a chord in the target (focusing it) or the focused element; ControlOrMeta follows the platform", async () => {
    document.body.innerHTML = `<textarea data-c="Box"></textarea><button id="b">b</button>`;
    const box = document.querySelector("textarea")!;
    // Snapshot at dispatch: a finished event no longer reports its target.
    const events: { type: string; key: string; metaKey: boolean; ctrlKey: boolean; shiftKey: boolean; altKey: boolean; target: EventTarget | null }[] = [];
    const record = (e: Event) => {
      const k = e as KeyboardEvent;
      events.push({ type: k.type, key: k.key, metaKey: k.metaKey, ctrlKey: k.ctrlKey, shiftKey: k.shiftKey, altKey: k.altKey, target: k.target });
    };
    document.addEventListener("keydown", record);
    document.addEventListener("keyup", record);
    const platform = (p: string) => Object.defineProperty(navigator, "platform", { value: p, configurable: true });

    platform("MacIntel");
    const chord = (key: string, inQuery = true): PStep => ({ op: "act", kind: "key", key, label: key, ...(inQuery ? { in: query([part("Box")]) } : {}) });
    await run(tool([chord("ControlOrMeta+Enter")]));
    expect(document.activeElement).toBe(box);
    expect(events.map((e) => [e.type, e.key, e.metaKey, e.ctrlKey])).toEqual([
      ["keydown", "Enter", true, false],
      ["keyup", "Enter", true, false],
    ]);

    events.length = 0;
    platform("Linux x86_64");
    await run(tool([chord("ControlOrMeta+Shift+k")]));
    expect(events[0]).toMatchObject({ key: "k", ctrlKey: true, metaKey: false, shiftKey: true, altKey: false });

    events.length = 0;
    (document.getElementById("b") as HTMLElement).focus();
    await run(tool([chord("Alt+Escape", false)]));
    expect(events[0]!.target).toBe(document.getElementById("b"));
    expect(events[0]).toMatchObject({ key: "Escape", altKey: true });

    events.length = 0;
    await run(tool([chord("Control++", false)]));
    expect(events[0]).toMatchObject({ key: "+", ctrlKey: true });

    const bad = await run(tool([chord("Hyper+x", false)]));
    expect(bad.failed?.saw).toContain('unknown key modifier "Hyper"');
  });

  it("the target must exist: waits for it, then fails listing what is there", async () => {
    document.body.innerHTML = `<div data-c="Picker"><div data-c="Opt" data-label="Urgent" aria-checked="true"></div><div data-c="Opt" data-label="High" aria-checked="false"></div></div>`;
    const optQuery = [
      part("Picker"),
      part("Opt", [pred("label", attr("data-label"), "=", { value: "Low" }), pred("checked", stateOf("checked"), "=", { value: "false" })]),
    ];
    const r = await run(tool([act("click", "click the option $label", optQuery, { withinMs: 30 })]));
    expect(r.outcome).toBe("not_done");
    expect(r.failed?.saw).toBe("Opt label=Urgent checked=true; Opt label=High checked=false");
  });

  it("names the deepest ancestor that matched when the last part has no elements", async () => {
    document.body.innerHTML = `<div data-c="Picker"></div>`;
    const r = await run(tool([state("opt", [part("Picker"), part("Opt")], { withinMs: 30 })]));
    expect(r.failed?.saw).toBe("no Opt on the page; the deepest ancestor that matched is Picker");
    const r2 = await run(tool([state("opt", [part("Menu"), part("Picker"), part("Opt")], { withinMs: 30 })]));
    expect(r2.failed?.saw).toBe("no Opt on the page; none of its ancestors matched either (starting at Menu)");
  });

  it("lists at most 8 elements", async () => {
    document.body.innerHTML = Array.from({ length: 11 }, (_, i) => `<div data-c="Opt" data-n="${i}"></div>`).join("");
    const r = await run(tool([state("opt", [part("Opt", [pred("n", attr("data-n"), "=", { value: "x" })])], { withinMs: 20 })]));
    expect(r.failed?.saw.split("; ")).toHaveLength(8);
    expect(r.failed?.saw).toContain("(+3 more)");
  });
});

describe("labels in failures", () => {
  it("substitutes bound variables into want, keeping the raw label in step", async () => {
    document.body.innerHTML = `<div data-c="Opt" data-label="Urgent"></div>`;
    const t = tool(
      [
        state("an option $label", [part("Opt", [pred("label", attr("data-label"), "=", { var: "0.label" })])]),
        state("$label is checked", [part("Opt", [pred("label", attr("data-label"), "=", { var: "0.label" }), pred("checked", stateOf("checked"), "=", { value: "true" })])], { withinMs: 20 }),
      ],
    );
    const r = await run(t);
    expect(r.failed).toMatchObject({ step: "$label is checked", want: "Urgent is checked" });
    expect(r.message).toContain("Urgent is checked");
  });
});

describe("logging", () => {
  it("logs one [sightkick] line per step", async () => {
    document.body.innerHTML = `<div data-c="A"></div>`;
    const info = vi.spyOn(console, "info").mockImplementation(() => undefined);
    await (await import("../src/procedure.js")).runProcedure(tool([state("an A", [part("A")]), state("a B", [part("B")], { withinMs: 10 })]), {}, { pollMs: 5, settleMs: 0 });
    const lines = info.mock.calls.map((c) => String(c[0]));
    expect(lines).toHaveLength(2);
    expect(lines[0]).toMatch(/^\[sightkick\] t step 1\/2 ok: an A/);
    expect(lines[1]).toMatch(/^\[sightkick\] t step 2\/2 FAILED: a B/);
    await sleep(0);
  });
});
