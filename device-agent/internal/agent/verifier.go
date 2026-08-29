package agent

import (
	"sync"
	"time"
)

// RejectReason names exactly why an envelope was refused, so a caller (or an
// audit log) can tell a forged signature from a stale replay from an expired
// command, rather than a single opaque "no".
type RejectReason string

const (
	Accepted       RejectReason = ""
	ReasonNoKey    RejectReason = "unknown_device"
	ReasonBadSig   RejectReason = "invalid_signature"
	ReasonExpired  RejectReason = "expired"
	ReasonReplayed RejectReason = "replayed_or_stale_counter"
)

// KeyStore is the set of per-device secret keys the agent was provisioned
// with, standing in for keys enrolled out of band (the real analogue is the
// Virtual Key exchange). It never changes at runtime.
type KeyStore map[string][]byte

// Verifier holds one monotonic counter per device and is safe for concurrent
// use, since envelopes for many devices (and, under attack, many forged
// envelopes for the same device) can arrive at once.
type Verifier struct {
	keys KeyStore
	mu   sync.Mutex
	last map[string]uint64
	now  func() time.Time
}

func NewVerifier(keys KeyStore) *Verifier {
	return &Verifier{keys: keys, last: make(map[string]uint64), now: time.Now}
}

// Verify applies the three checks in an order chosen so failures are cheap:
// an unknown device or a bad signature is rejected before ever taking the
// per-device lock, so a flood of forged envelopes for a real device cannot
// itself become a way to serialize the agent (a cheap denial-of-service on
// the lock). The order does not change the result, only its cost.
func (v *Verifier) Verify(e Envelope) RejectReason {
	key, ok := v.keys[e.DeviceID]
	if !ok {
		return ReasonNoKey
	}
	if !verifySignature(key, e) {
		return ReasonBadSig
	}
	if e.ExpiresAt <= v.now().Unix() {
		return ReasonExpired
	}

	v.mu.Lock()
	defer v.mu.Unlock()
	if e.Counter <= v.last[e.DeviceID] {
		return ReasonReplayed
	}
	v.last[e.DeviceID] = e.Counter
	return Accepted
}

// LastCounter reports the highest counter this device has had accepted, for
// tests that assert the anti-replay state advanced correctly.
func (v *Verifier) LastCounter(deviceID string) uint64 {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.last[deviceID]
}
