package agent

import (
	"encoding/json"
	"testing"
	"time"
)

func TestMetricsJSONPreservesUnavailableAndZeroReadings(t *testing.T) {
	zero := 0.0
	metrics := Metrics{
		CPUUsagePercent: &zero,
		Memory:          nil,
		Disks:           []DiskUsage{},
		Hostname:        "serialization-test",
		OS:              "linux",
		Timestamp:       time.Now().UTC(),
	}
	payload, err := json.Marshal(metrics)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &fields); err != nil {
		t.Fatal(err)
	}
	if string(fields["cpu_usage_percent"]) != "0" {
		t.Fatalf("CPU JSON = %s, want real zero preserved", fields["cpu_usage_percent"])
	}
	if _, exists := fields["memory"]; exists {
		t.Fatalf("unavailable memory must be omitted, JSON = %s", payload)
	}
	var roundTrip Metrics
	if err := json.Unmarshal(payload, &roundTrip); err != nil {
		t.Fatal(err)
	}
	if roundTrip.CPUUsagePercent == nil || *roundTrip.CPUUsagePercent != 0 || roundTrip.Memory != nil {
		t.Fatalf("round-trip readings = CPU %v, memory %+v; want zero CPU and unavailable memory", roundTrip.CPUUsagePercent, roundTrip.Memory)
	}
}

func TestMetricsJSONSupportsOlderCompleteSnapshotShape(t *testing.T) {
	payload := []byte(`{"cpu_usage_percent":12.5,"memory":{"total_bytes":100,"used_bytes":25,"used_percent":25,"available_bytes":75},"disks":[],"hostname":"legacy-agent","os":"windows","uptime_seconds":10,"timestamp":"2026-12-19T00:00:00Z"}`)
	var metrics Metrics
	if err := json.Unmarshal(payload, &metrics); err != nil {
		t.Fatal(err)
	}
	if metrics.CPUUsagePercent == nil || *metrics.CPUUsagePercent != 12.5 || metrics.Memory == nil || metrics.Memory.UsedPercent != 25 {
		t.Fatalf("legacy payload readings = CPU %v memory %+v", metrics.CPUUsagePercent, metrics.Memory)
	}
}
