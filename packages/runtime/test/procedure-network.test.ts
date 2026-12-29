import { describe, it, expect, beforeEach, vi } from "vitest";
import type { PExpr, PPred, PRequest, PStep } from "../src/ir.js";
import { exchanges, installNetworkObserver, networkMark, resetNetworkLog } from "../src/network.js";
import { act, attr, part, pred, pv, query, run, sleep, state, tool } from "./procedure-helpers.js";

type Handler = (url: string, init?: RequestInit) => Promise<Response> | Response;

/** Replace window.fetch with a stub, then observe it the way boot does. */
function stubFetch(handler: Handler) {
  const stub = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => handler(String(input), init));
  (window as unknown as { fetch: unknown }).fetch = stub;
  resetNetworkLog();
  installNetworkObserver();
  return stub;
}

const json = (body: unknown, status = 200, headers: Record<string, string> = {}) =>
  new Response(JSON.stringify(body), { status, headers: { "content-type": "application/json", ...headers } });

const patchReq: PRequest = { name: "UpdateIssue", method: "patch", route: "/api/issues/:id" };
const jsonPath = (from: string, path: string) => ({ kind: "json" as const, from, path });
const eq = (extractor: PPred["extractor"], o: { var?: string; value?: string }): PPred => ({ extractor, op: "=", ...o });

const response = (extra: Partial<PStep> = {}): PStep => ({
  op: "observe",
  kind: "response",
  label: "the update is answered",
  request: patchReq,
  ...extra,
});

/** A page whose buttons call the app's API the way a framework would. */
function mount(onClick: Record<string, () => unknown>) {
  document.body.innerHTML = `
    <button data-c="Save">Save</button>
    <button data-c="Other">Other</button>
    <button data-c="Noop">Noop</button>`;
  const click = (name: string, fn: () => unknown) =>
    document.querySelector(`[data-c="${name}"]`)!.addEventListener("click", () => void fn());
  for (const [n, fn] of Object.entries(onClick)) click(n, fn);
}

beforeEach(() => {
  document.body.innerHTML = "";
  vi.restoreAllMocks();
});

describe("network observer", () => {
  it("is transparent: same promise result, same errors, the response body still readable", async () => {
    const stub = stubFetch(() => json({ ok: 1 }, 201));
    const rsp = await window.fetch("/api/x?y=1", { method: "post", body: "payload", headers: { "X-Trace": "t1" } });
    expect(stub).toHaveBeenCalledOnce();
    expect(rsp.status).toBe(201);
    expect(await rsp.json()).toEqual({ ok: 1 });
    await sleep(5);
    const [ex] = exchanges();
    expect(ex).toMatchObject({ method: "POST", path: "/api/x", status: 201, reqBody: "payload", rspBody: '{"ok":1}' });
    expect(ex!.url).toMatch(/\/api\/x\?y=1$/);
    expect(ex!.reqHeaders).toEqual({ "x-trace": "t1" });
    expect(ex!.rspHeaders["content-type"]).toBe("application/json");
    expect(ex!.end).toBeGreaterThanOrEqual(ex!.start);

    stubFetch(() => {
      throw new TypeError("boom");
    });
    await expect(window.fetch("/api/fail")).rejects.toThrow("boom");
    expect(exchanges()[0]).toMatchObject({ failed: true, path: "/api/fail" });
  });

  it("wraps once however often it installs, and keeps one shared log", () => {
    stubFetch(() => json({}));
    const wrapped = window.fetch;
    installNetworkObserver();
    installNetworkObserver();
    expect(window.fetch).toBe(wrapped);
  });

  it("keeps a bounded buffer", async () => {
    stubFetch(() => json({}));
    for (let i = 0; i < 520; i++) void window.fetch(`/api/${i}`);
    await sleep(20);
    const log = exchanges();
    expect(log).toHaveLength(500);
    expect(log[0]!.path).toBe("/api/20");
    expect(log[499]!.path).toBe("/api/519");
  });

  it("records XMLHttpRequest exchanges (text responses)", async () => {
    const proto = XMLHttpRequest.prototype;
    const realSend = proto.send;
    // The environment has no network: stand in for the transport only, then observe.
    proto.send = function (this: XMLHttpRequest) {
      Object.defineProperty(this, "status", { value: 202, configurable: true });
      Object.defineProperty(this, "responseText", { value: '{"id":"x1"}', configurable: true });
      this.getAllResponseHeaders = () => "Content-Type: application/json\r\nX-Req: 9";
      queueMicrotask(() => this.dispatchEvent(new Event("loadend")));
    };
    try {
      resetNetworkLog();
      installNetworkObserver();
      const xhr = new XMLHttpRequest();
      xhr.open("PUT", "/api/things/1");
      xhr.setRequestHeader("X-Kind", "k");
      xhr.send('{"a":1}');
      await sleep(5);
      expect(exchanges()[0]).toMatchObject({
        method: "PUT",
        path: "/api/things/1",
        status: 202,
        reqBody: '{"a":1}',
        rspBody: '{"id":"x1"}',
        reqHeaders: { "x-kind": "k" },
        rspHeaders: { "content-type": "application/json", "x-req": "9" },
      });
      expect(exchanges()[0]!.end).toBeDefined();
    } finally {
      // Restore the stand-in only; the observer's own wrapper is gone with it.
      proto.send = realSend;
    }
  });
});

