package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/redis/go-redis/v9"
)

// Dispatcher drives delivery for one run: a Redis sorted set (ZKey) holds
// every pending event keyed by its next-attempt time (logical or real
// milliseconds since epoch), and Postgres (Store) is the durable record of
// every attempt, every delivery, and every dead letter. The two services
// divide responsibility the way a production system actually would: Redis
// is the fast, ephemeral schedule; Postgres is the system of record that
// still has the answer after Redis is flushed.
type Dispatcher struct {
	Store       *Store
	Redis       *redis.Client
	HTTPClient  *http.Client
	Secret      []byte
	TargetURL   string
	Clock       Clock
	ZKey        string
	AttemptsKey string
}

// Enqueue schedules eventID for immediate first delivery.
func (d *Dispatcher) Enqueue(ctx context.Context, eventID string) error {
	return d.Redis.ZAdd(ctx, d.ZKey, redis.Z{Score: float64(d.Clock.Now().UnixMilli()), Member: eventID}).Err()
}

// EnqueueBatch schedules many events for immediate first delivery in one
// round trip, for benchmarks that need to seed hundreds of thousands of
// entries without paying per-call Redis latency for each one.
func (d *Dispatcher) EnqueueBatch(ctx context.Context, eventIDs []string) error {
	if len(eventIDs) == 0 {
		return nil
	}
	score := float64(d.Clock.Now().UnixMilli())
	members := make([]redis.Z, len(eventIDs))
	for i, id := range eventIDs {
		members[i] = redis.Z{Score: score, Member: id}
	}
	return d.Redis.ZAdd(ctx, d.ZKey, members...).Err()
}

// DueEvents atomically pops up to limit members whose score (ready-at) is
// at or before the clock's current time.
func (d *Dispatcher) DueEvents(ctx context.Context, limit int64) ([]string, error) {
	now := strconv.FormatInt(d.Clock.Now().UnixMilli(), 10)
	members, err := d.Redis.ZRangeByScore(ctx, d.ZKey, &redis.ZRangeBy{Min: "-inf", Max: now, Offset: 0, Count: limit}).Result()
	if err != nil || len(members) == 0 {
		return nil, err
	}
	pipe := d.Redis.Pipeline()
	for _, m := range members {
		pipe.ZRem(ctx, d.ZKey, m)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, err
	}
	return members, nil
}

// NextReadyAt returns the earliest score still pending in the schedule, or
// ok=false if the schedule is empty. Used by the benchmark to jump the
// logical clock forward when nothing is due yet.
func (d *Dispatcher) NextReadyAt(ctx context.Context) (int64, bool, error) {
	res, err := d.Redis.ZRangeWithScores(ctx, d.ZKey, 0, 0).Result()
	if err != nil || len(res) == 0 {
		return 0, false, err
	}
	return int64(res[0].Score), true, nil
}

func (d *Dispatcher) PendingCount(ctx context.Context) (int64, error) {
	return d.Redis.ZCard(ctx, d.ZKey).Result()
}

// Attempt performs exactly one real HTTP delivery attempt for eventID and
// drives it to success, a rescheduled retry, or the dead-letter queue.
func (d *Dispatcher) Attempt(ctx context.Context, eventID, payload string) error {
	attemptNumber, err := d.Redis.HIncrBy(ctx, d.AttemptsKey, eventID, 1).Result()
	if err != nil {
		return err
	}

	body, _ := json.Marshal(deliveryBody{ID: eventID, Payload: payload})
	now := d.Clock.Now()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.TargetURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Webhook-Signature", Sign(d.Secret, body, now))

	resp, doErr := d.HTTPClient.Do(req)
	succeeded := false
	errorReason := ""
	if doErr != nil {
		errorReason = doErr.Error()
	} else {
		succeeded = resp.StatusCode >= 200 && resp.StatusCode < 300
		if !succeeded {
			errorReason = fmt.Sprintf("status %d", resp.StatusCode)
		}
		resp.Body.Close()
	}

	if err := d.Store.RecordAttempt(eventID, int(attemptNumber), succeeded, errorReason, now); err != nil {
		return err
	}

	if succeeded {
		d.Redis.HDel(ctx, d.AttemptsKey, eventID)
		return d.Store.MarkDelivered(eventID, int(attemptNumber), now)
	}

	if int(attemptNumber) >= MaxAttempts {
		d.Redis.HDel(ctx, d.AttemptsKey, eventID)
		return d.Store.MoveToDeadLetter(eventID, int(attemptNumber), now)
	}

	nextReady := now.Add(NextDelay(int(attemptNumber)))
	return d.Redis.ZAdd(ctx, d.ZKey, redis.Z{Score: float64(nextReady.UnixMilli()), Member: eventID}).Err()
}
