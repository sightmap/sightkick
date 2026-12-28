import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import { boot as bootRuntime, type BootOptions, type SightkickGlobal } from "../src/boot.js";
import { ensureModelContext, type ModelContext } from "../src/webmcp.js";
import type { IR, Tool } from "../src/ir.js";
import { act, attr, part, pred, pv, state, tool } from "./procedure-helpers.js";

// Registration through document.modelContext: tools with an `offered` gate,
// the diff on a path change, and a procedure tool next to an old step tool.

// boot() follows the real location with listeners it can't remove, so an api from
// an earlier test would keep registering into later tests' contexts: retire each.
const booted: SightkickGlobal[] = [];
const boot = (ir: IR, opts?: BootOptions) => {
  const api = bootRuntime(ir, opts);
  booted.push(api);
  return api;
};
afterEach(() => {
  for (const api of booted.splice(0)) {
    api.ir = null;
    api.refresh();
  }
});

const settle = () => new Promise((r) => setTimeout(r, 0));

function oldTool(name: string, extra: Partial<Tool> = {}): Tool {
  return {
    name,
    mode: "live",
    inputSchema: { type: "object", properties: { text: { type: "string" } }, required: ["text"] },
    steps: [
      { op: "fill", query: { parts: [{ locators: ["#in"] }] }, value: "{{text}}" },
      { op: "click", query: { parts: [{ locators: ["#go"] }] } },
    ],
    returns: { kind: "value", query: { parts: [{ locators: ["#out"] }] }, extractor: { kind: "text" } },
    ...extra,
  };
}

function procTool(name: string, offered: string | undefined, extra: Partial<Tool> = {}): Tool {
  return {
    ...tool([state("an A", [part("A", [pred("v", attr("data-v"), "=", { var: "0.v" })])])], {
      name,
      returns: [pv("v", "0.v", "result")],
    }),
    ...(offered ? { offered: { view: "V", route: offered } } : {}),
    ...extra,
  };
}

/** The ModelContext with registerTool counted and every abort observed. */
function spyContext() {
  const ctx = ensureModelContext() as ModelContext;
  const registered: string[] = [];
  const aborted: string[] = [];
  const real = ctx.registerTool.bind(ctx);
  ctx.registerTool = (def, options) => {
    if (META.has(def.name)) return real(def, options);
    registered.push(def.name);
    options?.signal?.addEventListener("abort", () => aborted.push(def.name));
    return real(def, options);
  };
  return { ctx, registered, aborted };
}

const META = new Set(["exec_actions", "get_fragments"]);
const names = async (ctx: ModelContext) => (await ctx.getTools()).map((t) => t.name).filter((n) => !META.has(n)).sort();

beforeEach(() => {
  document.body.innerHTML = "";
  delete (document as unknown as { modelContext?: unknown }).modelContext;
  history.pushState({}, "", "/");
  vi.spyOn(console, "info").mockImplementation(() => undefined);
});

describe("registration", () => {
  it("registers a tool with `offered` only while the path matches its route", async () => {
    const ir: IR = { version: 1, name: "t", views: [], tools: [procTool("on_issue", "/issue/:id"), procTool("everywhere", undefined)] };
    const { ctx } = spyContext();
    const at = async (path: string) => {
      const api = boot(ir, { currentPath: path });
      await settle();
      return { api, tools: await names(ctx) };
    };
    expect((await at("/")).tools).toEqual(["everywhere"]);
    expect((await at("/issue/WEB-1")).tools).toEqual(["everywhere", "on_issue"]);
  });

  it("keeps the old ensureView gating working", async () => {
    const ir: IR = { version: 1, name: "t", views: [], tools: [oldTool("viewed", { ensureView: { view: "V", route: "/v" } }), oldTool("anywhere")] };
    const { ctx } = spyContext();
    boot(ir, { currentPath: "/other" });
    await settle();
    expect(await names(ctx)).toEqual(["anywhere"]);
  });

  it("on a path change aborts only the tools that leave and registers only the ones that arrive", async () => {
    const ir: IR = {
      version: 1,
      name: "t",
      views: [],
      tools: [procTool("stays", undefined), procTool("issue_only", "/issue/:id"), procTool("home_only", "/"), oldTool("old_stays")],
    };
    const { ctx, registered, aborted } = spyContext();
    const api = boot(ir); // follows the real location, so a pushState drives refresh
    await settle();
    expect([...registered].sort()).toEqual(["home_only", "old_stays", "stays"]);
    expect(await names(ctx)).toEqual(["home_only", "old_stays", "stays"]);

    registered.length = 0;
    history.pushState({}, "", "/issue/WEB-1");
    await settle();
    expect(registered).toEqual(["issue_only"]);
    expect(aborted).toEqual(["home_only"]);
    expect(await names(ctx)).toEqual(["issue_only", "old_stays", "stays"]);
    expect(api.tools().map((t) => t.name).sort()).toEqual(["issue_only", "old_stays", "stays"]);

    // A path change that changes nothing registers and aborts nothing.
    registered.length = 0;
    aborted.length = 0;
    history.pushState({}, "", "/issue/WEB-2");
    await settle();
    expect(registered).toEqual([]);
    expect(aborted).toEqual([]);

    // The kept registration is the same one: a handle taken before still executes.
    const before = (await ctx.getTools()).find((t) => t.name === "stays")!;
    history.pushState({}, "", "/");
    await settle();
    document.body.innerHTML = `<div data-c="A" data-v="x"></div>`;
    const env = await ctx.executeTool(before, {});
    expect(JSON.parse(env.content[0]!.text).values).toEqual({ v: "x" });
  });

  it("re-registers a tool whose definition changed on load(), and leaves equal ones alone", async () => {
    const ir: IR = { version: 1, name: "t", views: [], tools: [procTool("a", undefined), procTool("b", undefined)] };
    const { registered, aborted } = spyContext();
    const api = boot(ir, { currentPath: "/" });
    await settle();
    registered.length = 0;
    const changed = procTool("b", undefined, { description: "new" });
    api.load({ ...ir, tools: [JSON.parse(JSON.stringify(ir.tools[0])), changed] });
    await settle();
    expect(registered).toEqual(["b"]);
    expect(aborted).toEqual(["b"]);
  });

  it("re-registers everything when the live modelContext is a different object", async () => {
    const ir: IR = { version: 1, name: "t", views: [], tools: [procTool("a", undefined)] };
    const first = spyContext();
    const api = boot(ir, { currentPath: "/" });
    await settle();
    delete (document as unknown as { modelContext?: unknown }).modelContext;
    const second = spyContext();
    api.refresh();
    await settle();
    expect(first.aborted).toEqual(["a"]);
    expect(second.registered).toEqual(["a"]);
  });
});

