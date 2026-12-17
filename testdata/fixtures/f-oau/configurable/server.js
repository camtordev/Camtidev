// F-OAU, configurable variant: sign in with an OpenID Connect provider whose address comes from the environment
// (OIDC_ISSUER). No dependencies.
//   /            home; shows who is signed in
//   /login       redirects to the authorization endpoint of the provider
//   /callback    receives the code, asks for the token and the user data, and opens the session
//   /perfil      the profile of the signed in user (requires a session)
//   /salir       closes the session
const http = require('http');
const crypto = require('crypto');

const port = Number(process.env.PORT || 3000);
const issuer = (process.env.OIDC_ISSUER || '').replace(/\/$/, '');
const clientId = process.env.OIDC_CLIENT_ID || '';
const clientSecret = process.env.OIDC_CLIENT_SECRET || '';
const appUrl = process.env.APP_URL || `http://localhost:${port}`;
const sessions = new Map();

const page = (title, body) =>
  `<!doctype html><html lang="es"><head><meta charset="utf-8"><title>${title}</title></head>` +
  `<body><nav><a href="/">Inicio</a> <a href="/perfil">Perfil</a></nav>${body}</body></html>`;

const userOf = (req) => sessions.get(/sid=([a-f0-9]+)/.exec(req.headers.cookie || '')?.[1]);

async function callback(url) {
  const body = new URLSearchParams({ grant_type: 'authorization_code', code: url.searchParams.get('code'),
    redirect_uri: `${appUrl}/callback`, client_id: clientId, client_secret: clientSecret });
  const token = await (await fetch(`${issuer}/token`, { method: 'POST', body })).json();
  const info = await fetch(`${issuer}/userinfo`, { headers: { Authorization: `Bearer ${token.access_token}` } });
  const user = await info.json();
  return { email: user.email || user.sub, name: user.name || user.sub };
}

async function handle(req, res) {
  const url = new URL(req.url, appUrl);
  const send = (status, html, headers = {}) => {
    res.writeHead(status, { 'Content-Type': 'text/html; charset=utf-8', ...headers });
    res.end(html);
  };
  const user = userOf(req);
  switch (url.pathname) {
    case '/':
      return send(200, page('Inicio', user
        ? `<h1>Hola, ${user.name}</h1><a href="/salir">Salir</a>`
        : '<h1>Bienvenido</h1><a class="entrar" href="/login">Entrar con Google</a>'));
    case '/login': {
      const q = new URLSearchParams({ client_id: clientId, redirect_uri: `${appUrl}/callback`,
        response_type: 'code', scope: 'openid email profile', state: crypto.randomBytes(8).toString('hex') });
      return send(302, '', { Location: `${issuer}/authorize?${q}` });
    }
    case '/callback': {
      const sid = crypto.randomBytes(16).toString('hex');
      sessions.set(sid, await callback(url));
      return send(302, '', { Location: '/perfil', 'Set-Cookie': `sid=${sid}; Path=/; HttpOnly` });
    }
    case '/perfil':
      return user
        ? send(200, page('Perfil', `<h1>Perfil</h1><p class="correo">${user.email}</p>`))
        : send(302, '', { Location: '/login' });
    case '/salir':
      return send(302, '', { Location: '/', 'Set-Cookie': 'sid=; Path=/; Max-Age=0' });
    default:
      return send(404, page('No encontrada', '<h1>404</h1>'));
  }
}

http.createServer((req, res) => {
  handle(req, res).catch((err) => {
    res.writeHead(502, { 'Content-Type': 'text/plain' });
    res.end(`provider error: ${err.message}`);
  });
}).listen(port, () => console.log(`F-OAU configurable listening on ${port}`));
