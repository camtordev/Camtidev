// Backend without dependencies: it answers only under /api and sends no CORS headers.
import http from 'node:http';

const port = Number(process.env.PORT ?? 3000);
http.createServer((req, res) => {
  if (req.url === '/api/health') {
    res.writeHead(200, { 'Content-Type': 'application/json' });
    res.end(JSON.stringify({ status: 'ok', service: 'f-split-backend' }));
    return;
  }
  res.writeHead(404, { 'Content-Type': 'application/json' });
  res.end('{"message":"not found"}');
}).listen(port, '0.0.0.0');
