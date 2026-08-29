// agent runs the device-side verifier as a standalone HTTP service, the way it
// would run on an actual vehicle's connectivity module. Keys are provisioned
// from a JSON file at startup (device_id -> hex secret key), simulating the
// out-of-band key enrollment step; this binary never talks to the Rails
// backend directly, by design, since the two exist so that neither trusts the
// other's memory of what happened.
package main

import (
	"encoding/hex"
	"encoding/json"
	"flag"
	"log"
	"net"
	"net/http"
	"os"

	"connected-device-platform/device-agent/internal/agent"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:0", "listen address")
	keysPath := flag.String("keys", "", "path to a JSON file mapping device_id to a hex secret key")
	flag.Parse()

	keys := agent.KeyStore{}
	if *keysPath != "" {
		raw, err := os.ReadFile(*keysPath)
		if err != nil {
			log.Fatalf("reading keys file: %v", err)
		}
		var hexKeys map[string]string
		if err := json.Unmarshal(raw, &hexKeys); err != nil {
			log.Fatalf("parsing keys file: %v", err)
		}
		for id, h := range hexKeys {
			k, err := hex.DecodeString(h)
			if err != nil {
				log.Fatalf("device %s: key is not valid hex: %v", id, err)
			}
			keys[id] = k
		}
	}

	verifier := agent.NewVerifier(keys)
	server := agent.NewServer(verifier)

	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	log.Printf("device agent listening on %s with %d provisioned device key(s)", listener.Addr(), len(keys))
	log.Fatal(http.Serve(listener, server.Handler()))
}
