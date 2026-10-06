package webhook

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"
)

// These are integration tests against a real local Postgres and a real
// local Redis, per the playbook convention: they skip cleanly, not
// fatally, when either is unreachable, rather than mocking the services
// the resume claim is actually about.

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func testStore(t *testing.T) *Store {
	t.Helper()
	dsn := envOr("WEBHOOK_TEST_DB_DSN", "postgres://ldamuser:ldampass@localhost/webhook_delivery_test?sslmode=disable")
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Skipf("skipping: cannot open Postgres: %v", err)
	}
	if err := db.Ping(); err != nil {
		t.Skipf("skipping: Postgres unreachable at %s: %v", dsn, err)
	}
	store := NewStore(db)
	if err := store.Migrate(); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := store.Truncate(); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return store
}

func testRedis(t *testing.T) *redis.Client {
	t.Helper()
	addr := envOr("WEBHOOK_TEST_REDIS_ADDR", "localhost:6379")
	rdb := redis.NewClient(&redis.Options{Addr: addr, DB: 5})
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		t.Skipf("skipping: Redis unreachable at %s: %v", addr, err)
	}
	t.Cleanup(func() { rdb.Close() })
	return rdb
}

// failNTimesThenSucceed is a deterministic merchant stub, separate from
// MerchantEndpoint's probabilistic one, so this test's attempt count is
// exact rather than statistical.
func failNTimesThenSucceed(n int) http.HandlerFunc {
	var mu sync.Mutex
	seen := 0
	return func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen++
		fail := seen <= n
		mu.Unlock()
		if fail {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}
}

func newTestDispatcher(t *testing.T, targetURL string, clock Clock, runID string) *Dispatcher {
	return &Dispatcher{
		Store:       testStore(t),
		Redis:       testRedis(t),
		HTTPClient:  &http.Client{Timeout: 2 * time.Second},
		Secret:      []byte("dispatcher-test-secret"),
		TargetURL:   targetURL,
		Clock:       clock,
		ZKey:        runID + ":schedule",
		AttemptsKey: runID + ":attempts",
	}
}

func TestDispatcherDeliversAfterTransientFailuresWithBackoff(t *testing.T) {
	srv := httptest.NewServer(failNTimesThenSucceed(3))
	defer srv.Close()

	clock := NewLogicalClock(time.Unix(1_800_000_000, 0))
	d := newTestDispatcher(t, srv.URL, clock, "disp_retry_test")
	ctx := context.Background()
	defer d.Redis.Del(ctx, d.ZKey, d.AttemptsKey)

	eventID := "evt_retry_test"
	if err := d.Store.InsertEvent(eventID, `{"x":1}`, clock.Now()); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 4; i++ { // 3 failures, then the 4th attempt succeeds
		if err := d.Attempt(ctx, eventID, `{"x":1}`); err != nil {
			t.Fatal(err)
		}
		clock.SetNow(clock.Now().Add(10 * time.Minute)) // past any real backoff delay
	}

	history, err := d.Store.AttemptHistory(eventID)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 4 {
		t.Fatalf("got %d attempts, want 4", len(history))
	}
	for i, a := range history[:3] {
		if a.Succeeded {
			t.Fatalf("attempt %d: succeeded, want failed", i+1)
		}
	}
	if !history[3].Succeeded {
		t.Fatalf("attempt 4: failed, want succeeded")
	}

	delivered, err := d.Store.DeliveredCount()
	if err != nil {
		t.Fatal(err)
	}
	if delivered != 1 {
		t.Fatalf("DeliveredCount() = %d, want 1", delivered)
	}
}

func TestDispatcherMovesAnAlwaysFailingEventToTheDeadLetterQueue(t *testing.T) {
	srv := httptest.NewServer(failNTimesThenSucceed(1_000_000)) // never succeeds within this test
	defer srv.Close()

	clock := NewLogicalClock(time.Unix(1_800_000_000, 0))
	d := newTestDispatcher(t, srv.URL, clock, "disp_dlq_test")
	ctx := context.Background()
	defer d.Redis.Del(ctx, d.ZKey, d.AttemptsKey)

	eventID := "evt_dlq_test"
	if err := d.Store.InsertEvent(eventID, `{"x":1}`, clock.Now()); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < MaxAttempts; i++ {
		if err := d.Attempt(ctx, eventID, `{"x":1}`); err != nil {
			t.Fatal(err)
		}
		clock.SetNow(clock.Now().Add(1 * time.Hour))
	}

	deadLettered, err := d.Store.DeadLetterCount()
	if err != nil {
		t.Fatal(err)
	}
	if deadLettered != 1 {
		t.Fatalf("DeadLetterCount() = %d, want 1", deadLettered)
	}
	delivered, err := d.Store.DeliveredCount()
	if err != nil {
		t.Fatal(err)
	}
	if delivered != 0 {
		t.Fatalf("DeliveredCount() = %d, want 0: this event never succeeded", delivered)
	}

	history, err := d.Store.AttemptHistory(eventID)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != MaxAttempts {
		t.Fatalf("got %d attempts, want %d (MaxAttempts)", len(history), MaxAttempts)
	}
}

func TestDispatcherEnqueueAndDueEventsRoundTrip(t *testing.T) {
	clock := NewLogicalClock(time.Unix(1_800_000_000, 0))
	d := newTestDispatcher(t, "http://unused.invalid", clock, "disp_schedule_test")
	ctx := context.Background()
	defer d.Redis.Del(ctx, d.ZKey, d.AttemptsKey)

	for i := 0; i < 5; i++ {
		if err := d.Enqueue(ctx, fmt.Sprintf("evt_%d", i)); err != nil {
			t.Fatal(err)
		}
	}

	due, err := d.DueEvents(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(due) != 5 {
		t.Fatalf("got %d due events, want 5", len(due))
	}

	// Popped events are removed from the schedule; a second call finds
	// nothing due at the same logical time.
	due2, err := d.DueEvents(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(due2) != 0 {
		t.Fatalf("got %d due events on the second call, want 0", len(due2))
	}
}
