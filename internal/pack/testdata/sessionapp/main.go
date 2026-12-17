// Command sessionapp is the application of the integration test of the sessions: a login form, and a
// list of notes kept in the database of DATABASE_URL, read and written with psql.
package main

import (
	"fmt"
	"html"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func psql(stdin string, vars ...string) (string, error) {
	args := []string{os.Getenv("DATABASE_URL"), "-tA", "-v", "ON_ERROR_STOP=1"}
	for _, v := range vars {
		args = append(args, "-v", v)
	}
	cmd := exec.Command("psql", args...)
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func main() {
	http.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if r.FormValue("password") != "secreta" {
				w.WriteHeader(http.StatusUnprocessableEntity)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "user", Value: r.FormValue("email"), Path: "/"})
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		_, _ = fmt.Fprint(w, `<html><form method="post" action="/login"><input type="email" name="email">`+
			`<input type="password" name="password"><button>Entrar</button></form></html>`)
	})
	http.HandleFunc("/notes", func(w http.ResponseWriter, r *http.Request) {
		if out, err := psql("INSERT INTO notes (text) VALUES (:'t');", "t="+r.FormValue("text")); err != nil {
			http.Error(w, out, http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, "/", http.StatusFound)
	})
	http.HandleFunc("/files", func(w http.ResponseWriter, r *http.Request) {
		path := filepath.Join(os.TempDir(), "files", filepath.Base(r.FormValue("name")))
		if r.Method == http.MethodPost {
			if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			if err := os.WriteFile(path, []byte(r.FormValue("content")), 0o600); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}
		b, err := os.ReadFile(path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(b)
	})
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("user")
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		out, err := psql("SELECT text FROM notes ORDER BY id;")
		if err != nil {
			http.Error(w, out, http.StatusInternalServerError)
			return
		}
		_, _ = fmt.Fprintf(w, "<html><h1>Notas</h1><p id=user>%s</p><pre>%s</pre></html>",
			html.EscapeString(c.Value), html.EscapeString(out))
	})
	srv := &http.Server{Addr: ":8080", ReadHeaderTimeout: 5 * time.Second}
	_ = srv.ListenAndServe()
}
