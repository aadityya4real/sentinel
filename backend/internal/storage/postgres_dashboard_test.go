package storage

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/aadityya4real/sentinel/backend/internal/agent"
	"github.com/aadityya4real/sentinel/backend/internal/dashboard"
	"github.com/aadityya4real/sentinel/backend/internal/database"
	"github.com/jackc/pgx/v5/pgtype"
)

func storagePointer[T any](value T) *T { return &value }

func TestHistoricalNullableSystemMetricsRemainUnavailable(t *testing.T) {
	var metrics agent.Metrics
	if err := assignOptionalSystemMetrics(&metrics, pgtype.Float8{}, pgtype.Int8{}, pgtype.Int8{}, pgtype.Int8{}, pgtype.Float8{}); err != nil {
		t.Fatal(err)
	}
	if metrics.CPUUsagePercent != nil || metrics.Memory != nil {
		t.Fatalf("NULL history became a value: CPU=%v memory=%+v", metrics.CPUUsagePercent, metrics.Memory)
	}
}

func TestHistoricalNullableSystemMetricsRestorePresentValues(t *testing.T) {
	var metrics agent.Metrics
	cpu := pgtype.Float8{Float64: 0, Valid: true}
	total := pgtype.Int8{Int64: 100, Valid: true}
	used := pgtype.Int8{Int64: 25, Valid: true}
	available := pgtype.Int8{Int64: 75, Valid: true}
	percent := pgtype.Float8{Float64: 25, Valid: true}
	if err := assignOptionalSystemMetrics(&metrics, cpu, total, used, available, percent); err != nil {
		t.Fatal(err)
	}
	if metrics.CPUUsagePercent == nil || *metrics.CPUUsagePercent != 0 || metrics.Memory == nil || metrics.Memory.UsedPercent != 25 {
		t.Fatalf("historical values = CPU %v memory %+v; want zero CPU preserved and memory restored", metrics.CPUUsagePercent, metrics.Memory)
	}
}

func TestHistoricalPartiallyPopulatedMemoryColumnsAreRejected(t *testing.T) {
	var metrics agent.Metrics
	err := assignOptionalSystemMetrics(&metrics, pgtype.Float8{}, pgtype.Int8{Int64: 100, Valid: true}, pgtype.Int8{}, pgtype.Int8{}, pgtype.Float8{})
	if err == nil {
		t.Fatal("partially populated memory section was accepted")
	}
}

