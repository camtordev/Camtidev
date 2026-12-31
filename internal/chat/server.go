package chat

import (
	"encoding/json"
	"mime"
	"net"
	"net/http"
	"strings"
)

// maxBody is the longest request that is read, in bytes.
const maxBody = 32 << 10

// Handler serves the assistant to a page and to other programs, such as another LLM that uses the brain as its source:
//
//	GET  /                    the page
//	GET  /api/map             every screen and task, and the roles
//	GET  /api/topics/{id...}  all that is known of one of them
//	GET  /api/search?q=       the topics that share words with a text
//	POST /api/ask             a Question, answered with an Answer
//
// A page of another site cannot use it: it does not allow other origins and it only answers to the hosts given.
func (a *Assistant) Handler(page []byte, hosts ...string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("GET /api/map", func(w http.ResponseWriter, _ *http.Request) { answer(w, a.wholeMap()) })
	mux.HandleFunc("GET /api/topics/{id...}", func(w http.ResponseWriter, r *http.Request) {
		s, ok := a.sheet(r.PathValue("id"))
		if !ok {
			http.Error(w, "unknown id", http.StatusNotFound)
			return
		}
		answer(w, s)
	})
	mux.HandleFunc("GET /api/search", func(w http.ResponseWriter, r *http.Request) {
		answer(w, a.search(r.URL.Query().Get("q")))
	})
	mux.HandleFunc("POST /api/ask", func(w http.ResponseWriter, r *http.Request) {
		if t, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || t != "application/json" {
			http.Error(w, "send JSON", http.StatusUnsupportedMediaType)
			return
		}
		var q Question
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&q); err != nil {
			http.Error(w, "the question is not valid JSON", http.StatusBadRequest)
			return
		}
		answer(w, a.Ask(r.Context(), q))
	})
	return onlyHosts(mux, hosts)
}

// onlyHosts refuses a request to another name, which is how a page of Internet could reach a server of this machine.
func onlyHosts(next http.Handler, hosts []string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := r.Host
		if h, _, err := net.SplitHostPort(r.Host); err == nil {
			name = h
		}
		for _, h := range hosts {
			if h == "*" || strings.EqualFold(h, name) {
				w.Header().Set("X-Content-Type-Options", "nosniff")
				next.ServeHTTP(w, r)
				return
			}
		}
		http.Error(w, "this server does not answer to that name", http.StatusForbidden)
	})
}

func answer(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

// entry names a topic in a list.
type entry struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
	Path  string `json:"path,omitempty"`
	For   string `json:"what_for,omitempty"`
}

type wholeMap struct {
	Name    string   `json:"name"`
	Roles   []string `json:"roles"`
	Topics  []entry  `json:"topics"`
	Missing []string `json:"missing,omitempty"`
}

func (a *Assistant) entry(id string) entry {
	r := a.idx.ids[id]
	return entry{ID: id, Kind: r.Kind, Title: titleOf(r), Path: a.pathOf(r), For: purpose(r)}
}

func (a *Assistant) wholeMap() wholeMap {
	out := wholeMap{Name: a.brain.Manifest.Name, Roles: []string{}, Topics: []entry{},
		Missing: a.brain.Manifest.Missing}
	for _, r := range a.brain.Of("role") {
		out.Roles = append(out.Roles, r.Name)
	}
	for _, t := range a.idx.topics {
		out.Topics = append(out.Topics, a.entry(t.id))
	}
	return out
}

func (a *Assistant) search(text string) []entry {
	out := []entry{}
	for _, f := range a.idx.find(text) {
		if len(out) == 10 {
			break
		}
		out = append(out, a.entry(f.id))
	}
	return out
}
