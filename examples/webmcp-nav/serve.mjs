// Serves the WebMCP navigation probe on two origins: page A and page B on http://localhost:PORT, and page B again on
// http://localhost:PORT+1 for the cross-origin case. Plain node, no dependencies:
//   node examples/webmcp-nav/serve.mjs [PORT]        (default 8711)
import http from 'node:http';
import { readFile } from 'node:fs/promises';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const port = Number(process.argv[2] || 8711);
const other = `http://localhost:${port + 1}`;

const types = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript; charset=utf-8' };

function serve(p) {
  http
    .createServer(async (req, res) => {
      const path = new URL(req.url, 'http://x').pathname;
      const file = path === '/schemas' ? 'schemas.html' : path === '/host' ? 'host.html' : path === '/b' ? 'b.html' : path === '/probe.js' ? 'probe.js' : path.startsWith('/a') || path === '/' ? 'index.html' : null;
      if (!file) {
        res.writeHead(404).end('not found');
        return;
      }
      let body = await readFile(join(here, file), 'utf8');
      if (file === 'index.html') body = body.replace('<body data-page="A">', `<body data-page="A" data-other="${other}">`);
      res.writeHead(200, { 'content-type': types[file.slice(file.lastIndexOf('.'))], 'cache-control': 'no-store' }).end(body);
    })
    .listen(p, 'localhost', () => console.log(`webmcp-nav probe: http://localhost:${p}/`));
}

serve(port);
serve(port + 1);
