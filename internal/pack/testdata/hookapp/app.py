"""A small application of notes with the address of its PostgreSQL written in the code, as many projects have it."""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs

import psycopg2


def run(sql, *args):
    connection = psycopg2.connect(host="localhost", user="postgres", password="admin", dbname="my_shop")
    with connection, connection.cursor() as cursor:
        cursor.execute(sql, args)
        rows = cursor.fetchall() if cursor.description else []
    connection.close()
    return "\n".join(r[0] for r in rows)


class Handler(BaseHTTPRequestHandler):
    def answer(self, sql, *args):
        try:
            code, text = 200, run(sql, *args)
        except Exception as error:
            code, text = 500, str(error)
        self.send_response(code)
        self.end_headers()
        self.wfile.write(text.encode())

    def do_GET(self):
        self.answer("SELECT text FROM notes ORDER BY id")

    def do_POST(self):
        body = self.rfile.read(int(self.headers["Content-Length"])).decode()
        self.answer("INSERT INTO notes (text) VALUES (%s)", parse_qs(body)["text"][0])


ThreadingHTTPServer(("0.0.0.0", 5000), Handler).serve_forever()