describe("observe response", () => {
  const updated = [
    eq({ kind: "status" }, { value: "200" }),
    eq(jsonPath("req.body", "priority"), { value: "{{0.label}}" }),
    eq(jsonPath("rsp.body", "id"), { var: "0.id" }),
    eq({ kind: "header", from: "rsp.headers", path: "X-Request-Id" }, { var: "0.rid" }),
    eq({ kind: "route", path: "id" }, { var: "0.issue" }),
  ];

  it("matches a recorded fetch, binds from rsp.body, compares status and req.body", async () => {
    stubFetch((url) => json({ id: "WEB-90", priority: "Urgent" }, 200, { "X-Request-Id": "r-1" }));
    mount({
      Save: () =>
        window.fetch("/api/issues/WEB-90?x=1", { method: "PATCH", body: JSON.stringify({ priority: "Urgent" }) }),
    });
    const t = tool([act("click", "click Save", [part("Save")]), response({ preds: updated })], {
      params: [pv("value", "0.label")],
      returns: [pv("id", "0.id", "result"), pv("rid", "0.rid", "result"), pv("issue", "0.issue", "result")],
    });
    const r = await run(t, { value: "Urgent" });
    expect(r.outcome).toBe("done");
    expect(r.values).toEqual({ id: "WEB-90", rid: "r-1", issue: "WEB-90" });
  });

  it("json: dotted paths index arrays, objects stay JSON, numbers and booleans stringify", async () => {
    stubFetch(() => json({ a: [{ n: 7 }, { ok: true }], o: { k: 1 } }));
    mount({ Save: () => window.fetch("/api/issues/1", { method: "PATCH" }) });
    const read = (path: string, v: string) => eq(jsonPath("rsp.body", path), { var: v });
    // a.9 does not exist: no value, so the exchange doesn't match.
    const missing = tool([act("click", "save", [part("Save")]), response({ withinMs: 40, preds: [read("a.9", "0.none")] })]);
    expect((await run(missing)).outcome).toBe("unknown");

    const t2 = tool(
      [act("click", "save", [part("Save")]), response({ preds: [read("a.0.n", "0.n"), read("a.1.ok", "0.ok"), read("o", "0.o")] })],
      { returns: [pv("n", "0.n"), pv("ok", "0.ok"), pv("o", "0.o")] },
    );
    expect((await run(t2)).values).toEqual({ n: "7", ok: "true", o: '{"k":1}' });
  });

  it("an empty json path is the whole body text; a header name is case-insensitive", async () => {
    stubFetch(() => new Response("plain text", { status: 200, headers: { "X-Mixed-Case": "v" } }));
    mount({ Save: () => window.fetch("/api/issues/1", { method: "PATCH" }) });
    const t = tool(
      [
        act("click", "save", [part("Save")]),
        response({ preds: [eq(jsonPath("rsp.body", ""), { var: "0.body" }), eq({ kind: "header", from: "rsp.headers", path: "x-MIXED-case" }, { var: "0.h" })] }),
      ],
      { returns: [pv("body", "0.body"), pv("h", "0.h")] },
    );
    expect((await run(t)).values).toEqual({ body: "plain text", h: "v" });
  });

  it("only an exchange that started after the last act counts, and each matches one step", async () => {
    stubFetch(() => json({ id: "old" }));
    // An earlier request, before the tool starts.
    await window.fetch("/api/issues/OLD", { method: "PATCH" });
    mount({ Save: () => window.fetch("/api/issues/NEW", { method: "PATCH" }) });
    const t = tool([response({ withinMs: 40, preds: [eq({ kind: "route", path: "id" }, { var: "0.issue" })] })]);
    expect((await run(t)).outcome).toBe("not_done"); // before any act: since the tool started

    const after = tool(
      [act("click", "save", [part("Save")]), response({ preds: [eq({ kind: "route", path: "id" }, { var: "0.issue" })] })],
      { returns: [pv("issue", "0.issue")] },
    );
    expect((await run(after)).values).toEqual({ issue: "NEW" });

    // Two observe steps for one exchange: the second finds nothing (already matched).
    const twice = tool([act("click", "save", [part("Save")]), response({}), response({ label: "again", withinMs: 40 })]);
    const r = await run(twice);
    expect(r.failed?.step).toBe("again");
    // A second act moves the mark past the first one's requests.
    const acts = tool([act("click", "save", [part("Save")]), act("click", "save", [part("Save")]), response({}), response({ label: "again", withinMs: 40 })]);
    expect((await run(acts)).failed?.step).toBe("again");
  });

  it("a response waits for completion; a request step needs only the start", async () => {
    let finish!: (r: Response) => void;
    stubFetch(() => new Promise<Response>((res) => (finish = res)));
    mount({ Save: () => window.fetch("/api/issues/7", { method: "PATCH", body: "{}" }) });
    const resp = tool([act("click", "save", [part("Save")]), response({ withinMs: 50 })]);
    const pending = run(resp);
    const r = await pending;
    expect(r.outcome).toBe("unknown"); // a PATCH started, and the response never came
    expect(r.failed?.saw).toBe("PATCH /api/issues/7 pending");

    const req = tool([act("click", "save", [part("Save")]), { ...response({ withinMs: 50 }), kind: "request" }]);
    expect((await run(req)).outcome).toBe("done");
    finish(json({}));
  });

  it("a check that fails after the server confirmed the write is done, with what didn't hold", async () => {
    stubFetch(() => json({ id: "WEB-9" }, 200));
    mount({ Save: () => window.fetch("/api/issues/9", { method: "PATCH", body: "{}" }) });
    const t = tool([
      act("click", "save", [part("Save")]),
      response({}),
      state("the row shows it", [part("Missing")], { withinMs: 40 }),
    ]);
    const r = await run(t);
    expect(r.outcome).toBe("done");
    expect(r.failed?.step).toBe("the row shows it");
    expect(r.message).toMatch(/^.* was saved \(the update is answered\), but then /);
  });

  it("method matching is case-insensitive and an empty method matches any", async () => {
    stubFetch(() => json({}));
    mount({ Save: () => window.fetch("/api/issues/1", { method: "DELETE" }) });
    const any = tool([act("click", "save", [part("Save")]), response({ request: { name: "r", route: "/api/**" } })]);
    expect((await run(any)).outcome).toBe("done");
    const wrong = tool([act("click", "save", [part("Save")]), response({ request: { ...patchReq, method: "get" }, withinMs: 40 })]);
    expect((await run(wrong)).outcome).toBe("unknown");
  });

  it("a request route may carry an origin; the exchange's origin and query are ignored", async () => {
    stubFetch(() => json({}));
    mount({ Save: () => window.fetch("http://other.test/api/issues/1?a=b", { method: "PATCH" }) });
    const t = tool([act("click", "save", [part("Save")]), response({ request: { ...patchReq, route: "https://api.test/api/issues/:id?x" } })]);
    expect((await run(t)).outcome).toBe("done");
  });
});

