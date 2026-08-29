package agent

import (
	"encoding/json"
	"net/http"
)

// Server exposes the verifier over HTTP so an attacker (in the benchmark) or
// a legitimate relayed command can reach it exactly the way a real device's
// network stack would: as a black box that returns accept or a named reason.
type Server struct {
	verifier *Verifier
}

func NewServer(v *Verifier) *Server {
	return &Server{verifier: v}
}

type verifyResponse struct {
	Accepted bool   `json:"accepted"`
	Reason   string `json:"reason,omitempty"`
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/agent/envelope", s.handleEnvelope)
	mux.HandleFunc("/agent/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	return mux
}

func (s *Server) handleEnvelope(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var e Envelope
	if err := json.NewDecoder(r.Body).Decode(&e); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	reason := s.verifier.Verify(e)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(verifyResponse{
		Accepted: reason == Accepted,
		Reason:   string(reason),
	})
}
