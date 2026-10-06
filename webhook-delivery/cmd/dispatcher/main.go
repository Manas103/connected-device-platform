// dispatcher is the long-running production shape of this project: it
// polls Redis for events whose retry time has arrived, using a real
// wall-clock, and delivers them over real HTTP, recording every attempt in
// Postgres. deliverybench exercises the same Dispatcher type with a
// logical clock instead; this binary is what would actually run.
package main

import (
	"context"
	"database/sql"
	"flag"
	"log"
	"net/http"
	"time"

	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"

	"connected-device-platform/webhook-delivery/internal/webhook"
)

func main() {
	dsn := flag.String("db-dsn", "postgres://ldamuser:ldampass@localhost/webhook_delivery?sslmode=disable", "Postgres DSN")
	redisAddr := flag.String("redis-addr", "localhost:6379", "Redis address")
	redisDB := flag.Int("redis-db", 2, "Redis logical DB number")
	targetURL := flag.String("target-url", "http://localhost:4000/webhooks", "merchant endpoint to deliver to")
	secret := flag.String("secret", "", "shared signing secret (required)")
	pollInterval := flag.Duration("poll-interval", 500*time.Millisecond, "how often to check for due events when the schedule is empty")
	flag.Parse()

	if *secret == "" {
		log.Fatal("-secret is required")
	}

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
	ctx := context.Background()

	dispatcher := &webhook.Dispatcher{
		Store:       store,
		Redis:       rdb,
		HTTPClient:  &http.Client{Timeout: 10 * time.Second},
		Secret:      []byte(*secret),
		TargetURL:   *targetURL,
		Clock:       webhook.RealClock{},
		ZKey:        "webhook:schedule",
		AttemptsKey: "webhook:attempts",
	}

	log.Printf("dispatcher polling %s every %s, delivering to %s", "webhook:schedule", *pollInterval, *targetURL)
	for {
		due, err := dispatcher.DueEvents(ctx, 500)
		if err != nil {
			log.Printf("due-events error: %v", err)
			time.Sleep(*pollInterval)
			continue
		}
		if len(due) == 0 {
			time.Sleep(*pollInterval)
			continue
		}
		for _, id := range due {
			payload, err := fetchPayload(db, id)
			if err != nil {
				log.Printf("payload lookup failed for %s: %v", id, err)
				continue
			}
			if err := dispatcher.Attempt(ctx, id, payload); err != nil {
				log.Printf("attempt error for %s: %v", id, err)
			}
		}
	}
}

func fetchPayload(db *sql.DB, eventID string) (string, error) {
	var payload string
	err := db.QueryRow(`SELECT payload FROM webhook_events WHERE id = $1`, eventID).Scan(&payload)
	return payload, err
}
