package webhook

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// Store is the Postgres system of record for events, every delivery
// attempt made against them (the data behind the replay console's "full
// attempt history"), and the two terminal states an event can reach:
// delivered, or dead-lettered after MaxAttempts failures.
type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

func (s *Store) Migrate() error {
	_, err := s.db.Exec(`
	CREATE TABLE IF NOT EXISTS webhook_events (
		id TEXT PRIMARY KEY,
		payload TEXT NOT NULL,
		created_at TIMESTAMPTZ NOT NULL
	);
	CREATE TABLE IF NOT EXISTS webhook_delivery_attempts (
		id BIGSERIAL PRIMARY KEY,
		event_id TEXT NOT NULL REFERENCES webhook_events(id),
		attempt_number INT NOT NULL,
		succeeded BOOLEAN NOT NULL,
		error_reason TEXT NOT NULL DEFAULT '',
		attempted_at TIMESTAMPTZ NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_wh_attempts_event ON webhook_delivery_attempts(event_id);
	CREATE TABLE IF NOT EXISTS webhook_delivered (
		event_id TEXT PRIMARY KEY REFERENCES webhook_events(id),
		delivered_at TIMESTAMPTZ NOT NULL,
		attempts INT NOT NULL
	);
	CREATE TABLE IF NOT EXISTS webhook_dead_letters (
		event_id TEXT PRIMARY KEY REFERENCES webhook_events(id),
		attempts INT NOT NULL,
		moved_at TIMESTAMPTZ NOT NULL
	);
	`)
	return err
}

// Truncate clears every table this store owns, for a clean benchmark run.
func (s *Store) Truncate() error {
	_, err := s.db.Exec(`TRUNCATE webhook_dead_letters, webhook_delivered, webhook_delivery_attempts, webhook_events`)
	return err
}

func (s *Store) InsertEvent(id, payload string, createdAt time.Time) error {
	_, err := s.db.Exec(`INSERT INTO webhook_events (id, payload, created_at) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`, id, payload, createdAt)
	return err
}

// InsertEventsBatch inserts many events in one multi-row statement, for
// benchmarks that need to seed hundreds of thousands of rows without
// paying a network round trip per row.
func (s *Store) InsertEventsBatch(ids, payloads []string, createdAt time.Time) error {
	if len(ids) == 0 {
		return nil
	}
	var sb strings.Builder
	sb.WriteString("INSERT INTO webhook_events (id, payload, created_at) VALUES ")
	args := make([]any, 0, len(ids)*3)
	for i := range ids {
		if i > 0 {
			sb.WriteString(",")
		}
		base := i * 3
		fmt.Fprintf(&sb, "($%d,$%d,$%d)", base+1, base+2, base+3)
		args = append(args, ids[i], payloads[i], createdAt)
	}
	sb.WriteString(" ON CONFLICT DO NOTHING")
	_, err := s.db.Exec(sb.String(), args...)
	return err
}

func (s *Store) RecordAttempt(eventID string, attemptNumber int, succeeded bool, errorReason string, attemptedAt time.Time) error {
	_, err := s.db.Exec(
		`INSERT INTO webhook_delivery_attempts (event_id, attempt_number, succeeded, error_reason, attempted_at) VALUES ($1,$2,$3,$4,$5)`,
		eventID, attemptNumber, succeeded, errorReason, attemptedAt,
	)
	return err
}

func (s *Store) MarkDelivered(eventID string, attempts int, deliveredAt time.Time) error {
	_, err := s.db.Exec(
		`INSERT INTO webhook_delivered (event_id, delivered_at, attempts) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`,
		eventID, deliveredAt, attempts,
	)
	return err
}

func (s *Store) MoveToDeadLetter(eventID string, attempts int, movedAt time.Time) error {
	_, err := s.db.Exec(
		`INSERT INTO webhook_dead_letters (event_id, attempts, moved_at) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`,
		eventID, attempts, movedAt,
	)
	return err
}

func (s *Store) DeliveredCount() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM webhook_delivered`).Scan(&n)
	return n, err
}

func (s *Store) DeadLetterCount() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM webhook_dead_letters`).Scan(&n)
	return n, err
}

func (s *Store) EventCount() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM webhook_events`).Scan(&n)
	return n, err
}

type Attempt struct {
	AttemptNumber int
	Succeeded     bool
	ErrorReason   string
	AttemptedAt   time.Time
}

// AttemptHistory returns every attempt for an event, oldest first: the
// data the replay console's resend view shows per event.
func (s *Store) AttemptHistory(eventID string) ([]Attempt, error) {
	rows, err := s.db.Query(
		`SELECT attempt_number, succeeded, error_reason, attempted_at FROM webhook_delivery_attempts WHERE event_id = $1 ORDER BY attempt_number ASC`,
		eventID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Attempt
	for rows.Next() {
		var a Attempt
		if err := rows.Scan(&a.AttemptNumber, &a.Succeeded, &a.ErrorReason, &a.AttemptedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

type EventSummary struct {
	ID       string
	Payload  string
	Status   string // "delivered", "dead_letter", or "pending"
	Attempts int
}

// ListEvents returns every event newest-first with its terminal status and
// attempt count, the data behind the console's event list.
func (s *Store) ListEvents(limit int) ([]EventSummary, error) {
	rows, err := s.db.Query(`
		SELECT e.id, e.payload,
		       CASE WHEN d.event_id IS NOT NULL THEN 'delivered'
		            WHEN dl.event_id IS NOT NULL THEN 'dead_letter'
		            ELSE 'pending' END AS status,
		       COALESCE(d.attempts, dl.attempts, (SELECT COUNT(*) FROM webhook_delivery_attempts a WHERE a.event_id = e.id), 0) AS attempts
		FROM webhook_events e
		LEFT JOIN webhook_delivered d ON d.event_id = e.id
		LEFT JOIN webhook_dead_letters dl ON dl.event_id = e.id
		ORDER BY e.created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []EventSummary
	for rows.Next() {
		var e EventSummary
		if err := rows.Scan(&e.ID, &e.Payload, &e.Status, &e.Attempts); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ResetForResend clears an event's terminal state so the dispatcher will
// treat its next enqueue as a fresh delivery attempt, the operation behind
// the console's "resend" button.
func (s *Store) ResetForResend(eventID string) error {
	_, err := s.db.Exec(`DELETE FROM webhook_delivered WHERE event_id = $1`, eventID)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`DELETE FROM webhook_dead_letters WHERE event_id = $1`, eventID)
	return err
}
