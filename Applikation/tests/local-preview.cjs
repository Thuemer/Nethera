// Local, read-only preview. Never forwards requests or loads a real login session.
const http = require('node:http');
const fs = require('node:fs');
const path = require('node:path');
const root = path.resolve(__dirname, '../..');
const port = Number(process.env.PORT || 5541);
const types = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.png': 'image/png', '.svg': 'image/svg+xml', '.woff2': 'font/woff2' };
const server = http.createServer((req, res) => {
  const send = (status, body, type = 'application/json') => {
    res.writeHead(status, { 'Content-Type': type + (type.startsWith('text/') ? '; charset=utf-8' : ''), 'Cache-Control': 'no-store', 'X-Content-Type-Options': 'nosniff', 'Content-Security-Policy': "connect-src 'self'; form-action 'self'; object-src 'none'; base-uri 'self'" });
    res.end(req.method === 'HEAD' ? undefined : body);
  };
  if (!['GET', 'HEAD'].includes(req.method)) return send(405, '{"error":"Local preview is read-only"}');
  let pathname;
  try { pathname = decodeURIComponent(new URL(req.url, 'http://127.0.0.1').pathname); }
  catch { return send(400, '{}'); }
  if (pathname === '/') { res.writeHead(302, { Location: '/website/html/nethera.html', 'Cache-Control': 'no-store' }); return res.end(); }
  if (pathname === '/config.js') return send(200, 'window.NETHERA_CONFIG={API_BASE_URL:location.origin,ROUTERS_PATH:"/api/routers/list",KEYCLOAK_URL:location.origin,KEYCLOAK_REALM:"Nethera",KEYCLOAK_CLIENT_ID:"local-preview"};', 'text/javascript');
  if (pathname === '/vendor/keycloak.min.js') return send(200, `window.Keycloak=class {
    constructor(){this.authenticated=true;this.token='local-preview-only';this.tokenParsed={sub:'local-preview',preferred_username:'demo',name:'Demo',email:'demo@example.invalid'};}
    async init(){return true} async updateToken(){return true}
    login(){} logout(){location.href='/'}
  };`, 'text/javascript');
  if (pathname === '/api/routers/list') return send(200, JSON.stringify([{id:1,dataMode:'demo',connection:'offline'}]));
  if (pathname === '/api/accounts/me') return send(200, JSON.stringify({username:'demo',name:'Demo',email:'demo@example.invalid'}));
  if (pathname.startsWith('/api/')) return send(404, '{}');
  const relative = pathname.startsWith('/website/') ? 'Website/' + pathname.slice(9) : 'Applikation/' + pathname.slice(1);
  const file = path.resolve(root, relative);
  const allowed = ['Applikation', 'Website'].some(dir => file.startsWith(path.join(root, dir) + path.sep));
  if (!allowed || file.includes(path.sep + 'tests' + path.sep) || !types[path.extname(file)] || !fs.existsSync(file) || !fs.statSync(file).isFile()) return send(404, '{}');
  send(200, fs.readFileSync(file), types[path.extname(file)]);
});
server.listen(port, '127.0.0.1', () => console.log(`Local preview: http://127.0.0.1:${port}/index.html?entry=website`));
