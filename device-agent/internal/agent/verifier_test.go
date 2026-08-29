package agent

import (
	"math/rand"
	"sync"
	"testing"
	"time"
)

func testKey() []byte { return []byte("test-secret-key-0123456789abcdef") }

func envelopeAt(deviceID, command string, counter uint64, expiresAt int64, key []byte) Envelope {
	return Envelope{
		DeviceID: deviceID, Command: command, Counter: counter, ExpiresAt: expiresAt,
		Signature: Sign(key, deviceID, command, counter, expiresAt),
	}
}

func TestAcceptsAFreshValidEnvelope(t *testing.T) {
	v := NewVerifier(KeyStore{"d1": testKey()})
	e := envelopeAt("d1", "unlock", 1, time.Now().Unix()+30, testKey())
	if reason := v.Verify(e); reason != Accepted {
		t.Fatalf("expected accepted, got %q", reason)
	}
}

func TestRejectsExactReplay(t *testing.T) {
	v := NewVerifier(KeyStore{"d1": testKey()})
	e := envelopeAt("d1", "unlock", 1, time.Now().Unix()+30, testKey())
	if reason := v.Verify(e); reason != Accepted {
		t.Fatalf("first send should be accepted, got %q", reason)
	}
	if reason := v.Verify(e); reason != ReasonReplayed {
		t.Fatalf("exact replay should be rejected as replayed, got %q", reason)
	}
}

func TestRejectsAStaleLowerCounterEvenIfNeverSeenExactly(t *testing.T) {
	v := NewVerifier(KeyStore{"d1": testKey()})
	v.Verify(envelopeAt("d1", "unlock", 10, time.Now().Unix()+30, testKey()))
	e := envelopeAt("d1", "lock", 3, time.Now().Unix()+30, testKey())
	if reason := v.Verify(e); reason != ReasonReplayed {
		t.Fatalf("counter below the high-water mark should be rejected, got %q", reason)
	}
}

func TestRejectsAnExpiredEnvelope(t *testing.T) {
	v := NewVerifier(KeyStore{"d1": testKey()})
	e := envelopeAt("d1", "unlock", 1, time.Now().Unix()-1, testKey())
	if reason := v.Verify(e); reason != ReasonExpired {
		t.Fatalf("expected expired, got %q", reason)
	}
}

func TestRejectsATamperedCommandDespiteAValidOriginalSignature(t *testing.T) {
	v := NewVerifier(KeyStore{"d1": testKey()})
	e := envelopeAt("d1", "unlock", 1, time.Now().Unix()+30, testKey())
	e.Command = "unlock_all_doors" // tamper after signing
	if reason := v.Verify(e); reason != ReasonBadSig {
		t.Fatalf("expected invalid_signature, got %q", reason)
	}
}

func TestRejectsAnEnvelopeSignedWithTheWrongKey(t *testing.T) {
	v := NewVerifier(KeyStore{"d1": testKey()})
	e := envelopeAt("d1", "unlock", 1, time.Now().Unix()+30, []byte("wrong-key"))
	if reason := v.Verify(e); reason != ReasonBadSig {
		t.Fatalf("expected invalid_signature, got %q", reason)
	}
}

func TestRejectsAnEnvelopeForAnUnprovisionedDevice(t *testing.T) {
	v := NewVerifier(KeyStore{"d1": testKey()})
	e := envelopeAt("ghost-device", "unlock", 1, time.Now().Unix()+30, testKey())
	if reason := v.Verify(e); reason != ReasonNoKey {
		t.Fatalf("expected unknown_device, got %q", reason)
	}
}

func TestCounterAdvancesOnlyOnAcceptance(t *testing.T) {
	v := NewVerifier(KeyStore{"d1": testKey()})
	v.Verify(envelopeAt("d1", "unlock", 1, time.Now().Unix()+30, testKey()))
	v.Verify(envelopeAt("d1", "unlock", 1, time.Now().Unix()-1, []byte("wrong"))) // rejected, must not move the counter
	if got := v.LastCounter("d1"); got != 1 {
		t.Fatalf("expected last counter to stay at 1, got %d", got)
	}
}

// TestConcurrentEnvelopesForOneDeviceNeverDoubleAccept fires many goroutines
// at the same device with the same counter simultaneously. Exactly one must
// win; a race in the lock would let more than one through.
func TestConcurrentEnvelopesForOneDeviceNeverDoubleAccept(t *testing.T) {
	v := NewVerifier(KeyStore{"d1": testKey()})
	e := envelopeAt("d1", "unlock", 1, time.Now().Unix()+30, testKey())

	const n = 200
	results := make(chan RejectReason, n)
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			results <- v.Verify(e)
		}()
	}
	wg.Wait()
	close(results)

	accepted := 0
	for r := range results {
		if r == Accepted {
			accepted++
		}
	}
	if accepted != 1 {
		t.Fatalf("expected exactly 1 acceptance out of %d concurrent identical envelopes, got %d", n, accepted)
	}
}

// TestDiffersAgainstReferenceOverRandomSequences is the reference-oracle
// check: Verifier's O(1) high-water-mark tracking and ReferenceVerifier's
// independently written full-history set must agree on every decision, for
// many random per-device counter sequences (including out-of-order ones).
func TestDiffersAgainstReferenceOverRandomSequences(t *testing.T) {
	rng := rand.New(rand.NewSource(20260829))
	key := testKey()
	keys := KeyStore{"d1": key}

	for trial := 0; trial < 200; trial++ {
		fast := NewVerifier(keys)
		slow := NewReferenceVerifier(keys)

		n := 1 + rng.Intn(40)
		for i := 0; i < n; i++ {
			counter := uint64(rng.Intn(20))
			expiresAt := time.Now().Unix() + 30
			e := envelopeAt("d1", "unlock", counter, expiresAt, key)

			gotFast := fast.Verify(e)
			gotSlow := slow.Verify(e)
			if gotFast != gotSlow {
				t.Fatalf("trial %d step %d counter %d: fast=%q slow=%q disagree", trial, i, counter, gotFast, gotSlow)
			}
		}
	}
}
