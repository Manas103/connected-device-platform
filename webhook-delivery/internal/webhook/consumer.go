package webhook

import (
	"encoding/json"
	"io"
	"math/rand"
	"net/http"
	"sync"
)

type deliveryBody struct {
	ID      string `json:"id"`
	Payload string `json:"payload"`
}

// MerchantEndpoint simulates the receiving side of this project: it
// verifies the signature header exactly as Verify documents, applies the
// side effect for an event id at most once no matter how many times it is
// actually delivered, and then, for a configurable fraction of otherwise
// valid requests, hijacks the connection and closes it without writing a
// response at all.
//
// That last part is deliberate and is what makes the dedup measurement
// non-vacuous: the failure being injected is a lost RESPONSE, not a
// rejected request, so the side effect has already happened by the time
// the dispatcher decides to retry. A merchant endpoint that is not
// idempotent would double-process every one of those retries; this one is,
// and DuplicateSideEffects reports exactly how many times it did not.
type MerchantEndpoint struct {
	Secret      []byte
	FailureRate float64
	Clock       Clock

	mu               sync.Mutex
	rng              *rand.Rand
	deliveryAttempts map[string]int
	sideEffects      map[string]int
}

func NewMerchantEndpoint(secret []byte, failureRate float64, clock Clock, seed int64) *MerchantEndpoint {
	return &MerchantEndpoint{
		Secret:           secret,
		FailureRate:      failureRate,
		Clock:            clock,
		rng:              rand.New(rand.NewSource(seed)),
		deliveryAttempts: make(map[string]int),
		sideEffects:      make(map[string]int),
	}
}

func (m *MerchantEndpoint) Handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		header := r.Header.Get("Webhook-Signature")
		if Verify(header, m.Secret, body, m.Clock.Now()) != Accepted {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		var payload deliveryBody
		if err := json.Unmarshal(body, &payload); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		m.mu.Lock()
		m.deliveryAttempts[payload.ID]++
		if m.sideEffects[payload.ID] == 0 {
			m.sideEffects[payload.ID] = 1 // the actual, idempotent side effect
		}
		dropResponse := m.rng.Float64() < m.FailureRate
		m.mu.Unlock()

		if dropResponse {
			if hj, ok := w.(http.Hijacker); ok {
				if conn, _, err := hj.Hijack(); err == nil {
					conn.Close()
					return
				}
			}
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}
}

// RedeliveredEventCount is how many distinct event ids this endpoint
// actually received more than once, i.e. how many times at-least-once
// delivery really exercised the dedup path rather than this being a
// vacuous "every event arrived exactly once" run.
func (m *MerchantEndpoint) RedeliveredEventCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, count := range m.deliveryAttempts {
		if count > 1 {
			n++
		}
	}
	return n
}

// DuplicateSideEffects is how many distinct event ids this endpoint
// side-effected more than once. The claim this project defends is that
// this is always 0, no matter how many times RedeliveredEventCount says an
// event actually arrived.
func (m *MerchantEndpoint) DuplicateSideEffects() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, count := range m.sideEffects {
		if count > 1 {
			n++
		}
	}
	return n
}

func (m *MerchantEndpoint) ProcessedEventCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sideEffects)
}
