// F-INC: a small web app with known defects, without dependencies.
//   /          home page with links to /clientes and /error
//   /clientes  page whose script throws a JavaScript error
//   /error     route that answers 500
//   /oculta    declared route that no page links to
const http = require('http');

if (process.env.FINC_BROKEN_START === '1') {
  console.error('F-INC: arranque roto a propósito (FINC_BROKEN_START=1)');
  process.exit(1);
}

for (const name of (process.env.FINC_REQUIRED || '').split(',').map((s) => s.trim()).filter(Boolean)) {
  if (!process.env[name]) {
    console.error(`Error: missing required environment variable ${name}`);
    process.exit(1);
  }
}

const page = (title, body) =>
  `<!doctype html><html lang="es"><head><meta charset="utf-8"><title>${title}</title></head>` +
  `<body>${body}</body></html>`;

const routes = {
  '/': () => [200, page('Inicio', '<h1>F-INC</h1><a href="/clientes">Clientes</a> <a href="/error">Reporte</a>')],
  '/clientes': () => [200, page('Clientes', '<h1>Clientes</h1><script>undefinedFunction();</script>')],
  '/error': () => [500, page('Error', '<h1>Error interno</h1>')],
  '/oculta': () => [200, page('Oculta', '<h1>Ruta sin enlace</h1>')],
};

const port = Number(process.env.PORT || 3000);
http
  .createServer((req, res) => {
    const route = routes[new URL(req.url, 'http://x').pathname];
    const [status, html] = route ? route() : [404, page('No encontrada', '<h1>404</h1>')];
    res.writeHead(status, { 'Content-Type': 'text/html; charset=utf-8' });
    res.end(html);
  })
  .listen(port, () => console.log(`F-INC listening on ${port}`));