func TestPostgreSQLDashboardExcludesConfiguredFixturesButKeepsStaleHostsAndHistory(t *testing.T) {
	connectionString := os.Getenv("SENTINEL_TEST_DATABASE_URL")
	if connectionString == "" {
		t.Skip("SENTINEL_TEST_DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, err := database.New(ctx, connectionString)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.ApplyMigrations(ctx); err != nil {
		t.Fatal(err)
	}

	nonce := time.Now().UnixNano()
	fixture := fmt.Sprintf("redis-monitor-test-%d", nonce)
	activeHost := fmt.Sprintf("dashboard-active-%d", nonce)
	staleHost := fmt.Sprintf("dashboard-stale-%d", nonce)
	hostnames := []string{fixture, activeHost, staleHost}
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cleanupCancel()
		for _, hostname := range hostnames {
			_, _ = db.Pool.Exec(cleanupCtx, "DELETE FROM infrastructure_events WHERE subject_id=$1", hostname)
			_, _ = db.Pool.Exec(cleanupCtx, "DELETE FROM infrastructure_metrics WHERE hostname=$1", hostname)
		}
	}()

	now := time.Now().UTC().Truncate(time.Microsecond)
	store, err := NewPostgreSQLIngestionStore(db.Pool)
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range []struct {
		hostname string
		time     time.Time
		deviceID string
	}{
		{hostname: fixture, time: now, deviceID: "nvidia:fixture-gpu-0"},
		{hostname: activeHost, time: now, deviceID: "nvidia:active-gpu-0"},
		{hostname: staleHost, time: now.Add(-time.Minute), deviceID: "nvidia:stale-gpu-0"},
	} {
		metrics := agent.Metrics{
			CPUUsagePercent: storagePointer(25.0),
			Memory:          &agent.MemoryUsage{TotalBytes: 2048, UsedBytes: 512, AvailableBytes: 1536, UsedPercent: 25},
			Disks:           []agent.DiskUsage{{Path: "/", Filesystem: "ext4", TotalBytes: 4096, UsedBytes: 1024, UsedPercent: 25}},
			GPUs:            []agent.GPUUsage{{Index: 0, DeviceID: sample.deviceID, Name: "Test GPU", Vendor: "nvidia", Model: "Test GPU"}},
			Hostname:        sample.hostname,
			OS:              "test",
			Timestamp:       sample.time,
		}
		if err := store.StoreMetricAndEvent(ctx, metrics, metricEvent(metrics)); err != nil {
			t.Fatalf("store host %q: %v", sample.hostname, err)
		}
	}

	allHosts, err := NewPostgreSQLDashboardRepository(db.Pool)
	if err != nil {
		t.Fatal(err)
	}
	filteredHosts, err := NewPostgreSQLDashboardRepository(db.Pool, fmt.Sprintf(" %s ", fixture), strings.ToUpper(fixture))
	if err != nil {
		t.Fatal(err)
	}
	allOverview, err := allHosts.Overview(ctx, now.Add(-30*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	filteredOverview, err := filteredHosts.Overview(ctx, now.Add(-30*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if allOverview.TotalHosts-filteredOverview.TotalHosts != 1 || allOverview.ActiveHosts-filteredOverview.ActiveHosts != 1 {
		t.Fatalf("overview totals before/after fixture exclusion = (%d,%d)/(%d,%d), want one active fixture removed", allOverview.TotalHosts, allOverview.ActiveHosts, filteredOverview.TotalHosts, filteredOverview.ActiveHosts)
	}

	page, err := dashboard.NewService(filteredHosts)
	if err != nil {
		t.Fatal(err)
	}
	filteredPage, err := page.GetHosts(ctx, 1000)
	if err != nil {
		t.Fatal(err)
	}
	statuses := make(map[string]string, len(filteredPage.Hosts))
	for _, host := range filteredPage.Hosts {
		statuses[host.Metrics.Hostname] = host.Status
	}
	if _, exists := statuses[fixture]; exists {
		t.Fatalf("configured fixture %q appeared in latest hosts", fixture)
	}
	if statuses[activeHost] != "active" || statuses[staleHost] != "stale" {
		t.Fatalf("real hosts statuses = %v, want active and stale hosts retained", statuses)
	}

	from, to := now.Add(-2*time.Minute), now.Add(time.Second)
	fixtureHistory, err := filteredHosts.History(ctx, fixture, from, to, 10)
	if err != nil {
		t.Fatal(err)
	}
	activeHistory, err := filteredHosts.History(ctx, activeHost, from, to, 10)
	if err != nil {
		t.Fatal(err)
	}
	staleHistory, err := filteredHosts.History(ctx, staleHost, from, to, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(fixtureHistory) != 1 || len(fixtureHistory[0].GPUs) != 1 {
		t.Fatalf("excluded fixture history = %+v, want historical GPU data still readable", fixtureHistory)
	}
	if len(activeHistory) != 1 || activeHistory[0].GPUs[0].Index != 0 || activeHistory[0].GPUs[0].DeviceID != "nvidia:active-gpu-0" {
		t.Fatalf("active host GPU history = %+v, want its own GPU 0", activeHistory)
	}
	if len(staleHistory) != 1 || staleHistory[0].GPUs[0].Index != 0 || staleHistory[0].GPUs[0].DeviceID != "nvidia:stale-gpu-0" {
		t.Fatalf("stale host GPU history = %+v, want its own GPU 0", staleHistory)
	}
}
