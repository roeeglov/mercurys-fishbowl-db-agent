package server

import (
	"crypto/subtle"
	"net/http"
)

// requireToken gates a handler behind the shared X-Agent-Token. The comparison
// is constant-time and the failure response never distinguishes a missing token
// from a wrong one.
func (s *Server) requireToken(next http.Handler) http.Handler {
	want := []byte(s.cfg.AgentToken)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := []byte(r.Header.Get("X-Agent-Token"))
		if subtle.ConstantTimeCompare(got, want) != 1 {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}
