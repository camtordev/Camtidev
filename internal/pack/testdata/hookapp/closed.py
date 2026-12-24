# A small application of notes that keeps them in a SQLite file of its folder and charges through an external service.
import json
import sqlite3
import urllib.request
from http.server import BaseHTTPRequestHandler, HTTPServer
from urllib.parse import parse_qs


def database():
    db = sqlite3.connect('/app/notes.sqlite3')
    db.execute('CREATE TABLE IF NOT EXISTS notes (id integer PRIMARY KEY, text text)')
    return db


class App(BaseHTTPRequestHandler):
    def answer(self, status, body):
        self.send_response(status)
        self.end_headers()
        self.wfile.write(body.encode())

    def do_GET(self):
        if self.path == '/pay':
            try:
                request = urllib.request.Request('https://api.stripe.com/v1/charges', data=b'source=tok_visa')
                with urllib.request.urlopen(request, timeout=10) as r:
                    return self.answer(200, 'paid ' + json.load(r)['object'])
            except Exception as e:
                return self.answer(200, 'failed %r' % e)
        with database() as db:
            self.answer(200, '\n'.join(r[0] for r in db.execute('SELECT text FROM notes ORDER BY id')))

    def do_POST(self):
        body = self.rfile.read(int(self.headers['Content-Length'])).decode()
        with database() as db:
            db.execute('INSERT INTO notes (text) VALUES (?)', (parse_qs(body)['text'][0],))
        self.answer(200, '')


HTTPServer(('0.0.0.0', 5000), App).serve_forever()