describe("execution", () => {
  it("a procedure tool returns the outcome envelope; an old step tool runs as before", async () => {
    document.body.innerHTML = `
      <input id="in"><button id="go">go</button><span id="out"></span>
      <div data-c="A" data-v="seen"></div>`;
    document.getElementById("go")!.addEventListener("click", () => {
      document.getElementById("out")!.textContent = (document.getElementById("in") as HTMLInputElement).value;
    });
    const ir: IR = { version: 1, name: "t", views: [], tools: [procTool("signal_tool", undefined), oldTool("step_tool")] };
    const { ctx } = spyContext();
    boot(ir, { currentPath: "/" });
    await settle();

    const proc = await ctx.executeTool({ name: "signal_tool" }, {});
    expect(proc.isError).toBe(false);
    expect(JSON.parse(proc.content[0]!.text)).toEqual({ outcome: "done", tool: "signal_tool", values: { v: "seen" }, page: { path: "/" } });

    const old = await ctx.executeTool({ name: "step_tool" }, { text: "hello" });
    expect(old.isError).toBe(false);
    expect(JSON.parse(old.content[0]!.text)).toEqual({ ok: true, value: "hello" });
  });

  it("a failure is an error envelope with failed and message", async () => {
    const t = procTool("fails", undefined, {
      procedure: { ...procTool("x", undefined).procedure!, steps: [state("a Z", [part("Z")], { withinMs: 20 })] },
    });
    const { ctx } = spyContext();
    boot({ version: 1, name: "t", views: [], tools: [t] }, { currentPath: "/" });
    await settle();
    const env = await ctx.executeTool({ name: "fails" }, {});
    expect(env.isError).toBe(true);
    const p = JSON.parse(env.content[0]!.text);
    expect(p).toMatchObject({ outcome: "not_done", failed: { step: "a Z", want: "a Z", saw: "no Z on the page" } });
    expect(typeof p.message).toBe("string");
  });

  it("reports the tools a run added and removed after it settles", async () => {
    document.body.innerHTML = `<button data-c="Open">open</button><div data-c="Seen"></div>`;
    document.querySelector("button")!.addEventListener("click", () => history.pushState({}, "", "/issue/WEB-1"));
    const opener = procTool("open_issue", "/", {
      procedure: {
        signal: "s",
        params: [],
        returns: [],
        steps: [act("click", "open", [part("Open")]), { op: "at", route: "/issue/:id" }],
      },
    });
    const ir: IR = { version: 1, name: "t", views: [], tools: [opener, procTool("on_issue", "/issue/:id"), procTool("on_home", "/")] };
    const { ctx } = spyContext();
    boot(ir); // follows the real location
    await settle();
    expect(await names(ctx)).toEqual(["on_home", "open_issue"]);

    const env = await ctx.executeTool({ name: "open_issue" }, {});
    const p = JSON.parse(env.content[0]!.text);
    expect(p.outcome).toBe("done");
    expect(p.page).toEqual({ path: "/issue/WEB-1" });
    expect(p.tools).toEqual({ added: ["on_issue"], removed: ["open_issue", "on_home"] });
    expect(await names(ctx)).toEqual(["on_issue"]);
  }, 10_000);

  it("api.call runs a procedure tool too", async () => {
    document.body.innerHTML = `<div data-c="A" data-v="1"></div>`;
    const api = boot({ version: 1, name: "t", views: [], tools: [procTool("p", undefined)] }, { currentPath: "/" });
    const r = await api.call("p", {});
    expect(r.ok).toBe(true);
    expect(r.procedure?.values).toEqual({ v: "1" });
  });

  it("a signal-derived tool carrying a null steps list doesn't break fragments", () => {
    const t = procTool("p", undefined);
    (t as unknown as { steps: null }).steps = null;
    const api = boot({ version: 1, name: "t", views: [], tools: [t, oldTool("old")] }, { currentPath: "/" });
    expect(api.fragments().map((f) => f.tool)).toEqual(["old", "old"]);
  });
});
