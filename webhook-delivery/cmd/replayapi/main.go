// replayapi serves the JSON the React replay console renders: the event
// list with its terminal status, and, per event, its full attempt history.
// A resend re-enqueues an event exactly the way a fresh delivery would be,
// which is the only write path this API exposes.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"strings"
	"time"

	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"

	"connected-device-platform/webhook-delivery/internal/webhook"
)

func main() {
	addr := flag.String("addr", ":4100", "listen address")
	dsn := flag.String("db-dsn", "postgres://ldamuser:ldampass@localhost/webhook_delivery?sslmode=disable", "Postgres DSN")
	redisAddr := flag.String("redis-addr", "localhost:6379", "Redis address")
	redisDB := flag.Int("redis-db", 2, "Redis logical DB number")
	flag.Parse()

	db, err := sql.Open("postgres", *dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	store := webhook.NewStore(db)
	if err := store.Migrate(); err != nil {
		log.Fatal(err)
	}

	rdb := redis.NewClient(&redis.Options{Addr: *redisAddr, DB: *redisDB})
	dispatcher := &webhook.Dispatcher{
		Store: store, Redis: rdb, Clock: webhook.RealClock{},
		ZKey: "webhook:schedule", AttemptsKey: "webhook:attempts",
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/webhooks/events", func(w http.ResponseWriter, r *http.Request) {
		events, err := store.ListEvents(200)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, events)
	})
	mux.HandleFunc("/webhooks/events/", func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/webhooks/events/")
		if strings.HasSuffix(rest, "/attempts") {
			eventID := strings.TrimSuffix(rest, "/attempts")
			history, err := store.AttemptHistory(eventID)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			writeJSON(w, history)
			return
		}
		if strings.HasSuffix(rest, "/resend") && r.Method == http.MethodPost {
			eventID := strings.TrimSuffix(rest, "/resend")
			if err := store.ResetForResend(eventID); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			if err := dispatcher.Enqueue(context.Background(), eventID); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusAccepted)
			return
		}
		http.NotFound(w, r)
	})

	srv := &http.Server{Addr: *addr, Handler: withCORS(mux), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("replay console API listening on %s", *addr)
	log.Fatal(srv.ListenAndServe())
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if v == nil {
		w.Write([]byte("[]"))
		return
	}
	json.NewEncoder(w).Encode(v)
}

// withCORS allows the webpack dev server's own origin to call this API
// directly during development, without needing a proxy entry for it.
func withCORS(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST")
		h.ServeHTTP(w, r)
	})
}
