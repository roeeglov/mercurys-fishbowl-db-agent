package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

// GET /health/ping — no auth, tunnel liveness only.
func (s *Server) handlePing(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

type checkResult struct {
	Reachable bool   `json:"reachable"`
	LatencyMs int64  `json:"latency_ms"`
	Error     string `json:"error,omitempty"`
}

// GET /health — auth required. Reports REST + MySQL reachability.
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rest := s.checkREST(ctx)
	my := s.checkMySQL(ctx)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":      rest.Reachable && my.Reachable,
		"version": Version,
		"checks": map[string]checkResult{
			"fishbowl_rest":  rest,
			"fishbowl_mysql": my,
		},
	})
}

func (s *Server) checkREST(ctx context.Context) checkResult {
	start := time.Now()
	url := strings.TrimRight(s.cfg.FishbowlRest.BaseURL, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return checkResult{Reachable: false, Error: err.Error()}
	}
	resp, err := s.httpc.Do(req)
	if err != nil {
		return checkResult{Reachable: false, LatencyMs: time.Since(start).Milliseconds(), Error: err.Error()}
	}
	_ = resp.Body.Close()
	// Any HTTP response (even 401/404) proves the REST server answered.
	return checkResult{Reachable: true, LatencyMs: time.Since(start).Milliseconds()}
}

func (s *Server) checkMySQL(ctx context.Context) checkResult {
	start := time.Now()
	if err := s.mysql.Ping(ctx); err != nil {
		return checkResult{Reachable: false, LatencyMs: time.Since(start).Milliseconds(), Error: err.Error()}
	}
	return checkResult{Reachable: true, LatencyMs: time.Since(start).Milliseconds()}
}

type queryRequest struct {
	SQL    string        `json:"sql"`
	Params []interface{} `json:"params"`
}

// POST /fishbowl/db/query — auth required. Read-only, single-statement queries only.
func (s *Server) handleQuery(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20)) // 1 MB request cap
	if err != nil {
		writeErr(w, http.StatusBadRequest, "could not read request body")
		return
	}
	var req queryRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if err := IsReadOnly(req.SQL); err != nil {
		writeErr(w, http.StatusBadRequest, "query rejected: "+err.Error())
		return
	}
	res, err := s.mysql.Query(r.Context(), req.SQL, req.Params)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "query failed: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}