describe("outcomes", () => {
  const failingState = state("never", [part("Never")], { withinMs: 20 });

  it("not_done when a step fails before any act", async () => {
    stubFetch(() => json({}));
    await window.fetch("/api/x", { method: "POST" }); // before the tool: irrelevant
    const r = await run(tool([failingState]));
    expect(r.outcome).toBe("not_done");
    expect(r.message).not.toContain("saved");
  });

  it("not_done after acts when no write request started since the first act", async () => {
    stubFetch(() => json({}));
    mount({ Save: () => window.fetch("/api/issues/1"), Other: () => window.fetch("/api/issues/1", { method: "HEAD" }) });
    const r = await run(tool([act("click", "save", [part("Save")]), act("click", "other", [part("Other")]), failingState]));
    expect(r.outcome).toBe("not_done");
  });

  it.each(["POST", "PUT", "PATCH", "DELETE"])("unknown when a %s began after the first act and a later step fails", async (method) => {
    stubFetch(() => json({}));
    mount({ Save: () => window.fetch("/api/issues/1", { method }) });
    const r = await run(tool([act("click", "save", [part("Save")]), failingState]));
    expect(r.outcome).toBe("unknown");
    expect(r.message).toContain("may have been saved");
  });

  it("done leaves no failed or message", async () => {
    document.body.innerHTML = `<div data-c="A"></div>`;
    const r = await run(tool([state("a", [part("A")])]));
    expect(r).toEqual({ outcome: "done", tool: "t", values: {}, page: { path: location.pathname } });
  });

  it("saw lists the exchanges since the last act, when a response never matches", async () => {
    stubFetch((url) => (url.includes("/other") ? json({}, 500) : json({ id: "zzz" })));
    mount({
      Save: () => Promise.all([window.fetch("/api/issues/1", { method: "PATCH" }), window.fetch("/api/other", { method: "GET" })]),
    });
    const t = tool([
      act("click", "save", [part("Save")]),
      response({ withinMs: 50, preds: [eq(jsonPath("rsp.body", "id"), { value: "wanted" })] }),
    ]);
    const r = await run(t);
    expect(r.outcome).toBe("unknown");
    expect(r.failed?.saw).toBe("PATCH /api/issues/1 200 (matches, but its conditions were not met); GET /api/other 500");
  });
});

