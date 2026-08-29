// attackbench is the reproducible measurement behind the resume claim: "the Go
// device agent accepted 0 of 4,000 replayed, expired and forged envelopes".
// It starts a real agent HTTP server on an OS-assigned loopback port, builds
// the adversarial corpus, POSTs every envelope over real HTTP (not an
// in-process function call), and reports what the agent actually decided.
package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"time"

	"connected-device-platform/device-agent/internal/agent"
	"connected-device-platform/device-agent/internal/attack"
)

func main() {
	deviceID := "dev_benchmark0001"
	keyHex := attack.RandomHexKey()
	key, _ := hex.DecodeString(keyHex)

	verifier := agent.NewVerifier(agent.KeyStore{deviceID: key})
	srv := httptest.NewServer(agent.NewServer(verifier).Handler())
	defer srv.Close()

	const numLegit = 100
	const numAttack = 4000
	cases := attack.Build(deviceID, key, numLegit, numAttack)

	counts := map[attack.Kind]struct{ total, accepted int }{}
	client := &http.Client{Timeout: 2 * time.Second}
	start := time.Now()

	for _, c := range cases {
		body, _ := json.Marshal(c.Envelope)
		resp, err := client.Post(srv.URL+"/agent/envelope", "application/json", bytes.NewReader(body))
		if err != nil {
			panic(err)
		}
		var out struct {
			Accepted bool   `json:"accepted"`
			Reason   string `json:"reason"`
		}
		json.NewDecoder(resp.Body).Decode(&out)
		resp.Body.Close()

		entry := counts[c.Kind]
		entry.total++
		if out.Accepted {
			entry.accepted++
		}
		counts[c.Kind] = entry
	}

	elapsed := time.Since(start)

	fmt.Printf("device agent attack benchmark\n")
	fmt.Printf("machine: WSL2 Ubuntu 22.04, Go %s\n", goVersion())
	fmt.Printf("corpus: %d legitimate + %d adversarial envelopes over real HTTP to a loopback server\n", numLegit, numAttack)
	fmt.Printf("elapsed: %s (%d requests)\n\n", elapsed, numLegit+numAttack)

	attackAccepted := 0
	attackTotal := 0
	for _, kind := range []attack.Kind{attack.KindReplayed, attack.KindExpired, attack.KindForged} {
		e := counts[kind]
		attackTotal += e.total
		attackAccepted += e.accepted
		fmt.Printf("  %-9s %5d/%5d accepted\n", kind, e.accepted, e.total)
	}
	legit := counts[attack.KindLegit]
	fmt.Printf("  %-9s %5d/%5d accepted (positive control)\n", attack.KindLegit, legit.accepted, legit.total)

	fmt.Printf("\nRESULT: the Go device agent accepted %d of %d replayed, expired and forged envelopes\n",
		attackAccepted, attackTotal)
	fmt.Printf("RESULT: the Go device agent accepted %d of %d legitimate envelopes (positive control)\n",
		legit.accepted, legit.total)
}

func goVersion() string {
	return runtime.Version()
}
