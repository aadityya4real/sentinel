package storage

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/aadityya4real/sentinel/backend/internal/database"
	"github.com/aadityya4real/sentinel/backend/internal/eventstore"
)

func TestPostgreSQLEventAppendRejectsConflictingDuplicateKey(t *testing.T) {
	connectionString := os.Getenv("SENTINEL_TEST_DATABASE_URL")
	if connectionString == "" {
		t.Skip("SENTINEL_TEST_DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := database.New(ctx, connectionString)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.ApplyMigrations(ctx); err != nil {
		t.Fatal(err)
	}

	key := fmt.Sprintf("event-store-idempotency-%d", time.Now().UnixNano())
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cleanupCancel()
		_, _ = db.Pool.Exec(cleanupCtx, "DELETE FROM infrastructure_events WHERE event_key=$1", key)
	}()
	store, err := NewPostgreSQLEventStore(db.Pool)
	if err != nil {
		t.Fatal(err)
	}
	base := eventstore.NewEvent{Key: key, Type: "test.event", SubjectType: "host", SubjectID: "fixture", OccurredAt: time.Now().UTC().Truncate(time.Microsecond), Payload: []byte(`{"value":1}`)}
	first, err := store.Append(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	retry := base
	retry.Payload = []byte(`{ "value" : 1 }`)
	second, err := store.Append(ctx, retry)
	if err != nil || second.ID != first.ID {
		t.Fatalf("identical retry returned (%d, %v), original ID %d", second.ID, err, first.ID)
	}
	conflict := base
	conflict.Payload = []byte(`{"value":2}`)
	if _, err := store.Append(ctx, conflict); err == nil {
		t.Fatal("conflicting event data was accepted for an existing immutable key")
	}
}

func TestEventListQueriesUseExplicitStableOrderAndCursor(t *testing.T) {
	stamp := time.Date(2026, 10, 4, 14, 30, 0, 0, time.UTC)
	filter := eventstore.Filter{Limit: 3, BeforeAt: stamp, BeforeID: 17}
	query, args := buildEventListQuery(filter, "DESC")
	if !strings.Contains(query, "(occurred_at, id) < ($1, $2)") || !strings.Contains(query, "ORDER BY occurred_at DESC, id DESC") {
		t.Fatalf("query = %s, missing exclusive stable descending cursor", query)
	}
	if len(args) != 3 || args[0] != stamp || args[1] != int64(17) || args[2] != 3 {
		t.Fatalf("args = %#v, want timestamp, id, limit", args)
	}
	chronological, _ := buildEventListQuery(eventstore.Filter{Limit: 2}, "ASC")
	if !strings.Contains(chronological, "ORDER BY occurred_at ASC, id ASC") {
		t.Fatalf("chronological query = %s", chronological)
	}
}

func TestLatestEventQueryHonorsInclusivePointInTime(t *testing.T) {
	at := time.Date(2026, 10, 4, 14, 30, 0, 0, time.UTC)
	query, args := buildLatestEventQuery(eventstore.Filter{Type: "metric", SubjectID: "node-1", To: at})
	if !strings.Contains(query, "occurred_at <= $3") || !strings.Contains(query, "ORDER BY occurred_at DESC, id DESC") {
		t.Fatalf("query = %s, expected inclusive point-in-time latest ordering", query)
	}
	if len(args) != 3 || args[2] != at {
		t.Fatalf("args = %#v, expected requested time bound", args)
	}
}
