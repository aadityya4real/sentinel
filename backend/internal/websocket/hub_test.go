package websocket

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/aadityya4real/sentinel/backend/internal/agent"
)

func TestMetricsUpdateOmitsUnavailableCPUAndMemory(t *testing.T) {
	payload, err := marshalMetricsUpdate(agent.Metrics{
		Hostname: "partial-host", OS: "linux", Timestamp: time.Now().UTC(),
		Disks: []agent.DiskUsage{},
	})
	if err != nil {
		t.Fatal(err)
	}
	var message struct {
		Type    string          `json:"type"`
		Payload json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(payload, &message); err != nil {
		t.Fatal(err)
	}
	if message.Type != "metrics" {
		t.Fatalf("message type = %q, want metrics", message.Type)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(message.Payload, &fields); err != nil {
		t.Fatal(err)
	}
	if _, exists := fields["cpu_usage_percent"]; exists {
		t.Fatalf("missing CPU was serialized, payload = %s", message.Payload)
	}
	if _, exists := fields["memory"]; exists {
		t.Fatalf("missing memory was serialized, payload = %s", message.Payload)
	}
}
