// WebMCP navigation probe: tools that navigate in each of the ways a UI can, so a harness shows what it
// gets back from a tool whose run changes the URL or loads another document. Shared by both pages.
//
// Every document load gets its own id, and every event (a tool starting, returning, a page arriving) is kept in
// sessionStorage and shown on the page, so a person watching the tab can see what happened even when the
// harness reports nothing.

const DOC_ID = Math.random().toString(36).slice(2, 8);
const PAGE = document.body.dataset.page;

function log(event, detail = {}) {
  const entry = { t: new Date().toISOString().slice(11, 23), doc: DOC_ID, page: PAGE, event, ...detail };
  const all = JSON.parse(sessionStorage.getItem('probe-log') || '[]');
  all.push(entry);
  sessionStorage.setItem('probe-log', JSON.stringify(all.slice(-50)));
  console.info('[probe]', JSON.stringify(entry));
  render();
}

function render() {
  const el = document.getElementById('log');
  if (!el) return;
  const all = JSON.parse(sessionStorage.getItem('probe-log') || '[]');
  el.textContent = all.map((e) => `${e.t}  doc ${e.doc}  ${e.page}  ${e.event}  ${e.tool ?? ''} ${e.url ?? ''}`).join('\n');
}

function surface() {
  if (window.toolManager?.registerTool) return 'window.toolManager';
  if (document.modelContext?.registerTool) return 'document.modelContext';
  return null;
}

/** Register a tool on whichever WebMCP surface this browser has. */
export function tool(name, description, run, properties = {}, { required, annotations } = {}) {
  const inputSchema = { type: 'object', properties, ...(required ? { required } : {}) };
  const execute = async (args, options) => {
    log('tool started', { tool: name, url: location.pathname + location.search + location.hash });
    const result = await run(args ?? {}, options ?? {});
    log('tool returned', { tool: name, url: location.pathname + location.search + location.hash });
    return JSON.stringify(result);
  };
  const where = surface();
  if (where === 'window.toolManager') {
    return window.toolManager.registerTool({ name, naturalLanguageProperties: { description, inputSchema }, execute, ...(annotations ? { annotations } : {}) });
  }
  if (where === 'document.modelContext') {
    return document.modelContext.registerTool({ name, description, inputSchema, execute, ...(annotations ? { annotations } : {}) });
  }
}

/** What this browser offers, for the report. */
export function capabilities() {
  const mc = document.modelContext;
  return {
    surface: surface(),
    modelContextMethods: mc ? Object.getOwnPropertyNames(Object.getPrototypeOf(mc)).filter((k) => k !== 'constructor') : [],
    toolManager: typeof window.toolManager,
    resumeTool: typeof (window.toolManager?.resumeTool ?? mc?.resumeTool),
  };
}

const never = () => new Promise(() => {});
const go = (path) => location.assign(path);

export function registerCommon() {
  tool('where_am_i', 'Report which page and document this is, and the probe log so far. Safe to call any time.', async () => ({
    page: PAGE,
    url: location.href,
    document: DOC_ID,
    capabilities: capabilities(),
    log: JSON.parse(sessionStorage.getItem('probe-log') || '[]'),
  }));
}

export function registerNavigators(otherOrigin) {
  tool('spa_push', 'Change the URL with history.pushState (same document), then return.', async () => {
    history.pushState({}, '', '/a/pushed');
    document.getElementById('where').textContent = location.pathname;
    return { ok: true, url: location.pathname, document: DOC_ID };
  });
  tool('hash_change', 'Change the URL hash (same document), then return.', async () => {
    location.hash = 'changed';
    return { ok: true, url: location.pathname + location.hash, document: DOC_ID };
  });
  tool('load_and_wait', 'Load page B (a new document, same origin) the way a link click does; the tool never returns on its own.', async () => {
    go('/b?via=load_and_wait');
    return never();
  });
  tool('load_and_return', 'Start loading page B (a new document, same origin) and return at once, before the load commits.', async () => {
    go('/b?via=load_and_return');
    return { ok: true, navigating: '/b', document: DOC_ID };
  });
  tool('return_then_load', 'Return first, then load page B (a new document, same origin) 50 ms later.', async () => {
    setTimeout(() => go('/b?via=return_then_load'), 50);
    return { ok: true, willNavigate: '/b', document: DOC_ID };
  });
  tool('submit_form', 'Submit a GET form to page B (a new document, same origin); the tool never returns on its own.', async () => {
    document.getElementById('form').requestSubmit();
    return never();
  });
  tool('load_cross_origin', 'Load page B on another origin; the tool never returns on its own.', async () => {
    go(`${otherOrigin}/b?via=load_cross_origin`);
    return never();
  });
  tool(
    'continue_to_b',
    'Load page B (same origin) carrying a WebMCP continuation token, so page B can finish this call. Reports when the browser has no continuations.',
    async (_args, options) => {
      const request = options.invocation?.requestToken;
      if (typeof request !== 'function') return { ok: false, error: 'this browser offers no continuation token (options.invocation.requestToken)' };
      const token = await options.invocation.requestToken();
      log('token issued', { tool: 'continue_to_b' });
      go(`/b?via=continue_to_b&token=${encodeURIComponent(token)}`);
      return never();
    },
  );
}

/** On page B: finish a continued call when the URL carries a token. */
export function resumeIfContinued() {
  const token = new URLSearchParams(location.search).get('token');
  if (!token) return;
  const resume = window.toolManager?.resumeTool?.bind(window.toolManager) ?? document.modelContext?.resumeTool?.bind(document.modelContext);
  if (!resume) {
    log('token present but no resumeTool here');
    return;
  }
  Promise.resolve(resume(token, async () => {
    log('tool resumed', { tool: 'continue_to_b' });
    return JSON.stringify({ ok: true, arrived: '/b', document: DOC_ID, resumed: true });
  })).catch((e) => log('resume failed', { error: String(e) }));
}

export function start() {
  log('page arrived', { url: location.pathname + location.search + location.hash });
  addEventListener('popstate', () => log('popstate', { url: location.pathname + location.hash }));
  addEventListener('hashchange', () => log('hashchange', { url: location.pathname + location.hash }));
  document.getElementById('caps').textContent = JSON.stringify(capabilities());
  document.getElementById('clear').onclick = () => {
    sessionStorage.removeItem('probe-log');
    render();
  };
  render();
}
