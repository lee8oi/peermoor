package transport

import (
	"net/http"

	"github.com/lee8oi/peermoor/web"
)

// Handler returns the plain-HTTP handler (§6.1): GET / serves the
// embedded index.html, GET /app.js and GET /style.css the embedded
// module and stylesheet, GET /ws the WebSocket upgrade. The files come
// from go:embed — no runtime filesystem reads. Nothing else is
// routed; no cookies, no server-side templates.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", serveEmbedded("index.html", "text/html; charset=utf-8"))
	mux.HandleFunc("GET /app.js", serveEmbedded("app.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /style.css", serveEmbedded("style.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /ws", s.HandleWS)
	return mux
}

// serveEmbedded writes one embedded file from memory.
func serveEmbedded(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := web.FS.ReadFile(name)
		if err != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(data)
	}
}
