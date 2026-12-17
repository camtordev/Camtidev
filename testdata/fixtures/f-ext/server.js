// F-EXT: a small shop that calls outside services, without dependencies.
//   /pagar      card payment through Stripe (POST /v1/charges)
//   /mapa       address lookup through Google Maps geocoding
//   /clima      weather through a service that has no simulator in the catalog
const http = require('http');

const port = Number(process.env.PORT || 3000);

const page = (title, body) =>
  `<!doctype html><html lang="es"><head><meta charset="utf-8"><title>${title}</title></head>` +
  `<body><nav><a href="/pagar">Pagar</a> <a href="/mapa">Mapa</a> <a href="/clima">Clima</a></nav>${body}</body></html>`;

const readForm = (req) => new Promise((resolve) => {
  let raw = '';
  req.on('data', (c) => { raw += c; });
  req.on('end', () => resolve(new URLSearchParams(raw)));
});

async function charge(form) {
  const key = process.env.STRIPE_SECRET_KEY || 'sk_test_sim';
  const res = await fetch('https://api.stripe.com/v1/charges', {
    method: 'POST', headers: { Authorization: `Bearer ${key}` },
    body: new URLSearchParams({ amount: form.get('amount') || '1000', currency: 'usd',
      'card[number]': form.get('card') || '' }),
  });
  return { ok: res.ok, body: await res.json() };
}

async function pay(req, send) {
  if (req.method !== 'POST') {
    return send(200, page('Pagar', '<h1>Pagar</h1><form method="post" action="/pagar">' +
      '<label>Monto <input name="amount" value="1000"></label>' +
      '<label>Tarjeta <input name="card" placeholder="4242424242424242"></label><button>Pagar</button></form>'));
  }
  const result = await charge(await readForm(req));
  return result.ok
    ? send(200, page('Pagar', `<h1 class="ok">Pago aprobado</h1><p>${result.body.id}</p>`))
    : send(402, page('Pagar', `<h1 class="error">Pago rechazado</h1><p>${result.body.error?.message || ''}</p>`));
}

async function lookup(url, send) {
  const address = url.searchParams.get('direccion');
  const form = '<form><label>Dirección <input name="direccion"></label><button>Buscar</button></form>';
  if (!address) return send(200, page('Mapa', `<h1>Mapa</h1>${form}`));
  const key = process.env.GOOGLE_MAPS_API_KEY || 'sim';
  const q = new URLSearchParams({ address, key });
  const data = await (await fetch(`https://maps.googleapis.com/maps/api/geocode/json?${q}`)).json();
  const first = data.results?.[0];
  return send(200, page('Mapa', `<h1>Mapa</h1>${form}` + (first
    ? `<p class="lugar">${first.formatted_address} (${first.geometry.location.lat}, ${first.geometry.location.lng})</p>`
    : '<p class="error">Sin resultados</p>')));
}

async function weather(send) {
  try {
    const key = process.env.WEATHER_API_KEY || 'sim';
    const res = await fetch(`https://api.weather-example.com/v1/today?key=${key}`);
    const data = await res.json();
    return send(200, page('Clima', `<h1>Clima</h1><p class="clima">${data.summary}</p>`));
  } catch (err) {
    return send(503, page('Clima', '<h1>Clima</h1><p class="error">El servicio del clima no está disponible</p>'));
  }
}

async function handle(req, res) {
  const url = new URL(req.url, 'http://x');
  const send = (status, html, headers = {}) => {
    res.writeHead(status, { 'Content-Type': 'text/html; charset=utf-8', ...headers });
    res.end(html);
  };
  switch (url.pathname) {
    case '/': return send(302, '', { Location: '/pagar' });
    case '/pagar': return pay(req, send);
    case '/mapa': return lookup(url, send);
    case '/clima': return weather(send);
    default: return send(404, page('No encontrada', '<h1>404</h1>'));
  }
}

http.createServer((req, res) => {
  handle(req, res).catch((err) => {
    res.writeHead(502, { 'Content-Type': 'text/plain' });
    res.end(`service error: ${err.message}`);
  });
}).listen(port, () => console.log(`F-EXT listening on ${port}`));