describe("where and fields", () => {
  const W = (text: string): PExpr => ({ kind: "word", text });
  const V = (text: string): PExpr => ({ kind: "var", text });
  const N = (num: number): PExpr => ({ kind: "num", num });
  const B = (text: string, l: PExpr, r: PExpr): PExpr => ({ kind: "bin", text, args: [l, r] });

  beforeEach(() => {
    document.body.innerHTML = `
      <div data-c="Row" data-id="WEB-1" data-next="WEB-1"></div>
      <div data-c="Row" data-id="WEB-2" data-next="WEB-3"></div>`;
  });

  const rowPreds = [pred("id", attr("data-id"), "=", { var: "0.id" }), pred("next", attr("data-next"), "=", { var: "0.next" })];

  it("holds for the first candidate whose preds and where hold together", async () => {
    const t = tool([state("a row that moves on", [part("Row", rowPreds)], { where: B("!=", V("0.next"), V("0.id")) })], {
      returns: [pv("id", "0.id", "read"), pv("next", "0.next", "read")],
    });
    expect((await run(t)).values).toEqual({ id: "WEB-2", next: "WEB-3" });
  });

  it("a false where with no candidate left times out, saying why with the last candidate's bindings", async () => {
    document.body.innerHTML = `<div data-c="Row" data-id="WEB-3" data-next="WEB-3"></div>`;
    const t = tool([state("a row that moves on", [part("Row", rowPreds)], { where: B("!=", V("0.next"), V("0.id")), withinMs: 30 })]);
    const r = await run(t);
    expect(r.outcome).toBe("not_done");
    expect(r.failed?.saw).toBe("where: $next != $id with next=WEB-3, id=WEB-3");
  });

  it("an unbound variable in where fails the candidate (and says so)", async () => {
    const t = tool([state("row", [part("Row")], { where: B("==", V("0.nope"), N(1)), withinMs: 30 })]);
    expect((await run(t)).failed?.saw).toBe("where: $nope == 1 ($nope is not bound)");
  });

  it("on at: judged after the route and preds match", async () => {
    history.pushState({}, "", "/issue/WEB-5");
    const step = (id: string): PStep => ({
      op: "at",
      route: "/issue/:issue",
      withinMs: 30,
      preds: [eq({ kind: "route", path: "issue" }, { var: "0.issue" })],
      where: B("==", V("0.issue"), { kind: "str", text: id }),
    });
    expect((await run(tool([step("WEB-5")]))).outcome).toBe("done");
    expect((await run(tool([step("WEB-6")]))).failed?.saw).toBe("where: $issue == \"WEB-6\" with issue=WEB-5");
  });

  it("on a request, a bare word naming a field reads that field of the exchange", async () => {
    let n = 0;
    stubFetch(() => json({ n: ++n }, n === 1 ? 500 : 200));
    mount({ Save: async () => { await window.fetch("/api/issues/1", { method: "PATCH" }); await window.fetch("/api/issues/1", { method: "PATCH" }); } });
    const t = tool(
      [
        act("click", "save", [part("Save")]),
        response({
          fields: { status: { kind: "status" }, n: jsonPath("rsp.body", "n") },
          preds: [eq(jsonPath("rsp.body", "n"), { var: "0.n" })],
          where: B("<", W("status"), N(300)),
        }),
      ],
      { returns: [pv("n", "0.n", "result")] },
    );
    // The first exchange (500) is rejected by where; the second matches.
    expect((await run(t)).values).toEqual({ n: "2" });

    const never = tool([
      act("click", "save", [part("Save")]),
      response({ withinMs: 60, fields: { status: { kind: "status" } }, where: B("==", W("status"), N(418)) }),
    ]);
    expect((await run(never)).failed?.saw).toContain("where: status == 418 with status=200");
  });
});

