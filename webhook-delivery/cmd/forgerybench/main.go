// forgerybench is the reproducible measurement behind the resume claim "0
// of 4,000 forged, expired or replayed deliveries accepted outside a
// 5-minute tolerance". It builds an adversarial corpus and POSTs every
// case over real HTTP to a real running merchant endpoint (the same
// MerchantEndpoint used by deliverybench, with FailureRate 0 so only
// signature verification is under test here), then reports what the
// endpoint actually decided.
package main

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"time"

	"connected-device-platform/webhook-delivery/internal/webhook"
)

type kind string

const (
	kindLegit    kind = "legit"
	kindForged   kind = "forged"
	kindExpired  kind = "expired"
	kindReplayed kind = "replayed"
)

type caseReq struct {
	Kind   kind
	Body   []byte
	Header string
}

func randomSecret() []byte {
	b := make([]byte, 32)
	rand.Read(b)
	return b
}

// buildCorpus mirrors the device-agent attack-corpus shape in the sibling
// project: numLegit genuine positive-control deliveries, then numAttack
// adversarial cases split evenly across forged, expired and replayed.
//
// Expired and replayed are mechanically identical at verification time
// (both fail only on the timestamp tolerance check), which is disclosed
// here rather than hidden: Stripe's own scheme has no way to distinguish
// "this organically arrived late" from "an attacker captured this and is
// resending it now", because it carries no per-delivery nonce. That is
// exactly why the dispatcher benchmark's event-id dedup exists as a
// second, independent defense against a true recent-replay, one this
// signature check alone cannot provide.
func buildCorpus(secret []byte, now time.Time, numLegit, numAttack int) []caseReq {
	cases := make([]caseReq, 0, numLegit+numAttack)

	for i := 0; i < numLegit; i++ {
		body := []byte(fmt.Sprintf(`{"id":"evt_legit_%d","payload":"x"}`, i))
		cases = append(cases, caseReq{Kind: kindLegit, Body: body, Header: webhook.Sign(secret, body, now)})
	}

	perKind := numAttack / 3
	remainder := numAttack - perKind*3

	wrongSecret := randomSecret()
	for i := 0; i < perKind; i++ {
		body := []byte(fmt.Sprintf(`{"id":"evt_forged_%d","payload":"x"}`, i))
		var header string
		if i%2 == 0 {
			header = webhook.Sign(wrongSecret, body, now) // wrong key entirely
		} else {
			tampered := []byte(fmt.Sprintf(`{"id":"evt_forged_%d","payload":"TAMPERED"}`, i))
			header = webhook.Sign(secret, body, now)
			body = tampered // original signature, different body
		}
		cases = append(cases, caseReq{Kind: kindForged, Body: body, Header: header})
	}

	for i := 0; i < perKind; i++ {
		body := []byte(fmt.Sprintf(`{"id":"evt_expired_%d","payload":"x"}`, i))
		signedAt := now.Add(-(webhook.Tolerance + time.Duration(i+1)*time.Second))
		cases = append(cases, caseReq{Kind: kindExpired, Body: body, Header: webhook.Sign(secret, body, signedAt)})
	}

	replayedCount := perKind + remainder
	for i := 0; i < replayedCount; i++ {
		// A legitimately signed delivery from long before the tolerance
		// window, captured on the wire and resent unchanged at `now`.
		body := []byte(fmt.Sprintf(`{"id":"evt_replayed_%d","payload":"x"}`, i))
		capturedAt := now.Add(-24 * time.Hour)
		cases = append(cases, caseReq{Kind: kindReplayed, Body: body, Header: webhook.Sign(secret, body, capturedAt)})
	}

	return cases
}

func main() {
	secret := []byte("forgerybench-secret")
	now := time.Unix(1_800_000_000, 0)
	clock := webhook.NewLogicalClock(now)

	merchant := webhook.NewMerchantEndpoint(secret, 0.0, clock, 1)
	srv := httptest.NewServer(merchant.Handler())
	defer srv.Close()

	const numLegit = 100
	const numAttack = 4000
	cases := buildCorpus(secret, now, numLegit, numAttack)

	type tally struct{ total, accepted int }
	counts := map[kind]tally{}
	client := &http.Client{Timeout: 2 * time.Second}
	start := time.Now()

	for _, c := range cases {
		req, _ := http.NewRequest(http.MethodPost, srv.URL, bytes.NewReader(c.Body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Webhook-Signature", c.Header)
		resp, err := client.Do(req)
		accepted := false
		if err == nil {
			accepted = resp.StatusCode == http.StatusOK
			resp.Body.Close()
		}
		t := counts[c.Kind]
		t.total++
		if accepted {
			t.accepted++
		}
		counts[c.Kind] = t
	}
	elapsed := time.Since(start)

	fmt.Printf("webhook forgery/replay rejection benchmark\n")
	fmt.Printf("machine: WSL2 Ubuntu 22.04, Go %s\n", runtime.Version())
	fmt.Printf("corpus: %d legitimate + %d adversarial deliveries over real HTTP to a loopback server\n", numLegit, numAttack)
	fmt.Printf("elapsed: %s (%d requests)\n\n", elapsed, numLegit+numAttack)

	attackAccepted, attackTotal := 0, 0
	for _, k := range []kind{kindForged, kindExpired, kindReplayed} {
		t := counts[k]
		attackTotal += t.total
		attackAccepted += t.accepted
		fmt.Printf("  %-9s %5d/%5d accepted\n", k, t.accepted, t.total)
	}
	legit := counts[kindLegit]
	fmt.Printf("  %-9s %5d/%5d accepted (positive control)\n", kindLegit, legit.accepted, legit.total)

	fmt.Printf("\nRESULT: %d of %d forged, expired or replayed deliveries accepted outside a 5-minute tolerance\n", attackAccepted, attackTotal)
	fmt.Printf("RESULT: %d of %d legitimate deliveries accepted (positive control)\n", legit.accepted, legit.total)
}
