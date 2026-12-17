// F-2FA: login with a second step. The method depends on the user (data/users.json): a code by email, a code by SMS
// (Twilio) or a TOTP code from an authenticator app. No dependencies.
//   /login         email and password
//   /verificar     the code of the second step
//   /cuenta        the account (requires the second step)
const http = require('http');
const net = require('net');
const crypto = require('crypto');
const fs = require('fs');
const path = require('path');

const port = Number(process.env.PORT || 3000);
const users = JSON.parse(fs.readFileSync(path.join(__dirname, 'data', 'users.json'), 'utf8'));
const sessions = new Map(); // sid -> { user, code, verified }

const page = (title, body) =>
  `<!doctype html><html lang="es"><head><meta charset="utf-8"><title>${title}</title></head>` +
  `<body><nav><a href="/login">Ingresar</a> <a href="/cuenta">Cuenta</a></nav>${body}</body></html>`;

function base32(input) {
  const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';
  let bits = '';
  for (const c of input.replace(/=+$/, '').toUpperCase()) bits += alphabet.indexOf(c).toString(2).padStart(5, '0');
  const bytes = [];
  for (let i = 0; i + 8 <= bits.length; i += 8) bytes.push(parseInt(bits.slice(i, i + 8), 2));
  return Buffer.from(bytes);
}

// totp computes the 6 digit code of RFC 6238 (SHA-1, 30 seconds) for a base32 secret.
function totp(secret, now = Date.now()) {
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(BigInt(Math.floor(now / 30000)));
  const hmac = crypto.createHmac('sha1', base32(secret)).update(counter).digest();
  const offset = hmac[hmac.length - 1] & 0xf;
  const value = hmac.readUInt32BE(offset) & 0x7fffffff;
  return String(value % 1000000).padStart(6, '0');
}

function sendMail(to, subject, text) {
  return new Promise((resolve, reject) => {
    const sock = net.connect(Number(process.env.SMTP_PORT || 1025), process.env.SMTP_HOST || 'localhost');
    const lines = ['HELO f2fa', `MAIL FROM:<${process.env.MAIL_FROM || 'no-reply@f2fa.example'}>`, `RCPT TO:<${to}>`,
      'DATA', `Subject: ${subject}\r\nTo: ${to}\r\n\r\n${text}\r\n.`, 'QUIT'];
    sock.on('error', reject);
    sock.on('close', resolve);
    let i = 0;
    sock.on('data', () => { if (i < lines.length) sock.write(`${lines[i++]}\r\n`); });
  });
}

async function sendSMS(to, body) {
  const sid = process.env.TWILIO_ACCOUNT_SID || 'ACsim';
  const auth = Buffer.from(`${sid}:${process.env.TWILIO_AUTH_TOKEN || 'sim'}`).toString('base64');
  const res = await fetch(`https://api.twilio.com/2010-04-01/Accounts/${sid}/Messages.json`, {
    method: 'POST', headers: { Authorization: `Basic ${auth}` },
    body: new URLSearchParams({ To: to, From: process.env.TWILIO_FROM || '+15005550006', Body: body }),
  });
  if (!res.ok) throw new Error(`sms provider answered ${res.status}`);
}

async function deliver(user, code) {
  if (user.method === 'email') await sendMail(user.email, 'Tu código de verificación', `Tu código es ${code}`);
  if (user.method === 'sms') await sendSMS(user.phone, `Tu código es ${code}`);
}

const cookie = (req) => /sid=([a-f0-9]+)/.exec(req.headers.cookie || '')?.[1];
const readForm = (req) => new Promise((resolve) => {
  let raw = '';
  req.on('data', (c) => { raw += c; });
  req.on('end', () => resolve(new URLSearchParams(raw)));
});

async function handle(req, res) {
  const url = new URL(req.url, 'http://x');
  const send = (status, html, headers = {}) => {
    res.writeHead(status, { 'Content-Type': 'text/html; charset=utf-8', ...headers });
    res.end(html);
  };
  const session = sessions.get(cookie(req));
  if (url.pathname === '/login' && req.method === 'POST') {
    const form = await readForm(req);
    const user = users.find((u) => u.email === form.get('email') && u.password === form.get('password'));
    if (!user) return send(401, page('Ingresar', '<p class="error">Credenciales inválidas</p>'));
    const sid = crypto.randomBytes(16).toString('hex');
    const code = user.method === 'totp' ? null : String(crypto.randomInt(100000, 1000000));
    sessions.set(sid, { user, code, verified: false });
    await deliver(user, code);
    return send(302, '', { Location: '/verificar', 'Set-Cookie': `sid=${sid}; Path=/; HttpOnly` });
  }
  if (url.pathname === '/login') {
    return send(200, page('Ingresar', '<h1>Ingresar</h1><form method="post" action="/login">' +
      '<label>Correo <input name="email" type="email"></label>' +
      '<label>Contraseña <input name="password" type="password"></label><button>Ingresar</button></form>'));
  }
  if (url.pathname === '/verificar' && session) {
    if (req.method === 'POST') {
      const expected = session.user.method === 'totp' ? totp(session.user.totp_secret) : session.code;
      if ((await readForm(req)).get('code') !== expected) {
        return send(401, page('Verificar', '<p class="error">Código incorrecto</p>'));
      }
      session.verified = true;
      return send(302, '', { Location: '/cuenta' });
    }
    return send(200, page('Verificar', '<h1>Verificación en dos pasos</h1><form method="post" action="/verificar">' +
      '<label>Código <input name="code" inputmode="numeric"></label><button>Verificar</button></form>'));
  }
  if (url.pathname === '/cuenta') {
    return session?.verified
      ? send(200, page('Cuenta', `<h1>Cuenta</h1><p class="correo">${session.user.email}</p>`))
      : send(302, '', { Location: '/login' });
  }
  return send(url.pathname === '/' ? 302 : 404, page('No encontrada', '<h1>404</h1>'),
    url.pathname === '/' ? { Location: '/login' } : {});
}

if (require.main === module) {
  http.createServer((req, res) => {
    handle(req, res).catch((err) => {
      res.writeHead(502, { 'Content-Type': 'text/plain' });
      res.end(`delivery error: ${err.message}`);
    });
  }).listen(port, () => console.log(`F-2FA listening on ${port}`));
}
module.exports = { totp };
