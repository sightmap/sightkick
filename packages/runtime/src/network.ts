/**
 * The network observer: a passive record of the page's own fetch and
 * XMLHttpRequest exchanges, which a procedure's `observe request/response`
 * steps read. It only watches: return values, errors and timing on the page's
 * path are the original's, and the one extra await is the response clone it
 * reads in the background.
 *
 * The log lives on `globalThis` so a bundle injected twice into one page (as
 * `sightmap browser eval` does) shares one buffer and wraps fetch once.
 */

export interface Exchange {
  /** Monotonic start order (also the id). A step's "after the last act" is `seq > mark`. */
  seq: number;
  method: string;
  /** Absolute URL. */
  url: string;
  /** Pathname only: no origin, no query. */
  path: string;
  /** Date.now() at start. */
  start: number;
  /** Date.now() when the response (body included) finished or the request failed. */
  end?: number;
  status?: number;
  /** The request failed before a response (network error, abort). */
  failed?: boolean;
  reqBody?: string;
  rspBody?: string;
  /** Header names are lower-case. */
  reqHeaders: Record<string, string>;
  rspHeaders: Record<string, string>;
}

interface Recorder {
  seq: number;
  log: Exchange[];
}

const KEY = "__sightkick_net";
const WRAPPED = Symbol.for("sightkick.net.wrapped");
const MAX_EXCHANGES = 500;
/** Bodies larger than this are not read (a download is not a signal). */
const MAX_BODY = 1 << 20;

function recorder(): Recorder {
  const g = globalThis as unknown as Record<string, Recorder | undefined>;
  return (g[KEY] ??= { seq: 0, log: [] });
}

/** The recorded exchanges, oldest first. */
export function exchanges(): Exchange[] {
  return recorder().log.slice();
}

/** A point in start order: exchanges that start later have a greater `seq`. */
export function networkMark(): number {
  return recorder().seq;
}

/** Forget every recorded exchange (tests). */
export function resetNetworkLog(): void {
  recorder().log.length = 0;
}

function begin(method: string, rawUrl: string, reqBody: string | undefined, reqHeaders: Record<string, string>): Exchange {
  const rec = recorder();
  let url = rawUrl;
  let path = rawUrl;
  try {
    const u = new URL(rawUrl, typeof location !== "undefined" ? location.href : undefined);
    url = u.href;
    path = u.pathname;
  } catch {
    /* keep the raw string */
  }
  const ex: Exchange = {
    seq: ++rec.seq,
    method: method.toUpperCase(),
    url,
    path,
    start: Date.now(),
    reqHeaders,
    rspHeaders: {},
  };
  if (reqBody !== undefined) ex.reqBody = reqBody;
  rec.log.push(ex);
  if (rec.log.length > MAX_EXCHANGES) rec.log.splice(0, rec.log.length - MAX_EXCHANGES);
  return ex;
}

function fail(ex: Exchange): void {
  ex.failed = true;
  ex.end = Date.now();
}

function headersToObject(h: unknown): Record<string, string> {
  const out: Record<string, string> = {};
  try {
    if (!h) return out;
    if (typeof (h as Headers).forEach === "function" && !Array.isArray(h)) {
      (h as Headers).forEach((v, k) => {
        out[k.toLowerCase()] = v;
      });
    } else if (Array.isArray(h)) {
      for (const pair of h as [string, string][]) if (pair.length >= 2) out[String(pair[0]).toLowerCase()] = String(pair[1]);
    } else {
      for (const [k, v] of Object.entries(h as Record<string, unknown>)) out[k.toLowerCase()] = String(v);
    }
  } catch {
    /* best effort */
  }
  return out;
}

function wrapFetch(): void {
  if (typeof window === "undefined" || typeof window.fetch !== "function") return;
  const orig = window.fetch;
  if ((orig as unknown as Record<symbol, unknown>)[WRAPPED]) return;

  const wrapped = function (this: unknown, input: RequestInfo | URL, init?: RequestInit): Promise<Response> {
    let ex: Exchange | undefined;
    try {
      const isReq = typeof Request !== "undefined" && input instanceof Request;
      const method = init?.method ?? (isReq ? (input as Request).method : "GET");
      const url = isReq ? (input as Request).url : String(input);
      const headers = headersToObject(init?.headers ?? (isReq ? (input as Request).headers : undefined));
      const body = typeof init?.body === "string" ? init.body : undefined;
      ex = begin(method, url, body, headers);
      if (isReq && init?.body === undefined && !/^(GET|HEAD)$/i.test(method)) {
        // A Request's body can only be read asynchronously, from a clone.
        const e = ex;
        (input as Request)
          .clone()
          .text()
          .then(
            (t) => {
              e.reqBody = t;
            },
            () => undefined,
          );
      }
    } catch {
      ex = undefined;
    }
    let p: Promise<Response>;
    try {
      p = orig.apply(this, [input, init] as unknown as Parameters<typeof fetch>);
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
            rsp
              .clone()
              .text()
              .then(
                (t) => {
                  e.rspBody = t;
                  e.end = Date.now();
                },
                () => {
                  e.end = Date.now();
                },
              );
          } catch {
            e.end = Date.now();
          }
        },
        () => fail(e),
      );
    }
    return p;
  };
  (wrapped as unknown as Record<symbol, unknown>)[WRAPPED] = true;
  window.fetch = wrapped as typeof fetch;
}

interface XhrState {
  method: string;
  url: string;
  headers: Record<string, string>;
}

function wrapXhr(): void {
  if (typeof XMLHttpRequest === "undefined") return;
  const proto = XMLHttpRequest.prototype;
  if ((proto.send as unknown as Record<symbol, unknown>)[WRAPPED]) return;
  type Fn = (this: XMLHttpRequest, ...args: unknown[]) => unknown;
  const open = proto.open as unknown as Fn;
  const send = proto.send as unknown as Fn;
  const setHeader = proto.setRequestHeader as unknown as Fn;
  const states = new WeakMap<XMLHttpRequest, XhrState>();

  proto.open = function (this: XMLHttpRequest, ...args: unknown[]) {
    try {
      states.set(this, { method: String(args[0]), url: String(args[1]), headers: {} });
    } catch {
      /* observation never breaks the page */
    }
    return open.apply(this, args);
  } as typeof proto.open;

  proto.setRequestHeader = function (this: XMLHttpRequest, ...args: unknown[]) {
    try {
      const st = states.get(this);
      if (st) st.headers[String(args[0]).toLowerCase()] = String(args[1]);
    } catch {
      /* ignore */
    }
    return setHeader.apply(this, args);
  } as typeof proto.setRequestHeader;

  const wrappedSend = function (this: XMLHttpRequest, ...args: unknown[]) {
    try {
      const st = states.get(this);
      if (st) {
        const ex = begin(st.method, st.url, typeof args[0] === "string" ? args[0] : undefined, st.headers);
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
      /* ignore */
    }
    return send.apply(this, args);
  };
  (wrappedSend as unknown as Record<symbol, unknown>)[WRAPPED] = true;
  proto.send = wrappedSend as typeof proto.send;
}

/**
 * Start recording. Idempotent: a page that is already observed (by this bundle
 * or an earlier injection of it) is left alone. Call it as early as possible;
 * exchanges that began before it can't be seen.
 */
export function installNetworkObserver(): void {
  try {
    wrapFetch();
    wrapXhr();
  } catch {
    /* a page that forbids patching still runs its tools; observe steps just time out */
  }
}
