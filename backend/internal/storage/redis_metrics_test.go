package storage

import (
	"testing"
	"time"

	"github.com/aadityya4real/sentinel/backend/internal/agent"
)

func TestRedisMetricSerializationPreservesUnavailableReadings(t *testing.T) {
	metrics := agent.Metrics{
		Hostname: "redis-partial-host", OS: "linux", Timestamp: time.Now().UTC(),
		Disks: []agent.DiskUsage{},
	}
	payload, err := marshalCachedMetrics(metrics)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := unmarshalCachedMetrics(payload)
	if err != nil {
		t.Fatal(err)
	}
	if restored.CPUUsagePercent != nil || restored.Memory != nil {
		t.Fatalf("cached missing readings became values: CPU=%v memory=%+v", restored.CPUUsagePercent, restored.Memory)
	}
}
