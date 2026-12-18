package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/aadityya4real/sentinel/backend/internal/agent"
	"github.com/aadityya4real/sentinel/backend/internal/database"
	"github.com/aadityya4real/sentinel/backend/internal/eventstore"
)

func TestPostgreSQLIngestionRejectsConflictingDuplicateWithoutDivergence(t *testing.T) {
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

	store, err := NewPostgreSQLIngestionStore(db.Pool)
	if err != nil {
		t.Fatal(err)
	}
	hostname := fmt.Sprintf("phase8-idempotency-%d", time.Now().UnixNano())
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cleanupCancel()
		_, _ = db.Pool.Exec(cleanupCtx, "DELETE FROM infrastructure_events WHERE subject_id=$1", hostname)
		_, _ = db.Pool.Exec(cleanupCtx, "DELETE FROM infrastructure_metrics WHERE hostname=$1", hostname)
	}()

	first := agent.Metrics{
		CPUUsagePercent: storagePointer(20.0),
		Memory:          &agent.MemoryUsage{TotalBytes: 1024, UsedBytes: 512, AvailableBytes: 512, UsedPercent: 50},
		Disks:           []agent.DiskUsage{{Path: "/", Filesystem: "testfs", TotalBytes: 1000, UsedBytes: 500, UsedPercent: 50}},
		Hostname:        hostname,
		OS:              "test-os",
		Timestamp:       time.Now().UTC().Truncate(time.Microsecond),
		GPUs: []agent.GPUUsage{
			{Index: 0, DeviceID: "nvidia:GPU-test-0", Name: "Test GPU 0", Vendor: "nvidia", Model: "Test GPU 0"},
			{Index: 1, DeviceID: "nvidia:GPU-test-1", Name: "Test GPU 1", Vendor: "nvidia", Model: "Test GPU 1"},
		},
	}
	if err := store.StoreMetricAndEvent(ctx, first, metricEvent(first)); err != nil {
		t.Fatalf("first ingestion: %v", err)
	}
	if err := store.StoreMetricAndEvent(ctx, first, metricEvent(first)); err != nil {
		t.Fatalf("identical retry: %v", err)
	}

	conflict := first
	conflict.CPUUsagePercent = storagePointer(90.0)
	if err := store.StoreMetricAndEvent(ctx, conflict, metricEvent(conflict)); err == nil {
		t.Fatal("conflicting duplicate was accepted")
	}

	var metricCount, eventCount int
	var cpu float64
	var eventCPU float64
	if err := db.Pool.QueryRow(ctx, "SELECT count(*), max(cpu_usage_percent) FROM infrastructure_metrics WHERE hostname=$1", hostname).Scan(&metricCount, &cpu); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(ctx, `SELECT count(*), max((payload->>'cpu_usage_percent')::double precision)
		FROM infrastructure_events WHERE subject_id=$1 AND event_type='infrastructure.metrics.collected'`, hostname).Scan(&eventCount, &eventCPU); err != nil {
		t.Fatal(err)
	}
	var gpuCount int
	if err := db.Pool.QueryRow(ctx, `SELECT jsonb_array_length(gpus) FROM infrastructure_metrics WHERE hostname=$1`, hostname).Scan(&gpuCount); err != nil {
		t.Fatal(err)
	}
	var eventGPU string
	if err := db.Pool.QueryRow(ctx, `SELECT payload->'gpus'->0->>'device_id' FROM infrastructure_events WHERE subject_id=$1 AND event_type='infrastructure.metrics.collected'`, hostname).Scan(&eventGPU); err != nil {
		t.Fatal(err)
	}
	if metricCount != 1 || eventCount != 1 || first.CPUUsagePercent == nil || cpu != *first.CPUUsagePercent || eventCPU != *first.CPUUsagePercent || gpuCount != 2 || eventGPU != "nvidia:GPU-test-0" {
		t.Fatalf("stored metric/event diverged: rows=(%d,%d), cpu=(%v,%v), GPU count=%d device=%q", metricCount, eventCount, cpu, eventCPU, gpuCount, eventGPU)
	}
	dashboard, err := NewPostgreSQLDashboardRepository(db.Pool)
	if err != nil {
		t.Fatal(err)
	}
	history, err := dashboard.History(ctx, hostname, first.Timestamp.Add(-time.Second), first.Timestamp.Add(time.Second), 10)
	if err != nil {
		t.Fatalf("read GPU metric history: %v", err)
	}
	if len(history) != 1 || len(history[0].GPUs) != 2 || history[0].GPUs[0].DeviceID != "nvidia:GPU-test-0" || history[0].GPUs[1].DeviceID != "nvidia:GPU-test-1" {
		t.Fatalf("historical GPU metrics = %+v, want both GPU-test devices in history", history)
	}
}

func metricEvent(metrics agent.Metrics) eventstore.NewEvent {
	payload, _ := json.Marshal(metrics)
	return eventstore.NewEvent{
		Key:         "metrics:" + metrics.Hostname + ":" + metrics.Timestamp.UTC().Format(time.RFC3339Nano),
		Type:        "infrastructure.metrics.collected",
		SubjectType: "host",
		SubjectID:   metrics.Hostname,
		OccurredAt:  metrics.Timestamp.UTC(),
		Payload:     payload,
	}
}
