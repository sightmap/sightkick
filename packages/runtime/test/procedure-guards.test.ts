import { describe, it, expect, beforeEach, vi } from "vitest";
import { installNetworkObserver, resetNetworkLog } from "../src/network.js";
import { act, attr, part, pred, pv, run, state, tool } from "./procedure-helpers.js";

// A chip whose value a picker sets: the shape of setting a property.
function mount(value: string, done = "false") {
  document.body.innerHTML = `
    <div data-c="Issue" data-done="${done}">
      <button data-c="Chip" data-value="${value}">${value}</button>
    </div>`;
  const chip = document.querySelector('[data-c="Chip"]')!;
  chip.addEventListener("click", () => {
    if (document.querySelector('[data-c="Picker"]')) return;
    const picker = document.createElement("div");
    picker.setAttribute("data-c", "Picker");
    picker.innerHTML = `<div data-c="Option" data-label="High">High</div>`;
    document.body.appendChild(picker);
  });
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") document.querySelector('[data-c="Picker"]')?.remove();
  });
}

const chipIs = (v: string) => part("Chip", [pred("value", attr("data-value"), "=", { var: v })]);

function setTool(extra: { requires?: boolean; already?: boolean } = {}) {
  const t = tool(
    [
      act("click", "click: Chip", [part("Chip")]),
      state("state: Option[label=$label]", [part("Option", [pred("label", attr("data-label"), "=", { var: "0.label" })])], { withinMs: 30 }),
    ],
    { params: [pv("value", "0.label", "read", true)], returns: [pv("value", "0.label", "read")] },
  );
  if (extra.requires) {
    t.procedure!.requires = { name: "OnOpenIssue", steps: [state("state: Issue[done=false]", [part("Issue", [pred("done", attr("data-done"), "=", { value: "false" })])])] };
  }
  if (extra.already) t.procedure!.already = [state("state: Chip[value=$label]", [chipIs("0.label")])];
  return t;
}

beforeEach(() => {
  document.body.innerHTML = "";
});

describe("requires", () => {
  it("does nothing and names the precondition when it doesn't hold", async () => {
    mount("Low", "true");
    const r = await run(setTool({ requires: true }), { value: "High" });
    expect(r.outcome).toBe("not_done");
    expect(r.failed).toMatchObject({ step: "requires OnOpenIssue", want: "OnOpenIssue: state: Issue[done=false]" });
    expect(r.failed!.saw).toContain("done=true");
    expect(document.querySelector('[data-c="Picker"]')).toBeNull(); // nothing was clicked
    expect(r.tidied).toBeUndefined();
  });

  it("runs the tool when it holds", async () => {
    mount("Low");
    expect((await run(setTool({ requires: true }), { value: "High" })).outcome).toBe("done");
  });
});

describe("already", () => {
  it("reports already, and acts on nothing, when the end state holds", async () => {
    mount("High");
    const r = await run(setTool({ already: true }), { value: "High" });
    expect(r).toMatchObject({ outcome: "done", already: true, values: { value: "High" } });
    expect(r.message).toBe("already so, nothing to do: state: Chip[value=High]");
    expect(document.querySelector('[data-c="Picker"]')).toBeNull();
  });

  it("runs the tool when the end state doesn't hold", async () => {
    mount("Low");
    const r = await run(setTool({ already: true }), { value: "High" });
    expect(r.outcome).toBe("done");
    expect(r.already).toBeUndefined();
  });
});

describe("tidying after a failure", () => {
  it("presses Escape to close what a failed call opened, when nothing was written", async () => {
    mount("Low");
    const r = await run(setTool(), { value: "Urgent" });
    expect(r.outcome).toBe("not_done");
    expect(r.tidied).toBe("pressed Escape to close what the call had opened");
    expect(document.querySelector('[data-c="Picker"]')).toBeNull();
  });

  it("doesn't press Escape on an edit whose save starts during the settle", async () => {
    mount("Low");
    (window as unknown as { fetch: unknown }).fetch = vi.fn(async () => new Response("{}", { status: 200 }));
    resetNetworkLog();
    installNetworkObserver();
    // The app saves the pick on a debounce, after the call's next step has already failed.
    document.querySelector('[data-c="Chip"]')!.addEventListener("click", () => {
      setTimeout(() => void window.fetch("/api/issues/1", { method: "PATCH", body: "{}" }), 20);
    });
    const r = await run(setTool(), { value: "Urgent" }, { settleMs: 80 });
    expect(r.tidied).toBeUndefined();
    expect(r.outcome).toBe("unknown");
  });

  it("leaves the page alone when the call failed before acting", async () => {
    mount("Low");
    const t = tool([state("state: Missing", [part("Missing")], { withinMs: 20 })]);
    expect((await run(t)).tidied).toBeUndefined();
  });
});
