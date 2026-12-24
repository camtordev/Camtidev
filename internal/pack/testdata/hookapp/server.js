// A small application of notes with the address of its MySQL written in the code, as many projects have it.
const http = require('http');
const mysql = require('mysql2');

const pool = mysql.createPool({ host: 'localhost', user: 'root', password: 'root123', database: 'my_shop' });

http.createServer((req, res) => {
  const end = (err, rows) => {
    res.statusCode = err ? 500 : 200;
    res.end(err ? String(err) : rows.map((r) => r.text).join('\n'));
  };
  if (req.method !== 'POST') {
    pool.query('SELECT text FROM notes ORDER BY id', end);
    return;
  }
  let body = '';
  req.on('data', (chunk) => { body += chunk; });
  req.on('end', () => pool.query('INSERT INTO notes (text) VALUES (?)', [new URLSearchParams(body).get('text')],
    (err) => end(err, [])));
}).listen(3000);
