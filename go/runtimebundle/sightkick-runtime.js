"use strict";
(() => {
  var __defProp = Object.defineProperty;
  var __defNormalProp = (obj, key, value) => key in obj ? __defProp(obj, key, { enumerable: true, configurable: true, writable: true, value }) : obj[key] = value;
  var __publicField = (obj, key, value) => __defNormalProp(obj, typeof key !== "symbol" ? key + "" : key, value);

  // src/dom.ts
  function deepQueryAll(selector, root = document) {
    const out = [];
    const seen = /* @__PURE__ */ new Set();
    const collect = (r) => {
      let matches = [];
      try {
        matches = Array.from(r.querySelectorAll(selector));
      } catch {
        return;
      }
      for (const el of matches) {
        if (!seen.has(el)) {
          seen.add(el);
          out.push(el);
        }
      }
      const all = r.querySelectorAll("*");
      for (const el of all) {
        const sr = el.shadowRoot;
        if (sr) collect(sr);
      }
    };
    collect(root);
    return out;
  }
  function accessibleText(el) {
    const labelledby = el.getAttribute?.("aria-labelledby");
    if (labelledby) {
      const doc = el.ownerDocument;
      const text2 = labelledby.split(/\s+/).map((id) => doc?.getElementById(id)?.textContent?.trim() ?? "").filter(Boolean).join(" ");
      if (text2) return text2;
    }
    const aria = el.getAttribute?.("aria-label");
    if (aria != null && aria.trim() !== "") return aria.trim();
    const labels = el.labels;
    if (labels && labels.length) {
      const text2 = Array.from(labels).map((l) => l.textContent?.trim() ?? "").filter(Boolean).join(" ");
      if (text2) return text2;
    }
    const alt = el.getAttribute?.("alt");
    if (alt != null && alt.trim() !== "") return alt.trim();
    const inner = el.innerText;
    if (typeof inner === "string" && inner.trim() !== "") return inner.trim();
    return (el.textContent ?? "").trim();
  }
  function ownText(el) {
    let s = "";
    const kids = el.childNodes;
    for (let i = 0; i < kids.length; i++) {
      const n = kids[i];
      if (n && n.nodeType === 3) s += n.data;
    }
    return s.slice(0, 100).replace(/\s+/g, " ").trim();
  }
  function deepActiveElement() {
    let a = typeof document !== "undefined" ? document.activeElement : null;
    while (a?.shadowRoot?.activeElement) a = a.shadowRoot.activeElement;
    return a;
  }
  function containsFocus(el) {
    for (let n = deepActiveElement(); n; n = n.parentNode ?? n.host ?? null) {
      if (n === el) return true;
    }
    return false;
  }
  function elementState(el, state) {
    const aria = (name) => el.getAttribute(name) === "true";
    const prop = (name) => el[name] === true;
    switch (state) {
      case "focused":
        return String(containsFocus(el));
      case "disabled":
        return String(prop("disabled") || aria("aria-disabled"));
      case "checked":
        return String(prop("checked") || aria("aria-checked"));
      case "selected":
        return String(prop("selected") || aria("aria-selected"));
      case "expanded":
        return String(aria("aria-expanded"));
      default:
        return "false";
    }
  }
  function applyPattern(value, pattern) {
    if (!pattern) return value;
    try {
      const m = new RegExp(pattern).exec(value);
      if (!m) return "";
      return m.length > 1 ? m[1] ?? "" : m[0];
    } catch {
      return "";
    }
  }
  function extractRaw(el, ex) {
    const target = ex.within ? el.querySelector(ex.within) : el;
    if (ex.kind === "exists") {
      return el.querySelector(ex.within ?? "*") ? "true" : "false";
    }
    if (!target) return "";
    switch (ex.kind) {
      case "attr":
        return ex.attr ? target.getAttribute(ex.attr) ?? "" : "";
      case "raw_text":
        return ownText(target);
      case "state":
        return elementState(target, ex.attr ?? "");
      case "status":
      case "json":
      case "header":
      case "route":
      case "query":
        return "";
      case "text":
      default:
        return accessibleText(target);
    }
  }
  function extract(el, ex) {
    const v = extractRaw(el, ex);
    return ex.pattern ? applyPattern(v, ex.pattern) : v;
  }
  function matchPred(el, pred, args) {
    let a = extract(el, pred.extractor);
    let b = interpolate(pred.value, args);
    if (pred.ci) {
      a = a.toLowerCase();
      b = b.toLowerCase();
    }
    switch (pred.op) {
      case "^=":
        return a.startsWith(b);
      case "*=":
        return a.includes(b);
      default:
        return a === b;
    }
  }
  function resolvePath(path, args) {
    let scopes = [document];
    let matched = [];
    for (const part of path) {
      const found = [];
      const seen = /* @__PURE__ */ new Set();
      for (const root of scopes) {
        for (const loc of part.locators) {
          for (const el of deepQueryAll(loc, root)) {
            if (seen.has(el)) continue;
            if ((part.preds ?? []).every((p) => matchPred(el, p, args))) {
              seen.add(el);
              found.push(el);
            }
          }
        }
      }
      matched = found;
      scopes = found;
    }
    return matched;
  }
  function resolveQuery(query, args) {
    const all = resolvePath(query.parts, args);
    if (query.index == null) return all;
    const el = all[query.index];
    return el ? [el] : [];
  }
  function setElementValue(el, value) {
    const proto = el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
    const desc = Object.getOwnPropertyDescriptor(proto, "value");
    if (desc?.set) {
      desc.set.call(el, value);
    } else {
      el.value = value;
    }
  }
  function makeInputEvent(inputType, data) {
    if (typeof InputEvent !== "undefined") {
      return new InputEvent("input", { bubbles: true, inputType, data: data ?? void 0 });
    }
    return new Event("input", { bubbles: true });
  }
  function typeInto(el, value) {
    const target = el;
    target.focus?.();
    setElementValue(el, "");
    target.dispatchEvent(makeInputEvent("deleteContentBackward", null));
    let acc = "";
    for (const ch of value) {
      target.dispatchEvent(new KeyboardEvent("keydown", { key: ch, bubbles: true, cancelable: true }));
      acc += ch;
      setElementValue(el, acc);
      target.dispatchEvent(makeInputEvent("insertText", ch));
      target.dispatchEvent(new KeyboardEvent("keyup", { key: ch, bubbles: true }));
    }
    target.dispatchEvent(new Event("change", { bubbles: true }));
    if (el.getAttribute("role") === "combobox") {
      target.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowDown", bubbles: true, cancelable: true }));
      target.dispatchEvent(new KeyboardEvent("keyup", { key: "ArrowDown", bubbles: true }));
    }
  }
  function dispatchPointerClick(target, clientX, clientY) {
    const hasPE = typeof PointerEvent !== "undefined";
    const view = typeof window !== "undefined" ? window : void 0;
    const init = (buttons, detail) => ({
      bubbles: true,
      cancelable: true,
      composed: true,
      view,
      clientX,
      clientY,
      screenX: clientX,
      screenY: clientY,
      button: 0,
      buttons,
      detail
    });
    const emit = (type, buttons, detail, pointer) => {
      if (pointer && hasPE) {
        target.dispatchEvent(
          new PointerEvent(type, {
            ...init(buttons, detail),
            pointerId: 1,
            pointerType: "mouse",
            isPrimary: true,
            // width/height/pressure make this a REAL pointer: react-aria's usePress
            // treats a 0-size, 0-pressure mouse pointer as a "virtual" (assistive)
            // click and routes it down a different path.
            width: 1,
            height: 1,
            pressure: buttons ? 0.5 : 0
          })
        );
      } else {
        target.dispatchEvent(new MouseEvent(type, init(buttons, detail)));
      }
    };
    emit("pointerover", 0, 0, true);
    emit("mouseover", 0, 0, false);
    emit("pointerenter", 0, 0, true);
    emit("mouseenter", 0, 0, false);
    emit("pointermove", 0, 0, true);
    emit("mousemove", 0, 0, false);
    emit("pointerdown", 1, 1, true);
    emit("mousedown", 1, 1, false);
    const html = target;
    if (typeof html.focus === "function") html.focus();
    emit("pointerup", 0, 1, true);
    emit("mouseup", 0, 1, false);
    if (typeof html.click === "function") html.click();
    else emit("click", 0, 1, false);
  }
  function deepestElementAt(root, x, y) {
    let node = root;
    for (; ; ) {
      let next = null;
      const kids = node.children;
      for (let i = 0; i < kids.length; i++) {
        const child = kids[i];
        if (!child) continue;
        const r = child.getBoundingClientRect?.();
        if (r && x >= r.left && x <= r.right && y >= r.top && y <= r.bottom) next = child;
      }
      if (!next) return node;
      node = next;
    }
  }
  async function clickElement(el) {
    const t = el;
    if (typeof t.scrollIntoView === "function" && !isInViewport(t)) {
      t.scrollIntoView({ block: "center", inline: "center" });
      await nextFrame();
    }
    const r = t.getBoundingClientRect?.();
    const clientX = r ? Math.round(r.left + r.width / 2) : 0;
    const clientY = r ? Math.round(r.top + r.height / 2) : 0;
    dispatchPointerClick(deepestElementAt(t, clientX, clientY), clientX, clientY);
  }
  function nextFrame() {
    return new Promise((resolve) => {
      let settled = false;
      const done = () => {
        if (settled) return;
        settled = true;
        resolve();
      };
      if (typeof requestAnimationFrame === "function") requestAnimationFrame(done);
      setTimeout(done, 50);
    });
  }
  function isInViewport(el) {
    const r = el.getBoundingClientRect?.();
    if (!r) return true;
    const vh = typeof window !== "undefined" && window.innerHeight || 0;
    const vw = typeof window !== "undefined" && window.innerWidth || 0;
    if (!vh || !vw) return true;
    return r.top >= 0 && r.left >= 0 && r.bottom <= vh && r.right <= vw;
  }
  function interpolate(template, args) {
    return template.replace(/\{\{\s*([\w.]+)\s*\}\}/g, (_, key) => {
      const v = args[key];
      return v == null ? "" : Array.isArray(v) ? v.join(", ") : String(v);
    });
  }

  // src/executor.ts
  var sleep = (ms) => new Promise((r) => setTimeout(r, ms));
  function resolveOptions(options = {}) {
    return {
      pollMs: options.pollMs ?? 100,
      currentPath: options.currentPath ?? (typeof window !== "undefined" ? window.location.pathname : "/"),
      log: options.log ?? ((m) => console.warn(`[sightkick] ${m}`)),
      signal: options.signal
    };
  }
  function routeMatches(pattern, path) {
    const norm = (p) => {
      const bare = p.split("#")[0].split("?")[0];
      const trimmed = bare.length > 1 && bare.endsWith("/") ? bare.slice(0, -1) : bare;
      return trimmed || "/";
    };
    const pat = norm(pattern);
    const pth = norm(path);
    if (pat === "/") return pth === "/";
    const segs = pat.split("/").filter((s) => s.length > 0);
    const rx = "^" + segs.map((seg) => {
      if (seg === "**") return "(?:/.+)?";
      if (seg === "*" || seg.startsWith(":")) return "/[^/]+";
      return "/" + seg.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
    }).join("") + "$";
    return new RegExp(rx).test(pth);
  }
  function toolOffered(tool, path) {
    if (tool.offered && !routeMatches(tool.offered.route, path)) return false;
    if (tool.ensureView && !routeMatches(tool.ensureView.route, path)) return false;
    return true;
  }
  function guardHolds(guard, args) {
    const matches = resolveQuery(guard.query, args).length;
    return guard.kind === "present" ? matches > 0 : matches === 0;
  }
  function renderPred(p, args) {
    const prop = p.property ?? "";
    const ci = p.ci ? " i" : "";
    const value = args ? interpolate(p.value, args) : p.value;
    return `[${prop}${p.op}"${value}"${ci}]`;
  }
  function renderTarget(step, args) {
    const sub = (s) => args ? interpolate(s, args) : s;
    if (step.target) return sub(step.target);
    const parts = step.query?.parts;
    if (parts && parts.length) {
      return parts.map((p) => (p.locators[0] ?? "*") + (p.preds ?? []).map((pr) => renderPred(pr, args)).join("")).join(" ");
    }
    if (step.view) return step.view;
    if (step.route) return `route ${step.route}`;
    if (step.url) return sub(step.url);
    if (step.key) return `key ${sub(step.key)}`;
    return step.op;
  }
  function templateParamNames(s, out) {
    if (!s) return;
    for (const m of s.matchAll(/\{\{\s*([\w.]+)\s*\}\}/g)) out.add(m[1]);
  }
  function stepParams(step) {
    const out = /* @__PURE__ */ new Set();
    templateParamNames(step.value, out);
    templateParamNames(step.url, out);
    templateParamNames(step.key, out);
    for (const part of step.query?.parts ?? []) {
      for (const pred of part.preds ?? []) templateParamNames(pred.value, out);
    }
    return [...out];
  }
  function shouldSkipStep(step, args) {
    if (step.when !== void 0) {
      return interpolate(step.when, args).trim() === "";
    }
    for (const p of stepParams(step)) {
      if (!(p in args) || args[p] === void 0) return true;
    }
    return false;
  }
  function isActionable(el) {
    const h = el;
    if (typeof h.getBoundingClientRect !== "function") return false;
    const style = typeof getComputedStyle === "function" ? getComputedStyle(h) : null;
    if (h.offsetParent === null && style?.position !== "fixed") return false;
    const r = h.getBoundingClientRect();
    return r.width > 0 && r.height > 0;
  }
  async function runStep(step, args, opts) {
    const target = () => {
      if (!step.query) return void 0;
      const matches = resolveQuery(step.query, args);
      return matches.find(isActionable) ?? matches[0];
    };
    switch (step.op) {
      case "navigate": {
        const path = opts.currentPath;
        if (step.route && !routeMatches(step.route, path)) {
          opts.log(`navigate: single-page slice cannot leave ${path} for ${step.route} (deferred to journey work)`);
        }
        return;
      }
      case "goto": {
        const url = interpolate(step.url ?? "", args);
        if (url && typeof window !== "undefined") {
          setTimeout(() => window.location.assign(url), 0);
        }
        return;
      }
      case "fill": {
        const el = target();
        if (!el) throw new Error(`fill: no element for ${renderTarget(step, args)}`);
        typeInto(el, interpolate(step.value ?? "", args));
        return;
      }
      case "click": {
        const el = target();
        if (!el) throw new Error(`click: no element for ${renderTarget(step, args)}`);
        await clickElement(el);
        return;
      }
      case "keypress": {
        const key = step.key ?? "";
        if (!key) throw new Error("keypress: no key given");
        const el = document.activeElement ?? document.body;
        el.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true }));
        el.dispatchEvent(new KeyboardEvent("keyup", { key, bubbles: true }));
        return;
      }
      case "waitFor": {
        const routeSatisfied = () => !!step.route && routeMatches(step.route, typeof window !== "undefined" ? window.location.pathname : opts.currentPath);
        const satisfied = step.query ? () => !!target() : routeSatisfied;
        const deadline = Date.now() + (step.timeoutMs ?? 5e3);
        for (; ; ) {
          if (opts.signal?.aborted) throw new Error("aborted");
          if (satisfied()) return;
          if (Date.now() >= deadline) {
            throw new Error(`waitFor: timed out after ${step.timeoutMs ?? 5e3}ms for ${renderTarget(step, args)}`);
          }
          await sleep(opts.pollMs);
        }
      }
      default:
        throw new Error(`unknown step op ${step.op}`);
    }
  }
  function extractFields(el, fields) {
    const obj = {};
    for (const [name, f] of Object.entries(fields)) {
      obj[name] = extract(el, f.extractor);
    }
    return obj;
  }
  function computeReturn(ret, args) {
    if (ret.kind === "list") {
      const rows = ret.query ? resolveQuery(ret.query, args) : [];
      const fields = ret.fields ?? {};
      return { ok: true, items: rows.map((el2) => extractFields(el2, fields)) };
    }
    const el = ret.query ? resolveQuery(ret.query, args)[0] : void 0;
    const value = el && ret.extractor ? extract(el, ret.extractor) : void 0;
    const out = { ok: true };
    if (value !== void 0) out.value = value;
    return out;
  }
  async function runTool(tool, args = {}, options = {}) {
    const opts = resolveOptions(options);
    if (tool.ensureView && !routeMatches(tool.ensureView.route, opts.currentPath)) {
      opts.log(`ensure_view: "${tool.name}" expects ${tool.ensureView.view} (${tool.ensureView.route}) but path is ${opts.currentPath}; proceeding best-effort`);
    }
    if (tool.guard && guardHolds(tool.guard, args)) {
      const skipped = tool.returns ? { ...computeReturn(tool.returns, args), skipped: true } : { ok: true, skipped: true };
      skipped.message = "guard satisfied; steps skipped (already applied)";
      if (tool.guidance && tool.guidance.length) skipped.guidance = tool.guidance;
      return skipped;
    }
    try {
      for (const step of tool.steps) {
        if (shouldSkipStep(step, args)) {
          opts.log(`skip ${step.op} step (optional field absent)`);
          continue;
        }
        await runStep(step, args, opts);
      }
    } catch (err) {
      return { ok: false, message: err.message };
    }
    const result = tool.returns ? computeReturn(tool.returns, args) : { ok: true };
    if (tool.guidance && tool.guidance.length) result.guidance = tool.guidance;
    return result;
  }
  function projectAction(step, args) {
    const view = { op: step.op, target: renderTarget(step, args) };
    if (step.when !== void 0) view.when = step.when;
    return view;
  }
  function describeAction(step, args) {
    const target = renderTarget(step, args);
    return target && target !== step.op ? `${step.op} ${target}` : step.op;
  }
  function fragmentUses(step) {
    const out = new Set(stepParams(step));
    templateParamNames(step.when, out);
    return [...out].sort();
  }
  function projectFragments(ir) {
    const out = [];
    for (const tool of ir.tools) {
      (tool.steps ?? []).forEach((step, index) => {
        out.push({
          id: `${tool.name}.${index}`,
          tool: tool.name,
          index,
          op: step.op,
          label: describeAction(step),
          uses: fragmentUses(step),
          ...tool.ensureView ? { view: tool.ensureView.view } : {}
        });
      });
    }
    return out;
  }
  function scopedFragments(ir, path) {
    const byTool = /* @__PURE__ */ new Map();
    for (const f of projectFragments(ir)) {
      const list = byTool.get(f.tool);
      if (list) list.push(f);
      else byTool.set(f.tool, [f]);
    }
    const base = ir.tools.filter((t) => toolOffered(t, path));
    const baseNames = new Set(base.map((t) => t.name));
    const horizonNames = /* @__PURE__ */ new Set();
    for (const t of base) {
      for (const s of t.guidance ?? []) {
        if (!baseNames.has(s.tool)) horizonNames.add(s.tool);
      }
    }
    const out = [];
    const emit = (name, distance) => {
      for (const f of byTool.get(name) ?? []) out.push({ ...f, distance });
    };
    for (const name of baseNames) emit(name, 0);
    for (const name of horizonNames) emit(name, 1);
    return out;
  }
  async function execActions(actions, args = {}, options = {}) {
    const opts = resolveOptions(options);
    const livePath = () => typeof window !== "undefined" ? window.location.pathname : opts.currentPath;
    for (let i = 0; i < actions.length; i++) {
      const step = actions[i];
      if (shouldSkipStep(step, args)) {
        opts.log(`skip ${step.op} action (optional field absent)`);
        continue;
      }
      try {
        await runStep(step, args, opts);
      } catch (err) {
        return {
          completedThrough: i,
          total: actions.length,
          done: false,
          interrupt: {
            at: i,
            action: describeAction(step, args),
            reason: err.message,
            observed: { path: livePath() }
          },
          remaining: actions.slice(i),
          remainingView: actions.slice(i).map((a) => projectAction(a, args))
        };
      }
    }
    return { completedThrough: actions.length, total: actions.length, done: true, remaining: [], remainingView: [] };
  }

  // src/webmcp.ts
  var POLYFILL_FLAG = "__sightkickPolyfill";
  var _a, _b;
  var ModelContextPolyfill = class extends (_b = EventTarget, _a = POLYFILL_FLAG, _b) {
    constructor() {
      super(...arguments);
      __publicField(this, _a, true);
      __publicField(this, "tools", /* @__PURE__ */ new Map());
    }
    registerTool(def, options) {
      this.tools.set(def.name, def);
      if (options?.signal) {
        options.signal.addEventListener(
          "abort",
          () => {
            if (this.tools.get(def.name) === def) {
              this.tools.delete(def.name);
              this.dispatchEvent(new Event("toolchange"));
            }
          },
          { once: true }
        );
      }
      this.dispatchEvent(new Event("toolchange"));
      return Promise.resolve();
    }
    getTools() {
      const origin = typeof location !== "undefined" ? location.origin : "null";
      return Promise.resolve(
        [...this.tools.values()].map((t) => ({
          name: t.name,
          description: t.description,
          inputSchema: t.inputSchema,
          origin
        }))
      );
    }
    executeTool(tool, args = {}, options) {
      const def = this.tools.get(tool.name);
      if (!def) {
        return Promise.reject(new Error(`unknown tool "${tool.name}"`));
      }
      return Promise.resolve(def.execute(args, options));
    }
  };
  function ensureModelContext() {
    if (typeof document === "undefined") return void 0;
    const doc = document;
    if (doc.modelContext) return doc.modelContext;
    const poly = new ModelContextPolyfill();
    Object.defineProperty(doc, "modelContext", { value: poly, configurable: true, writable: true });
    return poly;
  }
  function isPolyfilled(ctx) {
    return !!ctx && ctx[POLYFILL_FLAG] === true;
  }

  // src/errors.ts
  function describeError(e) {
    if (e instanceof Error) return `${e.name}: ${e.message}`;
    if (typeof e === "object" && e !== null) {
      const anyE = e;
      if (anyE.message != null || anyE.name != null) {
        return `${String(anyE.name ?? "Error")}: ${String(anyE.message ?? "")}`.trim();
      }
      try {
        const s = JSON.stringify(e);
        if (s && s !== "{}") return s;
      } catch {
      }
      return Object.prototype.toString.call(e);
    }
    return String(e);
  }

  // src/network.ts
  var KEY = "__sightkick_net";
  var WRAPPED = Symbol.for("sightkick.net.wrapped");
  var MAX_EXCHANGES = 500;
  var MAX_BODY = 1 << 20;
  function recorder() {
    const g = globalThis;
    return g[KEY] ?? (g[KEY] = { seq: 0, log: [] });
  }
  function exchanges() {
    return recorder().log.slice();
  }
  function networkMark() {
    return recorder().seq;
  }
  function begin(method, rawUrl, reqBody, reqHeaders) {
    const rec = recorder();
    let url = rawUrl;
    let path = rawUrl;
    try {
      const u = new URL(rawUrl, typeof location !== "undefined" ? location.href : void 0);
      url = u.href;
      path = u.pathname;
    } catch {
    }
    const ex = {
      seq: ++rec.seq,
      method: method.toUpperCase(),
      url,
      path,
      start: Date.now(),
      reqHeaders,
      rspHeaders: {}
    };
    if (reqBody !== void 0) ex.reqBody = reqBody;
    rec.log.push(ex);
    if (rec.log.length > MAX_EXCHANGES) rec.log.splice(0, rec.log.length - MAX_EXCHANGES);
    return ex;
  }
  function fail(ex) {
    ex.failed = true;
    ex.end = Date.now();
  }
  function headersToObject(h) {
    const out = {};
    try {
      if (!h) return out;
      if (typeof h.forEach === "function" && !Array.isArray(h)) {
        h.forEach((v, k) => {
          out[k.toLowerCase()] = v;
        });
      } else if (Array.isArray(h)) {
        for (const pair of h) if (pair.length >= 2) out[String(pair[0]).toLowerCase()] = String(pair[1]);
      } else {
        for (const [k, v] of Object.entries(h)) out[k.toLowerCase()] = String(v);
      }
    } catch {
    }
    return out;
  }
  function wrapFetch() {
    if (typeof window === "undefined" || typeof window.fetch !== "function") return;
    const orig = window.fetch;
    if (orig[WRAPPED]) return;
    const wrapped = function(input, init) {
      let ex;
      try {
        const isReq = typeof Request !== "undefined" && input instanceof Request;
        const method = init?.method ?? (isReq ? input.method : "GET");
        const url = isReq ? input.url : String(input);
        const headers = headersToObject(init?.headers ?? (isReq ? input.headers : void 0));
        const body = typeof init?.body === "string" ? init.body : void 0;
        ex = begin(method, url, body, headers);
        if (isReq && init?.body === void 0 && !/^(GET|HEAD)$/i.test(method)) {
          const e = ex;
          input.clone().text().then(
            (t) => {
              e.reqBody = t;
            },
            () => void 0
          );
        }
      } catch {
        ex = void 0;
      }
      let p;
      try {
        p = orig.apply(this, [input, init]);
      } catch (e) {
        if (ex) fail(ex);
        throw e;
      }
      if (ex) {
        const e = ex;
        p.then(
          (rsp) => {
            try {
              e.status = rsp.status;
              e.rspHeaders = headersToObject(rsp.headers);
              const type = rsp.headers.get("content-type") ?? "";
              const len = Number(rsp.headers.get("content-length") ?? 0);
              if (rsp.body == null || /event-stream/i.test(type) || len > MAX_BODY) {
                e.end = Date.now();
                return;
              }
              rsp.clone().text().then(
                (t) => {
                  e.rspBody = t;
                  e.end = Date.now();
                },
                () => {
                  e.end = Date.now();
                }
              );
            } catch {
              e.end = Date.now();
            }
          },
          () => fail(e)
        );
      }
      return p;
    };
    wrapped[WRAPPED] = true;
    window.fetch = wrapped;
  }
  function wrapXhr() {
    if (typeof XMLHttpRequest === "undefined") return;
    const proto = XMLHttpRequest.prototype;
    if (proto.send[WRAPPED]) return;
    const open = proto.open;
    const send = proto.send;
    const setHeader = proto.setRequestHeader;
    const states = /* @__PURE__ */ new WeakMap();
    proto.open = function(...args) {
      try {
        states.set(this, { method: String(args[0]), url: String(args[1]), headers: {} });
      } catch {
      }
      return open.apply(this, args);
    };
    proto.setRequestHeader = function(...args) {
      try {
        const st = states.get(this);
        if (st) st.headers[String(args[0]).toLowerCase()] = String(args[1]);
      } catch {
      }
      return setHeader.apply(this, args);
    };
    const wrappedSend = function(...args) {
      try {
        const st = states.get(this);
        if (st) {
          const ex = begin(st.method, st.url, typeof args[0] === "string" ? args[0] : void 0, st.headers);
          const xhr = this;
          xhr.addEventListener("loadend", () => {
            try {
              ex.status = xhr.status;
              if (!xhr.status) {
                fail(ex);
                return;
              }
              const raw = xhr.getAllResponseHeaders();
              for (const line of raw.split(/\r?\n/)) {
                const i = line.indexOf(":");
                if (i > 0) ex.rspHeaders[line.slice(0, i).trim().toLowerCase()] = line.slice(i + 1).trim();
              }
              if (xhr.responseType === "" || xhr.responseType === "text") ex.rspBody = xhr.responseText;
              ex.end = Date.now();
            } catch {
              ex.end = Date.now();
            }
          });
        }
      } catch {
      }
      return send.apply(this, args);
    };
    wrappedSend[WRAPPED] = true;
    proto.send = wrappedSend;
  }
  function installNetworkObserver() {
    try {
      wrapFetch();
      wrapXhr();
    } catch {
    }
  }

  // src/expr.ts
  var str = (s) => ({ k: "s", s });
  var num = (n) => ({ k: "n", n });
  var bool = (b) => ({ k: "b", b });
  var lst = (l) => ({ k: "l", l });
  function formatNumber(n) {
    if (Number.isNaN(n)) return "NaN";
    if (!Number.isFinite(n)) return n > 0 ? "+Inf" : "-Inf";
    const s = String(n);
    if (!/e/i.test(s)) return s;
    return n.toLocaleString("en-US", { useGrouping: false, maximumFractionDigits: 20 });
  }
  function text(v) {
    switch (v.k) {
      case "n":
        return formatNumber(v.n);
      case "b":
        return String(v.b);
      case "l":
        return "";
      case "s":
        return v.s;
    }
  }
  function truthy(v) {
    switch (v.k) {
      case "b":
        return v.b;
      case "n":
        return v.n !== 0 && !Number.isNaN(v.n);
      case "s":
        return v.s !== "" && v.s !== "false";
      case "l":
        return false;
    }
  }
  var notANumber = (v) => v.k === "n" && Number.isNaN(v.n);
  function parseFloatGo(s) {
    if (/^[+-]?(inf|infinity)$/i.test(s)) return s.startsWith("-") ? -Infinity : Infinity;
    if (/^[+-]?nan$/i.test(s)) return NaN;
    if (!/^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$/.test(s)) return void 0;
    return Number(s);
  }
  function finiteNumber(s) {
    const f = parseFloatGo(s.trim());
    return f === void 0 || !Number.isFinite(f) ? void 0 : f;
  }
  function numOf(v) {
    if (v.k === "n") return v.n;
    if (v.k === "s") return finiteNumber(v.s) ?? NaN;
    return NaN;
  }
  function compareScalars(op, a, b) {
    let c = 0;
    const fa = parseFloatGo(a);
    const fb = parseFloatGo(b);
    if (fa !== void 0 && fb !== void 0) {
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
  var shortName = (v) => v.slice(v.indexOf(".") + 1);
  function evalNode(x, env) {
    const args = x.args ?? [];
    switch (x.kind) {
      case "str":
        return str(x.text ?? "");
      case "num":
        return num(x.num ?? 0);
      case "var": {
        const v = env.variable(x.text ?? "");
        if (v === void 0) throw new Error(`$${shortName(x.text ?? "")} is not bound`);
        return Array.isArray(v) ? lst(v) : str(v);
      }
      case "word": {
        const f = env.field?.(x.text ?? "");
        return str(f !== void 0 ? f : x.text ?? "");
      }
      case "list":
        return lst(args.map((a) => text(evalNode(a, env))));
      case "not": {
        const v = evalNode(args[0], env);
        if (notANumber(v)) return bool(false);
        return bool(!truthy(v));
      }
      case "bin":
        return evalBin(x, env);
      case "call":
        return evalCall(x, env);
    }
    throw new Error(`unknown expression ${JSON.stringify(x.kind)}`);
  }
  function sameList(a, b) {
    return a.length === b.length && a.every((v, i) => v === b[i]);
  }
  function evalBin(x, env) {
    const args = x.args ?? [];
    const op = x.text ?? "";
    const l = evalNode(args[0], env);
    if (op === "and") return truthy(l) ? bool(truthy(evalNode(args[1], env))) : bool(false);
    if (op === "or") return truthy(l) ? bool(true) : bool(truthy(evalNode(args[1], env)));
    const r = evalNode(args[1], env);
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
  var ARITY = {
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
    same_relative_order: 2
  };
  function evalCall(x, env) {
    const fn = x.text ?? "";
    const argv = (x.args ?? []).map((a) => evalNode(a, env));
    if (!(fn in ARITY)) throw new Error(`unknown function ${JSON.stringify(fn)}`);
    if (argv.length < ARITY[fn]) throw new Error(`${fn}() needs ${ARITY[fn]} arguments`);
    const list = (i) => {
      const a = argv[i];
      if (a.k !== "l") throw new Error(`${fn}() argument ${i + 1} must be a list`);
      return a.l;
    };
    const t = (i) => text(argv[i]);
    switch (fn) {
      case "trim":
        return str(t(0).trim());
      case "lower":
        return str(t(0).toLowerCase());
      case "len":
        return num([...t(0)].length);
      case "contains":
        return bool(argv[0].k === "l" ? list(0).includes(t(1)) : t(0).includes(t(1)));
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
          const less = desc ? compareScalars(">", xs[i], xs[i - 1]) : compareScalars("<", xs[i], xs[i - 1]);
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
  function evalWhere(expr, env) {
    const v = evalNode(expr, env);
    if (v.k !== "b") throw new Error("not a condition");
    return v.b;
  }
  function renderExpr(x) {
    const args = x.args ?? [];
    const sub = (a) => a.kind === "bin" ? `(${renderExpr(a)})` : renderExpr(a);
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
        return `not ${sub(args[0])}`;
      case "call":
        return `${x.text}(${args.map(renderExpr).join(", ")})`;
      case "bin": {
        const side = (a) => a.kind === "bin" && !(a.text === x.text && (x.text === "and" || x.text === "or")) ? `(${renderExpr(a)})` : renderExpr(a);
        return `${side(args[0])} ${x.text} ${side(args[1])}`;
      }
    }
    return "?";
  }
  function exprRefs(x, out = { vars: [], words: [] }) {
    if (x.kind === "var" && x.text && !out.vars.includes(x.text)) out.vars.push(x.text);
    if (x.kind === "word" && x.text && !out.words.includes(x.text)) out.words.push(x.text);
    for (const a of x.args ?? []) exprRefs(a, out);
    return out;
  }

  // src/procedure.ts
  var show = (v) => Array.isArray(v) ? v.join(", ") : v;
  var sameValue = (a, b) => Array.isArray(a) || Array.isArray(b) ? Array.isArray(a) && Array.isArray(b) && a.length === b.length && a.every((x, i) => x === b[i]) : a === b;
  var DEFAULT_WITHIN_MS = 5e3;
  var WRITE_METHODS = /* @__PURE__ */ new Set(["POST", "PUT", "PATCH", "DELETE"]);
  var MAX_LISTED = 8;
  var sleep2 = (ms) => new Promise((r) => setTimeout(r, ms));
  var StepFailure = class extends Error {
    constructor(want, saw) {
      super(saw);
      this.want = want;
      this.saw = saw;
    }
  };
  function numeric(s) {
    return s.trim() === "" ? NaN : Number(s);
  }
  function compare(have, want, op, ci) {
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
  function judge(raw, pred, vars, canBind = true) {
    if (raw === void 0) return null;
    let want;
    if (pred.var) {
      const bound = vars[pred.var];
      if (bound === void 0) {
        return canBind && pred.op === "=" && raw !== "" ? { ...vars, [pred.var]: raw } : null;
      }
      want = show(bound);
    } else {
      want = interpolate(pred.value ?? "", vars);
    }
    return compare(raw, want, pred.op, pred.ci) ? vars : null;
  }
  function judgeAll(preds, read, vars, canBind = true) {
    let v = vars;
    for (const p of preds ?? []) {
      v = judge(read(p), p, v, canBind);
      if (!v) return null;
    }
    return v;
  }
  function domValue(el, e) {
    const v = extract(el, e);
    return v === "" ? void 0 : v;
  }
  function docOrder(a, b) {
    const p = a.compareDocumentPosition(b);
    return p & 4 ? -1 : p & 2 ? 1 : 0;
  }
  function candidates(part, scope) {
    const seen = /* @__PURE__ */ new Set();
    const out = [];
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
  function findMatches(q, vars, opts = {}) {
    const out = [];
    const seen = /* @__PURE__ */ new Set();
    const parts = q.parts ?? [];
    const walk = (i, scope, v) => {
      const part = parts[i];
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
  function jsonValue(body, path) {
    if (body === void 0) return void 0;
    if (!path) return body;
    let cur;
    try {
      cur = JSON.parse(body);
    } catch {
      return void 0;
    }
    for (const seg of path.split(".")) {
      if (Array.isArray(cur) && /^\d+$/.test(seg)) cur = cur[Number(seg)];
      else if (cur !== null && typeof cur === "object" && Object.prototype.hasOwnProperty.call(cur, seg)) {
        cur = cur[seg];
      } else return void 0;
    }
    if (cur === void 0 || cur === null) return void 0;
    if (typeof cur === "string") return cur;
    if (typeof cur === "number" || typeof cur === "boolean") return String(cur);
    return JSON.stringify(cur);
  }
  function exchangeValue(ex, e, route) {
    let v;
    switch (e.kind) {
      case "route":
      case "query": {
        let search = "";
        try {
          search = new URL(ex.url).search;
        } catch {
        }
        return urlValue(e, requestPath(route), ex.path, search);
      }
      case "status":
        v = ex.status === void 0 ? void 0 : String(ex.status);
        break;
      case "json":
        v = jsonValue(e.from === "req.body" ? ex.reqBody : e.from === "rsp.body" ? ex.rspBody : void 0, e.path);
        break;
      case "header": {
        const headers = e.from === "req.headers" ? ex.reqHeaders : e.from === "rsp.headers" ? ex.rspHeaders : void 0;
        v = headers?.[(e.path ?? "").toLowerCase()];
        break;
      }
      default:
        v = void 0;
    }
    return v === void 0 || !e.pattern ? v : applyPattern(v, e.pattern);
  }
  function routeParams(pattern, path) {
    const norm = (p) => {
      const bare = p.split("#")[0].split("?")[0];
      const trimmed = bare.length > 1 && bare.endsWith("/") ? bare.slice(0, -1) : bare;
      return trimmed || "/";
    };
    const pat = norm(pattern);
    const pth = norm(path);
    if (pat === "/") return pth === "/" ? {} : void 0;
    const names = [];
    const rx = "^" + pat.split("/").filter((s) => s.length > 0).map((seg) => {
      if (seg === "**") {
        return "(?:/.+)?";
      }
      if (seg === "*") {
        names.push(void 0);
        return "/([^/]+)";
      }
      if (seg.startsWith(":")) {
        names.push(seg.slice(1));
        return "/([^/]+)";
      }
      return "/" + seg.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
    }).join("") + "$";
    const m = new RegExp(rx).exec(pth);
    if (!m) return void 0;
    const out = {};
    names.forEach((n, i) => {
      const v = m[i + 1];
      if (n && v !== void 0) {
        try {
          out[n] = decodeURIComponent(v);
        } catch {
          out[n] = v;
        }
      }
    });
    return out;
  }
  function urlValue(e, route, pathname, search) {
    let v;
    if (e.kind === "route") v = routeParams(route, pathname)?.[e.path ?? ""];
    else if (e.kind === "query") v = new URLSearchParams(search).get(e.path ?? "") ?? "";
    else return void 0;
    return v === void 0 || !e.pattern ? v : applyPattern(v, e.pattern);
  }
  function requestPath(route) {
    return route.replace(/^[a-z][a-z0-9+.-]*:\/\/[^/]+/i, "");
  }
  function requestMatches(req, ex) {
    if (req.method && req.method.toUpperCase() !== ex.method) return false;
    return routeMatches(requestPath(req.route), ex.path);
  }
  var MODIFIERS = {
    control: "ctrlKey",
    ctrl: "ctrlKey",
    meta: "metaKey",
    cmd: "metaKey",
    command: "metaKey",
    shift: "shiftKey",
    alt: "altKey",
    option: "altKey",
    controlormeta: "controlOrMeta",
    ctrlormeta: "controlOrMeta"
  };
  function isMac() {
    return typeof navigator !== "undefined" && String(navigator.platform ?? "").includes("Mac");
  }
  function parseChord(chord) {
    let mods;
    let key;
    if (chord.length > 1 && chord.endsWith("++")) {
      key = "+";
      mods = chord.slice(0, -2).split("+");
    } else {
      const i = chord.lastIndexOf("+");
      key = i > 0 ? chord.slice(i + 1) : chord;
      mods = i > 0 ? chord.slice(0, i).split("+") : [];
    }
    const init = { key, bubbles: true, cancelable: true };
    for (const m of mods.filter(Boolean)) {
      const flag = MODIFIERS[m.toLowerCase()];
      if (!flag) throw new StepFailure(void 0, `unknown key modifier "${m}" in "${chord}"`);
      init[flag === "controlOrMeta" ? isMac() ? "metaKey" : "ctrlKey" : flag] = true;
    }
    return { key, init };
  }
  function partName(part) {
    if (part.name) return part.name;
    const loc = part.locators[0] ?? "*";
    const m = /^\[[\w-]+\s*=\s*["']?([^"'\]]+)["']?\]$/.exec(loc);
    return m ? m[1] : loc;
  }
  function clip(s, n = 40) {
    return s.length > n ? s.slice(0, n - 1) + "\u2026" : s;
  }
  function describeElement(el, part) {
    const props = [];
    const seen = /* @__PURE__ */ new Set();
    for (const p of part.preds ?? []) {
      const key = p.property ?? p.extractor.attr ?? p.extractor.kind;
      if (seen.has(key)) continue;
      seen.add(key);
      const v = extract(el, p.extractor);
      if (v !== "") props.push(`${key}=${clip(v)}`);
    }
    return [partName(part), ...props].join(" ");
  }
  function listElements(els, part) {
    const shown = els.slice(0, MAX_LISTED).map((el) => describeElement(el, part));
    const more = els.length > MAX_LISTED ? ` (+${els.length - MAX_LISTED} more)` : "";
    return shown.join("; ") + more;
  }
  function sawForQuery(q, vars) {
    const parts = q.parts ?? [];
    const last = parts[parts.length - 1];
    if (!last) return "an empty query";
    const els = candidates(last, document);
    if (els.length) return listElements(els, last);
    let msg = `no ${partName(last)} on the page`;
    if (parts.length > 1) {
      for (let i = parts.length - 2; i >= 0; i--) {
        if (findMatches({ parts: parts.slice(0, i + 1) }, vars).length) {
          return `${msg}; the deepest ancestor that matched is ${partName(parts[i])}`;
        }
      }
      msg += `; none of its ancestors matched either (starting at ${partName(parts[0])})`;
    }
    return msg;
  }
  function sawForExchanges(since, req, matching) {
    const recent = exchanges().filter((e) => e.seq > since);
    if (!recent.length) return "no requests since the last action";
    const line = (e) => {
      const state = e.failed ? "failed" : e.end === void 0 ? "pending" : String(e.status);
      const note = matching.has(e.seq) ? " (matches, but its conditions were not met)" : "";
      return `${e.method} ${e.path} ${state}${note}`;
    };
    const shown = recent.slice(-MAX_LISTED).map(line).join("; ");
    return recent.length > MAX_LISTED ? `${shown} (last ${MAX_LISTED} of ${recent.length})` : shown;
  }
  var WhereCheck = class {
    constructor(step) {
      this.step = step;
      __publicField(this, "rejected");
    }
    /** Forget the last poll's rejection. */
    reset() {
      this.rejected = void 0;
    }
    accept(vars, field) {
      const expr = this.step.where;
      if (!expr) return true;
      const env = { variable: (n) => vars[n], field };
      let error;
      try {
        if (evalWhere(expr, env)) return true;
      } catch (e) {
        error = e instanceof Error ? e.message : String(e);
      }
      const refs = exprRefs(expr);
      const withs = [
        ...refs.vars.filter((v) => vars[v] !== void 0).map((v) => `${v.slice(v.indexOf(".") + 1)}=${showList(vars[v])}`),
        ...refs.words.filter((w) => field?.(w) !== void 0).map((w) => `${w}=${field(w)}`)
      ];
      this.rejected = `where: ${renderExpr(expr)}` + (error ? ` (${error})` : "") + (withs.length ? ` with ${withs.join(", ")}` : "");
      return false;
    }
    /** Why the last candidate was rejected, if one was. */
    saw() {
      return this.rejected;
    }
  };
  var showList = (v) => Array.isArray(v) ? `[${v.join(", ")}]` : v;
  async function waitFor(run, step, probe, { hold = 0, after = 0 } = {}) {
    const poll = run.opts.pollMs;
    const start = Date.now();
    const deadline = start + Math.max(step.withinMs || DEFAULT_WITHIN_MS, after + poll);
    let heldSince = 0;
    let everHeld = false;
    for (; ; ) {
      if (run.opts.signal?.aborted) throw new StepFailure(void 0, "the call was aborted");
      const now = Date.now();
      const v = now - start >= after ? probe() : void 0;
      if (v !== void 0) {
        everHeld = true;
        heldSince || (heldSince = now);
        if (now - heldSince >= hold) return { value: v, everHeld };
      } else {
        heldSince = 0;
      }
      if (!heldSince && now >= deadline) return { everHeld };
      await sleep2(heldSince ? Math.max(1, Math.min(poll, hold - (now - heldSince))) : poll);
    }
  }
  function substitute(label, step, run) {
    const vars = run.vars;
    const frames = /* @__PURE__ */ new Set();
    const note = (id) => {
      if (id) frames.add(id.split(".")[0]);
    };
    const noteTemplate = (t) => {
      for (const m of (t ?? "").matchAll(/\{\{\s*([\w.]+)\s*\}\}/g)) note(m[1]);
    };
    const notePreds = (preds) => {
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
    const byName = (name) => {
      const get = (k) => vars[k] === void 0 ? void 0 : show(vars[k]);
      for (const f of frames) if (get(`${f}.${name}`) !== void 0) return get(`${f}.${name}`);
      for (const pv of [...run.tool.procedure?.params ?? [], ...run.tool.procedure?.returns ?? []]) {
        if (pv.name === name && get(pv.var) !== void 0) return get(pv.var);
      }
      const keys = Object.keys(vars).filter((k) => k.endsWith(`.${name}`)).sort((a, b) => parseInt(a) - parseInt(b));
      return keys.length ? get(keys[0]) : void 0;
    };
    return label.replace(/\{\{\s*([\w.]+)\s*\}\}/g, (m, k) => vars[k] === void 0 ? m : show(vars[k])).replace(/\$([A-Za-z_]\w*)/g, (m, n) => byName(n) ?? m);
  }
  function stepLabel(step) {
    return step.label || [step.op, step.kind].filter(Boolean).join(" ");
  }
  async function findTarget(run, step, q) {
    const { value } = await waitFor(run, step, () => {
      const ms = findMatches(q, run.vars);
      return ms.find((m) => isActionable(m.el)) ?? ms[0];
    });
    if (!value) throw new StepFailure(void 0, sawForQuery(q, run.vars));
    return value;
  }
  async function runAct(run, step) {
    const vars = run.vars;
    const kind = step.kind ?? "";
    const mark = networkMark();
    run.firstActMark ?? (run.firstActMark = mark);
    run.actMark = mark;
    if (kind === "key") {
      const { key, init } = parseChord(interpolate(step.key ?? "", vars));
      if (!key) throw new StepFailure(void 0, "no key given");
      let el2 = null;
      if (step.in) {
        const m2 = await findTarget(run, step, step.in);
        Object.assign(vars, m2.vars);
        el2 = m2.el;
        el2.focus?.();
      } else {
        el2 = document.activeElement ?? document.body;
      }
      el2.dispatchEvent(new KeyboardEvent("keydown", init));
      el2.dispatchEvent(new KeyboardEvent("keyup", { ...init, cancelable: false }));
      return;
    }
    if (!step.query) throw new StepFailure(void 0, `${kind || "act"} has no target`);
    const m = await findTarget(run, step, step.query);
    Object.assign(vars, m.vars);
    const el = m.el;
    switch (kind) {
      case "click":
        await clickElement(el);
        return;
      case "hover": {
        const make = (type, bubbles) => type.startsWith("pointer") && typeof PointerEvent !== "undefined" ? new PointerEvent(type, { bubbles, composed: true, pointerType: "mouse", isPrimary: true, pointerId: 1 }) : new MouseEvent(type, { bubbles, composed: true });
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
        if (!form) throw new StepFailure(void 0, `${partName(step.query.parts[step.query.parts.length - 1])} is not in a form`);
        if (typeof form.requestSubmit === "function") form.requestSubmit();
        else form.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
        return;
      }
      default:
        throw new StepFailure(void 0, `unsupported act "${kind}"`);
    }
  }
  async function runQueryWait(run, step, negate) {
    const q = step.query;
    if (!q) throw new StepFailure(void 0, "no query");
    let lastMatches = [];
    const where = new WhereCheck(step);
    const { value, everHeld } = await waitFor(
      run,
      step,
      () => {
        where.reset();
        lastMatches = findMatches(q, run.vars, { accept: (v) => where.accept(v) });
        if (negate) return lastMatches.length === 0 ? [] : void 0;
        return lastMatches.length ? lastMatches : void 0;
      },
      { hold: step.holdMs ?? 0, after: step.afterMs ?? 0 }
    );
    if (!value) {
      const parts = q.parts ?? [];
      const last = parts[parts.length - 1];
      let saw;
      if (where.saw() && !lastMatches.length) saw = where.saw();
      else if (negate && lastMatches.length && last) saw = `still present: ${listElements(lastMatches.map((m) => m.el), last)}`;
      else saw = sawForQuery(q, run.vars);
      if (everHeld && step.holdMs) saw += ` (it held, but not for ${step.holdMs}ms)`;
      throw new StepFailure(void 0, saw);
    }
    if (!negate && value[0]) Object.assign(run.vars, value[0].vars);
  }
  async function runRoute(run, step) {
    const route = step.route ?? "";
    const where = new WhereCheck(step);
    const { value } = await waitFor(run, step, () => {
      where.reset();
      if (!routeMatches(route, location.pathname)) return void 0;
      const v = judgeAll(step.preds, (p) => urlValue(p.extractor, route, location.pathname, location.search), run.vars);
      return v && where.accept(v) ? v : void 0;
    });
    if (!value) {
      if (where.saw()) throw new StepFailure(void 0, where.saw());
      const here = location.pathname + location.search;
      throw new StepFailure(void 0, routeMatches(route, location.pathname) ? `the URL is ${here}, which doesn't carry what the step needs` : `the path is ${here}`);
    }
    Object.assign(run.vars, value);
  }
  function exchangeFields(step, ex, route) {
    return (name) => {
      const e = step.fields?.[name];
      return e ? exchangeValue(ex, e, route) ?? "" : void 0;
    };
  }
  function judgeExchange(run, step, req, ex, where) {
    const nv = judgeAll(step.preds, (p) => exchangeValue(ex, p.extractor, req.route), run.vars);
    if (!nv) return void 0;
    return where.accept(nv, exchangeFields(step, ex, req.route)) ? nv : void 0;
  }
  async function runNetwork(run, step) {
    const req = step.request;
    if (!req) throw new StepFailure(void 0, "no request");
    const wantResponse = step.kind === "response";
    const nearMisses = /* @__PURE__ */ new Set();
    const where = new WhereCheck(step);
    const { value } = await waitFor(run, step, () => {
      where.reset();
      for (const ex of exchanges()) {
        if (ex.seq <= run.actMark || run.consumed.has(ex.seq) || !requestMatches(req, ex)) continue;
        if (wantResponse && (ex.end === void 0 || ex.failed)) continue;
        const nv = judgeExchange(run, step, req, ex, where);
        if (nv) return { ex, vars: nv };
        nearMisses.add(ex.seq);
      }
      return void 0;
    });
    if (!value) {
      const listing = sawForExchanges(run.actMark, req, nearMisses);
      throw new StepFailure(void 0, where.saw() ? `${where.saw()}; ${listing}` : listing);
    }
    run.consumed.add(value.ex.seq);
    Object.assign(run.vars, value.vars);
  }
  function runWithout(run, step) {
    const req = step.request;
    if (!req) throw new StepFailure(void 0, "no request");
    const mark = run.spans.get(step.span ?? "");
    if (mark === void 0) throw new StepFailure(void 0, `there is no span "${step.span}"`);
    const wantResponse = step.kind === "response";
    const where = new WhereCheck(step);
    for (const ex of exchanges()) {
      if (ex.seq <= mark || !requestMatches(req, ex)) continue;
      if (wantResponse && (ex.end === void 0 || ex.failed)) continue;
      if (judgeExchange(run, step, req, ex, where)) {
        const state = ex.failed ? "failed" : ex.end === void 0 ? "pending" : String(ex.status);
        throw new StepFailure(`no ${substitute(stepLabel(step), step, run)} during the span`, `${ex.method} ${ex.path} ${state}`);
      }
    }
  }
  async function runList(run, step) {
    const q = step.query;
    if (!q || !step.extractor || !step.var) throw new StepFailure(void 0, "a list needs a query, an extractor and a variable");
    const ex = step.extractor;
    const read = () => {
      const out = [];
      for (const m of findMatches(q, run.vars, { canBind: false })) {
        const v = domValue(m.el, ex);
        if (v !== void 0) out.push(v);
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
      return where.accept({ ...run.vars, [step.var]: list }) ? list : void 0;
    });
    if (!value) throw new StepFailure(void 0, where.saw() ?? "the list never held");
    run.vars[step.var] = value;
  }
  function runEnter(run, binds) {
    for (const b of binds) {
      const from = b.from ? run.vars[b.from] : void 0;
      if (from !== void 0) run.vars[b.to] = from;
      else if (b.value) {
        const v = interpolate(b.value, run.vars);
        if (v !== "") run.vars[b.to] = v;
      }
    }
  }
  function nameOf(run, v) {
    const pv = [...run.tool.procedure?.params ?? [], ...run.tool.procedure?.returns ?? []].find((p) => p.var === v);
    return pv ? pv.name : v;
  }
  function runLeave(run, binds) {
    for (const b of binds) {
      const from = b.from ? run.vars[b.from] : void 0;
      if (from === void 0) continue;
      const to = run.vars[b.to];
      if (to === void 0) run.vars[b.to] = from;
      else if (!sameValue(to, from)) {
        throw new StepFailure(`${nameOf(run, b.to)} = ${showList(to)}`, `${nameOf(run, b.from)} = ${showList(from)}`);
      }
    }
  }
  async function runStep2(run, step) {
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
        throw new StepFailure(void 0, `unsupported observe "${step.kind}"`);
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
    throw new StepFailure(void 0, `unsupported step "${step.op}"`);
  }
  function endState(step, run) {
    const label = substitute(stepLabel(step), step, run).replace(/^state:\s*/, "");
    return step.negate ? `no ${label}` : label;
  }
  function wroteSince(mark) {
    return exchanges().some((e) => e.seq > mark && WRITE_METHODS.has(e.method));
  }
  function pressEscape() {
    const el = document.activeElement ?? document.body;
    el.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", code: "Escape", bubbles: true, cancelable: true }));
    el.dispatchEvent(new KeyboardEvent("keyup", { key: "Escape", code: "Escape", bubbles: true, cancelable: true }));
  }
  async function checkNow(run, steps, withinMs) {
    const probe = { ...run, vars: { ...run.vars } };
    for (const s of steps) {
      const step = { ...s, withinMs, holdMs: 0, afterMs: 0 };
      try {
        await runStep2(probe, step);
      } catch (e) {
        const f = e instanceof StepFailure ? e : new StepFailure(void 0, String(e));
        return { want: f.want ?? substitute(stepLabel(s), s, probe), saw: f.saw };
      }
    }
    return void 0;
  }
  async function runProcedure(tool, args = {}, options = {}) {
    const proc = tool.procedure;
    const log = options.log ?? ((line) => console.info(`[sightkick] ${line}`));
    const run = {
      tool,
      vars: {},
      opts: { ...options, pollMs: options.pollMs ?? 100 },
      actMark: networkMark(),
      firstActMark: void 0,
      consumed: /* @__PURE__ */ new Set(),
      spans: /* @__PURE__ */ new Map()
    };
    const toolNames = async () => {
      try {
        return options.tools ? await options.tools() : void 0;
      } catch {
        return void 0;
      }
    };
    const before = await toolNames();
    let failed;
    let already = false;
    let saved;
    const steps = proc?.steps ?? [];
    try {
      if (!proc) throw new StepFailure("a procedure", "this tool has none");
      for (const p of proc.params ?? []) {
        const v = args[p.name];
        if (v !== void 0 && v !== null) run.vars[p.var] = String(v);
        else if (p.required) throw new StepFailure(p.name, "not supplied");
      }
      if (proc.requires?.steps.length) {
        const miss = await checkNow(run, proc.requires.steps, 300);
        if (miss) {
          failed = {
            step: `requires ${proc.requires.name}`,
            want: `${proc.requires.name}: ${miss.want}`,
            saw: miss.saw
          };
          log(`${tool.name} needs ${failed.want} \u2014 saw ${failed.saw}`);
        }
      }
      if (!failed && proc.already?.length && !await checkNow(run, proc.already, 1)) {
        already = true;
        log(`${tool.name}: already so (${proc.already.map((s) => endState(s, run)).join("; ")})`);
      }
      for (let i = 0; i < steps.length && !failed && !already; i++) {
        const step = steps[i];
        const label = stepLabel(step);
        const t0 = Date.now();
        try {
          await runStep2(run, step);
        } catch (e) {
          const f = e instanceof StepFailure ? e : new StepFailure(void 0, `error: ${e instanceof Error ? e.message : String(e)}`);
          failed = { step: label, want: f.want ?? substitute(label, step, run), saw: f.saw };
          log(`${tool.name} step ${i + 1}/${steps.length} FAILED: ${failed.want} \u2014 saw ${failed.saw}`);
          break;
        }
        log(`${tool.name} step ${i + 1}/${steps.length} ok: ${substitute(label, step, run)} (${Date.now() - t0}ms)`);
        if (step.op === "observe" && step.kind === "response" && WRITE_METHODS.has((step.request?.method ?? "").toUpperCase())) {
          saved = substitute(label, step, run);
        }
      }
    } catch (e) {
      const f = e instanceof StepFailure ? e : new StepFailure(void 0, String(e));
      failed = { step: "arguments", want: f.want ?? "the call to be valid", saw: f.saw };
      log(`${tool.name} FAILED: ${failed.want} \u2014 ${failed.saw}`);
    }
    await sleep2(options.settleMs ?? 300);
    let tidied;
    if (failed && !saved && run.firstActMark !== void 0 && !wroteSince(run.firstActMark)) {
      pressEscape();
      tidied = "pressed Escape to close what the call had opened";
      log(`${tool.name}: ${tidied}`);
      await sleep2(options.settleMs ?? 300);
    }
    const values = {};
    for (const r of proc?.returns ?? []) {
      const v = run.vars[r.var];
      if (v !== void 0) values[r.name] = v;
    }
    let outcome = "done";
    if (failed) {
      const first = run.firstActMark;
      const wrote = first !== void 0 && wroteSince(first);
      outcome = saved ? "done" : wrote ? "unknown" : "not_done";
    }
    const result = { outcome, tool: tool.name, values, page: { path: location.pathname } };
    if (tidied) result.tidied = tidied;
    if (already) {
      result.already = true;
      result.message = `already so, nothing to do: ${(proc?.already ?? []).map((s) => endState(s, run)).join("; ")}`;
    }
    if (failed) {
      result.failed = failed;
      result.message = saved ? `${tool.name} was saved (${saved}), but then "${failed.want}" didn't hold: saw ${failed.saw}` : `${tool.name} stopped at "${failed.want}": saw ${failed.saw}` + (outcome === "unknown" ? "; a write request had started, so the change may have been saved" : "");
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

  // src/boot.ts
  function detectMode() {
    return typeof window !== "undefined" && window.__sightkick_host != null ? "injected" : "direct";
  }
  function findTool(ir, name) {
    return ir?.tools.find((t) => t.name === name);
  }
  function toEnvelope(result) {
    return { content: [{ type: "text", text: JSON.stringify(result) }], isError: !result.ok };
  }
  function procedureEnvelope(result) {
    return { content: [{ type: "text", text: JSON.stringify(result) }], isError: result.outcome !== "done" };
  }
  function metaEnvelope(payload, isError = false) {
    return { content: [{ type: "text", text: JSON.stringify(payload) }], isError };
  }
  function fragmentStep(ir, ref) {
    if (!ir) return void 0;
    const dot = ref.lastIndexOf(".");
    if (dot < 0) return void 0;
    const idx = Number(ref.slice(dot + 1));
    if (!Number.isInteger(idx) || idx < 0) return void 0;
    const tool = ir.tools.find((t) => t.name === ref.slice(0, dot));
    return tool?.steps[idx];
  }
  function resolveFragmentRefs(ir, refs) {
    const steps = [];
    const unknown = [];
    for (const ref of refs) {
      const step = fragmentStep(ir, ref);
      if (step) steps.push(step);
      else unknown.push(ref);
    }
    return { steps, unknown };
  }
  function projectExecStatus(status, refs) {
    return {
      done: status.done,
      completedThrough: status.completedThrough,
      total: status.total,
      interrupt: status.interrupt,
      remaining: refs.slice(status.completedThrough),
      remainingView: status.remainingView
    };
  }
  var historyPatched = false;
  function patchHistory() {
    if (historyPatched || typeof history === "undefined" || typeof window === "undefined") return;
    historyPatched = true;
    const wrap = (orig) => function(data, unused, url) {
      const r = orig.call(this, data, unused, url);
      window.dispatchEvent(new Event("sightkick:navigate"));
      return r;
    };
    history.pushState = wrap(history.pushState.bind(history));
    history.replaceState = wrap(history.replaceState.bind(history));
  }
  function boot(initial, opts = {}) {
    const ctx = ensureModelContext();
    const currentPath = () => opts.currentPath ?? (typeof window !== "undefined" ? window.location.pathname : "/");
    installNetworkObserver();
    const registrations = /* @__PURE__ */ new Map();
    let registeredOn;
    let registered = [];
    const unregisterAll = () => {
      for (const r of registrations.values()) r.controller.abort();
      registrations.clear();
      registered = [];
    };
    const liveToolNames = async () => {
      try {
        const target = liveCtx();
        if (target) return (await target.getTools()).map((t) => t.name);
      } catch {
      }
      return registered.map((t) => t.name);
    };
    const sameTool = (a, b) => a === b || JSON.stringify(a) === JSON.stringify(b);
    const registerTool = (target, tool) => {
      const controller = new AbortController();
      registrations.set(tool.name, { controller, tool });
      Promise.resolve(
        target.registerTool(
          {
            name: tool.name,
            description: tool.description ?? "",
            inputSchema: tool.inputSchema,
            // The path is read per call: the registration outlives path changes.
            execute: async (args, options) => {
              if (tool.procedure) {
                try {
                  return procedureEnvelope(await runProcedure(tool, args ?? {}, { signal: options?.signal, tools: liveToolNames }));
                } catch (e) {
                  return metaEnvelope({ error: `${tool.name} failed: ${describeError(e)}` }, true);
                }
              }
              return toEnvelope(await runTool(tool, args, { signal: options?.signal, currentPath: currentPath() }));
            }
          },
          { signal: controller.signal }
        )
      ).catch((e) => console.warn(`[sightkick] registerTool "${tool.name}" rejected: ${describeError(e)}`));
    };
    const refresh = () => {
      const ir = api.ir;
      const target = liveCtx();
      if (!ir || !target) {
        unregisterAll();
        return;
      }
      const path = currentPath();
      if (registeredOn && registeredOn !== target) unregisterAll();
      registeredOn = target;
      const wanted = /* @__PURE__ */ new Map();
      for (const tool of ir.tools) if (toolOffered(tool, path)) wanted.set(tool.name, tool);
      for (const [name, reg] of [...registrations]) {
        const next = wanted.get(name);
        if (!next || !sameTool(reg.tool, next)) {
          reg.controller.abort();
          registrations.delete(name);
        }
      }
      for (const [name, tool] of wanted) if (!registrations.has(name)) registerTool(target, tool);
      registered = [...wanted.values()].map((t) => ({ name: t.name, description: t.description }));
    };
    const currentFragments = () => {
      const ir = api.ir;
      if (!ir) return [];
      return scopedFragments(ir, currentPath());
    };
    const metaControllers = [];
    let metaRegistered = false;
    const liveCtx = () => typeof document !== "undefined" && document.modelContext || ctx;
    const registerMetaTool = async (def) => {
      const target = liveCtx();
      if (!target) return;
      const controller = new AbortController();
      metaControllers.push(controller);
      try {
        await target.registerTool(def, { signal: controller.signal });
      } catch (e) {
        console.warn(`[sightkick] registerTool "${def.name}" rejected: ${describeError(e)}`);
      }
    };
    const registerMetaTools = async () => {
      if (metaRegistered || !ctx) return;
      metaRegistered = true;
      let present = /* @__PURE__ */ new Set();
      try {
        const target = liveCtx();
        if (target) present = new Set((await target.getTools()).map((t) => t.name));
      } catch {
      }
      if (!present.has("exec_actions")) {
        await registerMetaTool({
          name: "exec_actions",
          description: "Run an ordered list of action fragments resumably. Pass fragment ids (from get_fragments) in `refs` and any parameter values in `args`. Returns how far it got; if an action is interrupted (e.g. an unexpected modal, a missing field), it STOPS instead of hanging and returns the reason plus the remaining fragment refs. Handle the interruption (dismiss the modal, call another tool), then call exec_actions again with the returned `remaining` refs to resume where it left off.",
          inputSchema: {
            type: "object",
            properties: {
              refs: {
                type: "array",
                items: { type: "string" },
                description: 'Fragment ids to run in order, e.g. ["set_contact.0", "set_contact.1"].'
              },
              args: {
                type: "object",
                description: "Parameter values the fragments interpolate (see each fragment's `uses`)."
              }
            },
            required: ["refs"]
          },
          execute: async (rawArgs, options) => {
            try {
              const refs = Array.isArray(rawArgs?.refs) ? rawArgs.refs.map(String) : [];
              const callArgs = rawArgs?.args ?? {};
              if (!api.ir) return metaEnvelope({ error: "no IR loaded" }, true);
              if (!refs.length) return metaEnvelope({ error: "exec_actions needs a non-empty `refs` array" }, true);
              const { steps, unknown } = resolveFragmentRefs(api.ir, refs);
              if (unknown.length) {
                return metaEnvelope(
                  { error: `unknown fragment ref(s): ${unknown.join(", ")}`, hint: "call get_fragments for valid ids" },
                  true
                );
              }
              const status = await execActions(steps, callArgs, { signal: options?.signal, currentPath: currentPath() });
              return metaEnvelope(projectExecStatus(status, refs), !status.done);
            } catch (e) {
              return metaEnvelope({ error: `exec_actions failed: ${describeError(e)}` }, true);
            }
          }
        });
      }
      if (!present.has("get_fragments")) {
        await registerMetaTool({
          name: "get_fragments",
          description: "List the action fragments available on the current view. Each is a pluckable step {id, tool, op, label, uses}: `label` reads in component/view vocabulary, `uses` names the parameters it needs. Compose an ordered list of `id`s and pass them to exec_actions.",
          inputSchema: { type: "object", properties: {} },
          execute: async () => {
            try {
              return metaEnvelope({ fragments: currentFragments() });
            } catch (e) {
              return metaEnvelope({ error: `get_fragments failed: ${describeError(e)}` }, true);
            }
          }
        });
      }
    };
    const api = {
      mode: detectMode(),
      ir: null,
      modelContext: ctx,
      polyfilled: isPolyfilled(ctx),
      load(ir) {
        this.ir = ir;
        refresh();
        registerMetaTools();
        console.info(
          `[sightkick] loaded IR "${ir.name}" (${ir.tools.length} tools, ${this.mode}, ${this.polyfilled ? "polyfilled" : "native"} modelContext)`
        );
      },
      tools() {
        return registered.slice();
      },
      refresh,
      call(name, args = {}, options) {
        const tool = findTool(this.ir, name);
        if (!tool) return Promise.resolve({ ok: false, message: `unknown tool "${name}"` });
        if (tool.procedure) {
          return runProcedure(tool, args, { signal: options?.signal, tools: liveToolNames }).then((r) => ({
            ok: r.outcome === "done",
            ...r.message ? { message: r.message } : {},
            procedure: r
          }));
        }
        return runTool(tool, args, options);
      },
      execActions(actions, args = {}, options) {
        return execActions(actions, args, options);
      },
      fragments() {
        return this.ir ? projectFragments(this.ir) : [];
      }
    };
    if (typeof window !== "undefined" && opts.currentPath === void 0) {
      let lastPath = currentPath();
      const onNav = () => {
        const p = currentPath();
        if (p !== lastPath) {
          lastPath = p;
          refresh();
        }
      };
      window.addEventListener("popstate", onNav);
      window.addEventListener("sightkick:navigate", onNav);
      patchHistory();
    }
    if (initial) api.load(initial);
    return api;
  }

  // src/channel.ts
  var IR_ATTR = "data-sightkick-ir";
  var HOST_ATTR = "data-sightkick-host";
  var IR_EVENT = "sightkick:ir";
  function loadFromDom(api) {
    if (typeof document === "undefined" || !document.documentElement) return false;
    const de = document.documentElement;
    const raw = de.getAttribute(IR_ATTR);
    if (!raw) return false;
    const host = de.getAttribute(HOST_ATTR);
    de.removeAttribute(IR_ATTR);
    de.removeAttribute(HOST_ATTR);
    try {
      const ir = JSON.parse(raw);
      if (host) {
        try {
          window.__sightkick_host = JSON.parse(host);
          api.mode = "injected";
        } catch {
        }
      }
      api.load(ir);
      return true;
    } catch (e) {
      console.warn("[sightkick] IR channel: bad payload", e);
      return false;
    }
  }
  function installIrChannel(api) {
    if (typeof document === "undefined") return;
    if (loadFromDom(api)) return;
    let tries = 0;
    const poll = setInterval(() => {
      if (loadFromDom(api) || ++tries > 40) clearInterval(poll);
    }, 50);
    document.addEventListener(
      IR_EVENT,
      () => {
        if (loadFromDom(api)) clearInterval(poll);
      },
      { once: true }
    );
  }

  // src/autoboot.ts
  installNetworkObserver();
  function hasModelContext(doc) {
    return doc.modelContext != null;
  }
  function whenBootable(run, opts = {}) {
    const doc = opts.doc ?? (typeof document !== "undefined" ? document : void 0);
    const win = opts.win ?? (typeof window !== "undefined" ? window : void 0);
    if (!doc || !win) return;
    if (doc.readyState !== "loading") {
      run();
      return;
    }
    const settleMs = opts.settleMs ?? 800;
    const nonNativeGraceMs = opts.nonNativeGraceMs ?? 500;
    const pollMs = opts.pollMs ?? 50;
    const now = opts.now ?? (() => Date.now());
    const t0 = now();
    let settleStart = 0;
    let done = false;
    const fire = () => {
      if (done) return;
      done = true;
      run();
    };
    const bootable = () => {
      if (!settleStart) {
        const loaded = doc.readyState === "complete";
        if (loaded && hasModelContext(doc)) {
          settleStart = now();
        } else if (loaded && now() - t0 >= nonNativeGraceMs) {
          settleStart = now();
        } else {
          return false;
        }
      }
      return now() - settleStart >= settleMs;
    };
    const tick = () => {
      if (done) return;
      if (bootable()) fire();
      else win.setTimeout(tick, pollMs);
    };
    doc.addEventListener("DOMContentLoaded", tick, { once: true });
    win.addEventListener("load", tick, { once: true });
    tick();
  }

  // src/client.ts
  function createClient(ctx = ensureModelContext()) {
    if (!ctx) throw new Error("createClient: no document.modelContext available");
    return {
      async listTools() {
        try {
          return await ctx.getTools();
        } catch (e) {
          throw new Error(`getTools failed: ${describeError(e)}`);
        }
      },
      async callTool(name, args = {}, options) {
        const tools = await ctx.getTools();
        const tool = tools.find((t) => t.name === name);
        if (!tool) throw new Error(`unknown tool "${name}"`);
        let raw;
        try {
          raw = await ctx.executeTool(tool, args, options);
        } catch (e) {
          throw new Error(`executeTool "${name}" failed: ${describeError(e)}`);
        }
        return typeof raw === "string" ? JSON.parse(raw) : raw;
      }
    };
  }

  // src/index.ts
  function isBootableDocument() {
    try {
      if (window.top !== window.self) return false;
    } catch {
      return false;
    }
    const proto = window.location.protocol;
    return proto === "http:" || proto === "https:";
  }
  if (typeof window !== "undefined" && isBootableDocument()) {
    whenBootable(() => {
      const api = boot(window.__sightkick_ir);
      window.__sightkick = api;
      if (!window.__sightkick_ir) installIrChannel(api);
    });
  }
})();