describe("list, span and without", () => {
  const N = (num: number): PExpr => ({ kind: "num", num });
  const V = (text: string): PExpr => ({ kind: "var", text });
  const call = (text: string, ...args: PExpr[]): PExpr => ({ kind: "call", text, args });
  const chips = (vals: string[]) =>
    (document.body.innerHTML = vals.map((v) => `<span data-c="Chip" data-val="${v}" data-kind="${v === "x" ? "" : "k"}"></span>`).join(""));
  const list = (extra: Partial<PStep> = {}): PStep => ({
    op: "list",
    label: "the chips",
    query: query([part("Chip")]),
    extractor: attr("data-val"),
    var: "0.xs",
    ...extra,
  });

  it("reads every match in document order, skipping absent values, and reports a list as an array", async () => {
    chips(["b", "a", "c"]);
    document.body.insertAdjacentHTML("beforeend", `<span data-c="Chip"></span>`);
    const t = tool([list()], { returns: [pv("xs", "0.xs", "result")] });
    expect((await run(t)).values).toEqual({ xs: ["b", "a", "c"] });
  });

  it("an empty list is a value, and holds at once", async () => {
    document.body.innerHTML = "";
    const t0 = Date.now();
    const r = await run(tool([list()], { returns: [pv("xs", "0.xs", "result")] }));
    expect(r.values).toEqual({ xs: [] });
    expect(Date.now() - t0).toBeLessThan(200);
  });

  it("preds filter but never bind inside a list", async () => {
    chips(["a", "b", "x"]);
    const kinded = (v?: string) => ({ query: query([part("Chip", [pred("kind", attr("data-kind"), "=", { var: "0.k" })])]), ...(v ? {} : {}) });
    // 0.k is unbound: the pred can't be compared, so nothing is read (and nothing is bound).
    const r = await run(tool([list(kinded())], { returns: [pv("xs", "0.xs"), pv("k", "0.k")] }));
    expect(r.values).toEqual({ xs: [] });
    // Bound: it filters.
    const t = tool([list(kinded())], { params: [pv("k", "0.k")], returns: [pv("xs", "0.xs")] });
    expect((await run(t, { k: "k" })).values).toEqual({ xs: ["a", "b"] });
  });

  it("with where, polls until it holds over the freshly read list", async () => {
    chips(["a"]);
    setTimeout(() => chips(["a", "b", "c"]), 30);
    const t = tool([list({ where: { kind: "bin", text: "==", args: [call("count", V("0.xs")), N(3)] }, withinMs: 500 })], { returns: [pv("xs", "0.xs")] });
    expect((await run(t)).values).toEqual({ xs: ["a", "b", "c"] });

    chips(["a"]);
    const f = await run(tool([list({ where: { kind: "bin", text: "==", args: [call("count", V("0.xs")), N(3)] }, withinMs: 30 })]));
    expect(f.failed?.saw).toBe("where: count($xs) == 3 with xs=[a]");
  });

  it("a list variable renders joined with ', ' in templates and labels", async () => {
    chips(["a", "b"]);
    document.body.insertAdjacentHTML("beforeend", `<div data-c="Out" data-t="a, b"></div>`);
    const t = tool([
      list(),
      state("shows $xs", [part("Out", [pred("t", attr("data-t"), "=", { value: "{{0.xs}}" })])], { withinMs: 30 }),
      state("never $xs", [part("Never")], { withinMs: 20 }),
    ]);
    const r = await run(t);
    expect(r.failed).toMatchObject({ step: "never $xs", want: "never a, b" });
  });

  it("without fails if a matching exchange began after the span, naming it; passes otherwise", async () => {
    stubFetch(() => json({}, 201));
    mount({ Save: () => window.fetch("/api/issues/1", { method: "PATCH" }), Other: () => window.fetch("/api/other", { method: "POST" }) });
    const without = (extra: Partial<PStep> = {}): PStep => ({ op: "without", kind: "response", span: "s1", label: "an update", request: patchReq, ...extra });
    const span: PStep = { op: "span", span: "s1" };

    // Nothing matching during the span.
    const ok = tool([span, act("click", "other", [part("Other")]), without()]);
    expect((await run(ok)).outcome).toBe("done");

    // A request before the span doesn't count.
    await window.fetch("/api/issues/0", { method: "PATCH" });
    await sleep(5);
    expect((await run(tool([span, without()]))).outcome).toBe("done");

    const bad = tool([span, act("click", "save", [part("Save")]), without({ label: "update of $issue" })]);
    const r = await run(bad);
    expect(r.outcome).toBe("unknown");
    expect(r.failed).toEqual({ step: "update of $issue", want: "no update of $issue during the span", saw: "PATCH /api/issues/1 201" });
  });

  it("without honours preds and where, and for a response needs the exchange to have completed", async () => {
    let finish!: (r: Response) => void;
    stubFetch(() => new Promise<Response>((res) => (finish = res)));
    mount({ Save: () => window.fetch("/api/issues/1", { method: "PATCH" }) });
    const t = tool([{ op: "span", span: "s" }, act("click", "save", [part("Save")]), { op: "without", kind: "response", span: "s", request: patchReq }]);
    expect((await run(t)).outcome).toBe("done"); // still pending: not a response yet
    const asRequest = tool([{ op: "span", span: "s" }, act("click", "save", [part("Save")]), { op: "without", kind: "request", span: "s", request: patchReq }]);
    expect((await run(asRequest)).outcome).toBe("unknown");
    finish(json({}, 200));
    await sleep(5);
    const filtered = tool([
      { op: "span", span: "s" },
      act("click", "save", [part("Save")]),
      { op: "without", kind: "request", span: "s", request: patchReq, preds: [eq({ kind: "status" }, { value: "999" })] },
    ]);
    expect((await run(filtered)).outcome).toBe("done");
  });

  it("without an unknown span fails", async () => {
    const r = await run(tool([{ op: "without", kind: "request", span: "nope", request: patchReq }]));
    expect(r.failed?.saw).toBe('there is no span "nope"');
  });
});

describe("network marks", () => {
  it("order exchanges by start", async () => {
    stubFetch(() => json({}));
    const m = networkMark();
    void window.fetch("/a");
    void window.fetch("/b");
    expect(exchanges().filter((e) => e.seq > m).map((e) => e.path)).toEqual(["/a", "/b"]);
  });
});

describe("installation", () => {
  it("autoboot observes the network as soon as it is evaluated", async () => {
    (window as unknown as { fetch: unknown }).fetch = async () => json({});
    await import("../src/autoboot.js?fresh");
    expect((window.fetch as unknown as Record<symbol, unknown>)[Symbol.for("sightkick.net.wrapped")]).toBe(true);
  });
});
