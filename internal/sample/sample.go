package sample

import (
	"encoding/json"
	"net/http"
	"sync/atomic"
	"time"
)

type Options struct {
	Name       string
	Version    string
	FailHealth bool
	FailAfter  int64
	StartedAt  time.Time
}

func Handler(opts Options) http.Handler {
	if opts.Name == "" {
		opts.Name = "sample"
	}
	if opts.Version == "" {
		opts.Version = "dev"
	}
	if opts.StartedAt.IsZero() {
		opts.StartedAt = time.Now().UTC()
	}
	var healthHits atomic.Int64
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		hit := healthHits.Add(1)
		if opts.FailHealth || (opts.FailAfter > 0 && hit > opts.FailAfter) {
			http.Error(w, "unhealthy", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":      true,
			"name":    opts.Name,
			"version": opts.Version,
		})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"name":       opts.Name,
			"version":    opts.Version,
			"path":       r.URL.Path,
			"started_at": opts.StartedAt,
		})
	})
	return mux
}

func ListenAndServe(addr string, opts Options) error {
	server := &http.Server{
		Addr:              addr,
		Handler:           Handler(opts),
		ReadHeaderTimeout: 5 * time.Second,
	}
	return server.ListenAndServe()
}
