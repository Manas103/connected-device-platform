package agent

import "time"

// ReferenceVerifier is a deliberately naive, independently-written
// reimplementation of the anti-replay rule: instead of tracking only the
// highest accepted counter per device (what Verifier does, for O(1) checks),
// it keeps the full set of every counter ever accepted and rejects a counter
// that is already in the set or that is not greater than the maximum of the
// set. It exists only so tests can diff its decisions against Verifier's on
// long randomized sequences; if the two ever disagree, the fast path has a
// bug the obvious-but-slow path does not.
type ReferenceVerifier struct {
	keys     KeyStore
	accepted map[string]map[uint64]bool
	now      func() time.Time
}

func NewReferenceVerifier(keys KeyStore) *ReferenceVerifier {
	return &ReferenceVerifier{keys: keys, accepted: make(map[string]map[uint64]bool), now: time.Now}
}

func (r *ReferenceVerifier) Verify(e Envelope) RejectReason {
	key, ok := r.keys[e.DeviceID]
	if !ok {
		return ReasonNoKey
	}
	if !verifySignature(key, e) {
		return ReasonBadSig
	}
	if e.ExpiresAt <= r.now().Unix() {
		return ReasonExpired
	}

	seen := r.accepted[e.DeviceID]
	var max uint64
	for counter := range seen {
		if counter > max {
			max = counter
		}
	}
	if seen[e.Counter] || e.Counter <= max {
		return ReasonReplayed
	}
	if seen == nil {
		seen = make(map[uint64]bool)
		r.accepted[e.DeviceID] = seen
	}
	seen[e.Counter] = true
	return Accepted
}
