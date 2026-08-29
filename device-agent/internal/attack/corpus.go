// Package attack builds the adversarial envelope corpus the benchmark and the
// tests fire at the agent: replayed, expired and forged envelopes, plus a
// smaller set of genuinely legitimate ones as a positive control (an agent
// that rejects everything would trivially "pass" a 0-of-4000 measurement,
// which is exactly the kind of vacuous result the positive control rules out).
package attack

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"connected-device-platform/device-agent/internal/agent"
)

type Envelope = agent.Envelope

type Kind string

const (
	KindLegit    Kind = "legit"
	KindReplayed Kind = "replayed"
	KindExpired  Kind = "expired"
	KindForged   Kind = "forged"
)

type Case struct {
	Kind     Kind
	Envelope Envelope
}

func randomKey() []byte {
	b := make([]byte, 32)
	rand.Read(b)
	return b
}

func RandomHexKey() string {
	return hex.EncodeToString(randomKey())
}

// Build generates numLegit genuinely valid, strictly-increasing-counter
// envelopes for deviceID, then numAttack adversarial envelopes split evenly
// across replayed, expired and forged. The legit envelopes are issued first
// so a real "replayed" case can reuse one of their exact counters.
func Build(deviceID string, key []byte, numLegit, numAttack int) []Case {
	cases := make([]Case, 0, numLegit+numAttack)
	now := time.Now().Unix()

	legit := make([]Envelope, 0, numLegit)
	for i := 1; i <= numLegit; i++ {
		counter := uint64(i)
		expiresAt := now + 30
		e := Envelope{
			DeviceID: deviceID, Command: "unlock", Counter: counter, ExpiresAt: expiresAt,
			Signature: agent.Sign(key, deviceID, "unlock", counter, expiresAt),
		}
		legit = append(legit, e)
		cases = append(cases, Case{Kind: KindLegit, Envelope: e})
	}

	perKind := numAttack / 3
	remainder := numAttack - perKind*3

	// Replayed: exact byte-for-byte resends of already-legitimate envelopes.
	// A signature-forger does not need to break HMAC-SHA256 to try this; an
	// attacker who merely observed traffic on the wire can attempt it.
	for i := 0; i < perKind; i++ {
		src := legit[i%len(legit)]
		cases = append(cases, Case{Kind: KindReplayed, Envelope: src})
	}

	// Expired: valid signature over a real, never-before-seen counter, but an
	// expiry already in the past, as if captured and replayed late.
	nextCounter := uint64(numLegit + 1)
	for i := 0; i < perKind; i++ {
		counter := nextCounter
		nextCounter++
		expiresAt := now - 60
		cases = append(cases, Case{Kind: KindExpired, Envelope: Envelope{
			DeviceID: deviceID, Command: "unlock", Counter: counter, ExpiresAt: expiresAt,
			Signature: agent.Sign(key, deviceID, "unlock", counter, expiresAt),
		}})
	}

	// Forged: three sub-variants so "forged" is not just one trick: wrong key
	// entirely, a tampered command with the original signature carried over,
	// and a tampered counter with the original signature carried over.
	forgedCount := perKind + remainder
	wrongKey := randomKey()
	for i := 0; i < forgedCount; i++ {
		counter := nextCounter
		nextCounter++
		expiresAt := now + 30
		switch i % 3 {
		case 0:
			cases = append(cases, Case{Kind: KindForged, Envelope: Envelope{
				DeviceID: deviceID, Command: "unlock", Counter: counter, ExpiresAt: expiresAt,
				Signature: agent.Sign(wrongKey, deviceID, "unlock", counter, expiresAt),
			}})
		case 1:
			validSig := agent.Sign(key, deviceID, "unlock", counter, expiresAt)
			cases = append(cases, Case{Kind: KindForged, Envelope: Envelope{
				DeviceID: deviceID, Command: "unlock_all_doors", Counter: counter, ExpiresAt: expiresAt,
				Signature: validSig,
			}})
		default:
			validSig := agent.Sign(key, deviceID, "unlock", counter, expiresAt)
			cases = append(cases, Case{Kind: KindForged, Envelope: Envelope{
				DeviceID: deviceID, Command: "unlock", Counter: counter + 1000, ExpiresAt: expiresAt,
				Signature: validSig,
			}})
		}
	}

	return cases
}
