// Package server wires the agent's HTTP surface: token auth, health, the
// read-only DB query endpoint, and a transparent REST proxy.
package server

import (
	"encoding/json"
	"net/http"
	"net/http/httputil"
	"time"

	"github.com/mercurysbook/fishbowl-db-agent/internal/config"
	"github.com/mercurysbook/fishbowl-db-agent/internal/fishbowl"
)

// Version is reported by GET /health.
const Version = "0.1.0"

// Server holds the agent's dependencies.
type Server struct {
	cfg       config.Config
	mysql     *fishbowl.MySQL
	restProxy *httputil.ReverseProxy
	httpc     *http.Client
}

// New builds a Server.
func New(cfg config.Config, my *fishbowl.MySQL, proxy *httputil.ReverseProxy) *Server {
	return &Server{
		cfg:       cfg,
		mysql:     my,
		restProxy: proxy,
		httpc:     &http.Client{Timeout: 5 * time.Second},
	}
}

// Routes returns the mux. Only /health/ping is unauthenticated (tunnel liveness).
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /health/ping", http.HandlerFunc(s.handlePing))
	mux.Handle("GET /health", s.requireToken(http.HandlerFunc(s.handleHealth)))
	mux.Handle("POST /fishbowl/db/query", s.requireToken(http.HandlerFunc(s.handleQuery)))
	mux.Handle("/fishbowl/rest/", s.requireToken(s.restProxy)) // ANY method
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
