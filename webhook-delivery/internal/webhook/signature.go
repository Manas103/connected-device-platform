// Package webhook implements Stripe's own published outbound-webhook
// mechanism end to end: a timestamped HMAC-SHA256 signature compared in
// constant time, a 5-minute tolerance window, exponential-backoff retries
// into a dead-letter queue, and event-id deduplication on the receiving
// side, since at-least-once delivery means a consumer will see some events
// more than once by design.
package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Tolerance mirrors Stripe's own documented default: a signature whose
// timestamp is more than 5 minutes from now, in either direction, is
// rejected, regardless of whether the signature itself is valid.
const Tolerance = 5 * time.Minute

// Sign produces the header value in the same "t=<unix>,v1=<hex hmac>" shape
// Stripe's Stripe-Signature header uses, signing the timestamp concatenated
// with the raw payload.
func Sign(secret, payload []byte, t time.Time) string {
	return fmt.Sprintf("t=%d,v1=%s", t.Unix(), computeSignature(secret, payload, t.Unix()))
}

func computeSignature(secret, payload []byte, unixTS int64) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(strconv.FormatInt(unixTS, 10)))
	mac.Write([]byte("."))
	mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

type VerifyResult string

const (
	Accepted         VerifyResult = "accepted"
	MalformedHeader  VerifyResult = "malformed_header"
	BadSignature     VerifyResult = "bad_signature"
	OutsideTolerance VerifyResult = "outside_tolerance"
)

// Verify parses a Stripe-Signature-shaped header and checks it against
// payload and secret, with the tolerance window measured against now.
//
// The signature comparison is constant-time (hmac.Equal), which is the
// part of this function that actually needs to be: a timing side channel
// on the header-shape parse or the timestamp comparison leaks nothing an
// attacker does not already see in the header itself, but a timing
// side channel on the signature comparison would let an attacker recover
// the correct signature one byte at a time.
func Verify(header string, secret, payload []byte, now time.Time) VerifyResult {
	var ts int64
	var sig string
	foundTS, foundSig := false, false

	for _, part := range strings.Split(header, ",") {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "t":
			parsed, err := strconv.ParseInt(kv[1], 10, 64)
			if err != nil {
				return MalformedHeader
			}
			ts = parsed
			foundTS = true
		case "v1":
			sig = kv[1]
			foundSig = true
		}
	}
	if !foundTS || !foundSig {
		return MalformedHeader
	}

	expected := computeSignature(secret, payload, ts)
	if !hmac.Equal([]byte(expected), []byte(sig)) {
		return BadSignature
	}

	age := now.Sub(time.Unix(ts, 0))
	if age < 0 {
		age = -age
	}
	if age > Tolerance {
		return OutsideTolerance
	}
	return Accepted
}
