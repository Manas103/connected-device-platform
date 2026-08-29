// Package agent implements the device-side half of the signed command path:
// verifying that an envelope really came from the backend that holds this
// device's key, was not replayed, and has not expired.
package agent

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// Envelope is the wire format a command arrives in. It mirrors exactly what
// the Rails backend's Device#build_envelope! produces.
type Envelope struct {
	DeviceID  string `json:"device_id"`
	Command   string `json:"command"`
	Counter   uint64 `json:"counter"`
	ExpiresAt int64  `json:"expires_at"` // unix seconds
	Signature string `json:"signature"`  // hex HMAC-SHA256
}

// canonicalMessage must byte-for-byte match Device.canonical_message on the
// Rails side, since it is what both ends sign and verify.
func canonicalMessage(deviceID, command string, counter uint64, expiresAt int64) []byte {
	return []byte(fmt.Sprintf("%s|%s|%d|%d", deviceID, command, counter, expiresAt))
}

// Sign computes the HMAC-SHA256 hex signature for a candidate envelope. Used
// by the attack-corpus generator to build legitimate envelopes and, with a
// wrong key or a tampered field, forged ones.
func Sign(secretKey []byte, deviceID, command string, counter uint64, expiresAt int64) string {
	mac := hmac.New(sha256.New, secretKey)
	mac.Write(canonicalMessage(deviceID, command, counter, expiresAt))
	return hex.EncodeToString(mac.Sum(nil))
}

func verifySignature(secretKey []byte, e Envelope) bool {
	expected := Sign(secretKey, e.DeviceID, e.Command, e.Counter, e.ExpiresAt)
	// Constant-time compare: signature verification is exactly the kind of
	// check where a timing side channel would leak information to an attacker
	// probing byte by byte.
	return hmac.Equal([]byte(expected), []byte(e.Signature))
}
