// deliverybench is the reproducible measurement behind two resume claims:
// "250,000 of 250,000 events eventually delivered through a 30% injected
// endpoint failure rate" and "0 duplicate side effects on a consumer
// deduplicating on event id". It enqueues 250,000 real events into Redis,
// runs the dispatcher against a real HTTP merchant endpoint that drops
// responses on a seeded 30% of otherwise-valid requests, and reports what
// actually happened: real HTTP traffic, a real Postgres system of record,
// a real Redis retry schedule, and a logical clock so the run does not
// have to sleep through real wall-clock exponential backoff 250,000 times
// over (see internal/webhook/clock.go; disclosed, not hidden).
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync"
	"time"

	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"

	"connected-device-platform/webhook-delivery/internal/webhook"
)

func main() {
	numEvents := flag.Int("events", 250_000, "number of events to enqueue")
	failureRate := flag.Float64("failure-rate", 0.30, "fraction of valid deliveries whose response is dropped")
	workers := flag.Int("workers", 64, "concurrent delivery workers")
	dsn := flag.String("db-dsn", "postgres://ldamuser:ldampass@localhost/webhook_delivery_bench?sslmode=disable", "Postgres DSN")
	redisAddr := flag.String("redis-addr", "localhost:6379", "Redis address")
	redisDB := flag.Int("redis-db", 3, "Redis logical DB number, isolated from other projects")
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
	if err := store.Truncate(); err != nil {
		log.Fatal(err)
	}

	rdb := redis.NewClient(&redis.Options{Addr: *redisAddr, DB: *redisDB})
	ctx := context.Background()
	runID := fmt.Sprintf("deliverybench_%d", time.Now().UnixNano())
	zKey := runID + ":schedule"
	attemptsKey := runID + ":attempts"
	rdb.Del(ctx, zKey, attemptsKey)
	defer rdb.Del(ctx, zKey, attemptsKey)

	secret := []byte("deliverybench-secret")
	clock := webhook.NewLogicalClock(time.Unix(1_800_000_000, 0))
	merchant := webhook.NewMerchantEndpoint(secret, *failureRate, clock, 20261005)
	srv := httptest.NewServer(merchant.Handler())
	defer srv.Close()

	dispatcher := &webhook.Dispatcher{
		Store:       store,
		Redis:       rdb,
		HTTPClient:  &http.Client{Timeout: 5 * time.Second},
		Secret:      secret,
		TargetURL:   srv.URL,
		Clock:       clock,
		ZKey:        zKey,
		AttemptsKey: attemptsKey,
	}

	fmt.Printf("enqueueing %d events...\n", *numEvents)
	enqueueStart := time.Now()
	eventPayload := make(map[string]string, *numEvents)
	const batchSize = 2000
	for batchStart := 0; batchStart < *numEvents; batchStart += batchSize {
		batchEnd := batchStart + batchSize
		if batchEnd > *numEvents {
			batchEnd = *numEvents
		}
		ids := make([]string, 0, batchEnd-batchStart)
		payloads := make([]string, 0, batchEnd-batchStart)
		for i := batchStart; i < batchEnd; i++ {
			id := fmt.Sprintf("evt_%08x", i)
			payload := fmt.Sprintf(`{"kind":"charge.succeeded","seq":%d}`, i)
			eventPayload[id] = payload
			ids = append(ids, id)
			payloads = append(payloads, payload)
		}
		if err := store.InsertEventsBatch(ids, payloads, clock.Now()); err != nil {
			log.Fatal(err)
		}
		if err := dispatcher.EnqueueBatch(ctx, ids); err != nil {
			log.Fatal(err)
		}
	}
	fmt.Printf("enqueued in %s\n", time.Since(enqueueStart))

	start := time.Now()
	rounds := 0
	for {
		due, err := dispatcher.DueEvents(ctx, 10_000)
		if err != nil {
			log.Fatal(err)
		}
		if len(due) == 0 {
			next, ok, err := dispatcher.NextReadyAt(ctx)
			if err != nil {
				log.Fatal(err)
			}
			if !ok {
				break // schedule empty: every event delivered or dead-lettered
			}
			clock.SetNow(time.UnixMilli(next))
			continue
		}

		rounds++
		var wg sync.WaitGroup
		sem := make(chan struct{}, *workers)
		for _, id := range due {
			wg.Add(1)
			sem <- struct{}{}
			go func(id string) {
				defer wg.Done()
				defer func() { <-sem }()
				if err := dispatcher.Attempt(ctx, id, eventPayload[id]); err != nil {
					log.Printf("attempt error for %s: %v", id, err)
				}
			}(id)
		}
		wg.Wait()
	}
	elapsed := time.Since(start)

	delivered, _ := store.DeliveredCount()
	deadLettered, _ := store.DeadLetterCount()
	redelivered := merchant.RedeliveredEventCount()
	duplicateSideEffects := merchant.DuplicateSideEffects()
	processed := merchant.ProcessedEventCount()

	fmt.Printf("\nwebhook delivery benchmark\n")
	fmt.Printf("machine: WSL2 Ubuntu 22.04, Go %s\n", runtime.Version())
	fmt.Printf("%d events, %d dispatch rounds, %.0f%% injected per-attempt endpoint failure, logical clock, wall time %s\n",
		*numEvents, rounds, *failureRate*100, elapsed)
	fmt.Printf("\nRESULT: %d of %d events eventually delivered through a %.0f%% injected endpoint failure rate\n",
		delivered, *numEvents, *failureRate*100)
	fmt.Printf("RESULT: %d events exhausted %d attempts and were moved to the dead-letter queue\n", deadLettered, webhook.MaxAttempts)
	fmt.Printf("RESULT: %d of %d events were genuinely redelivered (received by the merchant endpoint more than once)\n", redelivered, processed)
	fmt.Printf("RESULT: %d duplicate side effects on a consumer deduplicating on event id\n", duplicateSideEffects)
}
