// Package httpapi serves the JSON API, the health checks and the built web app.
package httpapi

import (
	"context"
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"path"
	"strings"
	"time"
)

// Time limits for the database, so that no request waits forever on it.
const (
	readyTimeout = 2 * time.Second
	queryTimeout = 5 * time.Second
)

// Store is the data the handlers need.
type Store interface {
	CountPeople(ctx context.Context) (int, error)
	Ping(ctx context.Context) error
}

// New returns the handler of the api process. static holds the built web app,
// and each of routes adds endpoints.
func New(store Store, static fs.FS, routes ...func(*http.ServeMux)) http.Handler {
	mux := http.NewServeMux()
	for _, add := range routes {
		add(mux)
	}
	// Liveness: the process answers. It deliberately ignores the database.
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
		defer cancel()
		if err := store.Ping(ctx); err != nil {
			log.Printf("readyz: %v", err)
			writeError(w, http.StatusServiceUnavailable, "Veritabanına ulaşılamıyor.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/people/count", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
		defer cancel()
		count, err := store.CountPeople(ctx)
		if err != nil {
			log.Printf("count people: %v", err)
			writeError(w, http.StatusInternalServerError, "Kişi sayısı okunamadı.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]int{"count": count})
	})
	// API paths must not fall through to the web app. These catch-alls would
	// also hide the mux's own 405, so it is worked out from the routes above.
	apiFallback := func(w http.ResponseWriter, r *http.Request) {
		if allowed := allowedMethods(mux, r); allowed != "" {
			w.Header().Set("Allow", allowed)
			writeError(w, http.StatusMethodNotAllowed, "Bu uç nokta bu metodu desteklemiyor.")
			return
		}
		writeError(w, http.StatusNotFound, "Böyle bir uç nokta yok.")
	}
	mux.HandleFunc("/api", apiFallback)
	mux.HandleFunc("/api/", apiFallback)
	mux.Handle("/", app(static))
	return sameSiteOnly(mux)
}

// sameSiteOnly refuses requests that change data and come from another website:
// there is no login, so any page open in the browser could send one.
func sameSiteOnly(next http.Handler) http.Handler {
	protection := http.NewCrossOriginProtection()
	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusForbidden, "Bu istek başka bir siteden geldiği için reddedildi.")
	}))
	return protection.Handler(next)
}

// allowedMethods lists the methods the path of r has a route for, or returns ""
// for an unknown path.
func allowedMethods(mux *http.ServeMux, r *http.Request) string {
	var allowed []string
	probe := r.Clone(r.Context())
	for _, method := range []string{
		http.MethodGet, http.MethodHead, http.MethodPost,
		http.MethodPut, http.MethodPatch, http.MethodDelete,
	} {
		probe.Method = method
		if _, pattern := mux.Handler(probe); pattern != "/api" && pattern != "/api/" {
			allowed = append(allowed, method)
		}
	}
	return strings.Join(allowed, ", ")
}

// app serves the built files and answers every other path with index.html, so
// that the router of the web app can handle it.
func app(static fs.FS) http.HandlerFunc {
	files := http.FileServerFS(static)
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if info, err := fs.Stat(static, name); err == nil && !info.IsDir() && name != "index.html" {
			files.ServeHTTP(w, r)
			return
		}
		// A missing asset is an error, not a page of the app.
		if name == "assets" || strings.HasPrefix(name, "assets/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, static, "index.html")
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
