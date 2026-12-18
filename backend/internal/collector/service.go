// Package collector validates and stores infrastructure metric events.
package collector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/aadityya4real/sentinel/backend/internal/agent"
	"github.com/aadityya4real/sentinel/backend/internal/eventstore"
)

const maxInt64 = uint64(^uint64(0) >> 1)
const maxGPUsPerHost = 64

// ErrCacheMiss is returned when a requested entry does not exist in the cache.
var ErrCacheMiss = errors.New("cache miss")

// LatestMetricsCache stores and retrieves the most recent metric event for each host.
type LatestMetricsCache interface {
	Store(ctx context.Context, metrics agent.Metrics) error
	Get(ctx context.Context, hostname string) (agent.Metrics, error)
}

// IngestionStore atomically persists a metric and its corresponding event.
type IngestionStore interface {
	StoreMetricAndEvent(ctx context.Context, metrics agent.Metrics, event eventstore.NewEvent) error
}

// MetricBroadcaster fans out freshly collected metrics to live subscribers.
type MetricBroadcaster interface {
	Publish(ctx context.Context, metrics agent.Metrics) error
}

// Recorder records validated infrastructure metric events.
type Recorder interface {
	Record(ctx context.Context, metrics agent.Metrics) error
}

// AlertHook is notified asynchronously when metrics are collected.
type AlertHook interface {
	OnMetrics(ctx context.Context, metrics agent.Metrics)
}

// Service coordinates validation and storage of metrics received from agents.
type Service struct {
	store     IngestionStore
	cache     LatestMetricsCache
	broadcast MetricBroadcaster
	alertHook AlertHook
}

// WithAlertHook configures an AlertHook on the Service.
func WithAlertHook(hook AlertHook) func(*Service) {
	return func(s *Service) {
		s.alertHook = hook
	}
}

// NewService creates a metric collection service from the supplied storage dependencies.
func NewService(store IngestionStore, cache LatestMetricsCache, broadcast MetricBroadcaster, opts ...func(*Service)) (*Service, error) {
	if store == nil {
		return nil, errors.New("PostgreSQL ingestion store is required")
	}
	if cache == nil {
		return nil, errors.New("latest metrics cache is required")
	}
	if broadcast == nil {
		return nil, errors.New("metric broadcaster is required")
	}
	s := &Service{store: store, cache: cache, broadcast: broadcast}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s, nil
}

// Record validates and atomically persists a metric and event, then refreshes best-effort projections.
func (s *Service) Record(ctx context.Context, metrics agent.Metrics) error {
	if err := Validate(metrics); err != nil {
		return err
	}
	if metrics.Disks == nil {
		metrics.Disks = make([]agent.DiskUsage, 0)
	}
	event, err := newMetricsCollectedEvent(metrics)
	if err != nil {
		return fmt.Errorf("create metric event: %w", err)
	}
	if err := s.store.StoreMetricAndEvent(ctx, metrics, event); err != nil {
		return fmt.Errorf("store metric and event transaction: %w", err)
	}
	// PostgreSQL is the source of truth. Cache and WebSocket failures are
	// best-effort projection failures and must not make a durable write look lost.
	_ = s.cache.Store(ctx, metrics)
	// Broadcasting is best-effort. Durable storage and the latest-state cache
	// are independent of client notification, so notification failure does not
	// turn an accepted metric into an HTTP error.
	_ = s.broadcast.Publish(ctx, metrics)
	if s.alertHook != nil {
		go s.alertHook.OnMetrics(ctx, metrics)
	}
	return nil
}

func newMetricsCollectedEvent(metrics agent.Metrics) (eventstore.NewEvent, error) {
	payload, err := json.Marshal(metrics)
	if err != nil {
		return eventstore.NewEvent{}, fmt.Errorf("marshal metric event payload: %w", err)
	}

	return eventstore.NewEvent{
		Key:         "metrics:" + metrics.Hostname + ":" + metrics.Timestamp.UTC().Format(time.RFC3339Nano),
		Type:        "infrastructure.metrics.collected",
		SubjectType: "host",
		SubjectID:   metrics.Hostname,
		OccurredAt:  metrics.Timestamp.UTC(),
		Payload:     payload,
	}, nil
}

// ValidationError identifies an invalid field in a submitted metrics payload.
type ValidationError struct {
	Field   string
	Message string
}

// Error returns a client-safe validation error message.
func (e *ValidationError) Error() string {
	return e.Field + " " + e.Message
}

// Validate verifies that a metrics payload can be safely persisted and represented by Sentinel.
func Validate(metrics agent.Metrics) error {
	if value := strings.TrimSpace(metrics.Hostname); value == "" || len(value) > 255 {
		return &ValidationError{Field: "hostname", Message: "must be between 1 and 255 characters"}
	}
	if value := strings.TrimSpace(metrics.OS); value == "" || len(value) > 255 {
		return &ValidationError{Field: "os", Message: "must be between 1 and 255 characters"}
	}
	if metrics.Timestamp.IsZero() {
		return &ValidationError{Field: "timestamp", Message: "is required"}
	}
	if metrics.Timestamp.After(time.Now().Add(5 * time.Minute)) {
		return &ValidationError{Field: "timestamp", Message: "must not be more than five minutes in the future"}
	}
	if metrics.CPUUsagePercent != nil {
		if err := validatePercent("cpu_usage_percent", *metrics.CPUUsagePercent); err != nil {
			return err
		}
	}
	if metrics.UptimeSeconds > maxInt64 {
		return &ValidationError{Field: "uptime_seconds", Message: "exceeds supported range"}
	}
	if metrics.Memory != nil {
		if err := validateMemory(*metrics.Memory); err != nil {
			return err
		}
	}
	if metrics.CPUUsagePercent == nil && metrics.Memory == nil && len(metrics.Disks) == 0 && len(metrics.GPUs) == 0 {
		return &ValidationError{Field: "metrics", Message: "must contain at least one resource reading"}
	}
	if len(metrics.GPUs) > maxGPUsPerHost {
		return &ValidationError{Field: "gpus", Message: "exceeds the supported device count"}
	}
	gpuIDs := make(map[string]struct{}, len(metrics.GPUs))
	gpuIndexes := make(map[int]struct{}, len(metrics.GPUs))
	for index, gpu := range metrics.GPUs {
		field := fmt.Sprintf("gpus[%d]", index)
		if gpu.Index < 0 {
			return &ValidationError{Field: field + ".index", Message: "must be non-negative"}
		}
		if _, exists := gpuIndexes[gpu.Index]; exists {
			return &ValidationError{Field: field + ".index", Message: "must be unique"}
		}
		gpuIndexes[gpu.Index] = struct{}{}
		if strings.TrimSpace(gpu.DeviceID) == "" || len(gpu.DeviceID) > 255 {
			return &ValidationError{Field: field + ".device_id", Message: "must be between 1 and 255 characters"}
		}
		if _, exists := gpuIDs[gpu.DeviceID]; exists {
			return &ValidationError{Field: field + ".device_id", Message: "must be unique"}
		}
		gpuIDs[gpu.DeviceID] = struct{}{}
		for name, value := range map[string]string{"name": gpu.Name, "vendor": gpu.Vendor, "model": gpu.Model} {
			if strings.TrimSpace(value) == "" || len(value) > 255 {
				return &ValidationError{Field: field + "." + name, Message: "must be between 1 and 255 characters"}
			}
		}
		if gpu.DeviceType != "" && gpu.DeviceType != "integrated" && gpu.DeviceType != "discrete" && gpu.DeviceType != "unknown" {
			return &ValidationError{Field: field + ".device_type", Message: "must be integrated, discrete, or unknown"}
		}
		if gpu.MemoryType != "" && gpu.MemoryType != "shared" && gpu.MemoryType != "dedicated" {
			return &ValidationError{Field: field + ".memory_type", Message: "must be shared or dedicated"}
		}
		if gpu.UtilizationPercent != nil {
			if err := validatePercent(field+".utilization_percent", *gpu.UtilizationPercent); err != nil {
				return err
			}
		}
		if gpu.MemoryUsedBytes != nil && *gpu.MemoryUsedBytes > maxInt64 || gpu.MemoryTotalBytes != nil && *gpu.MemoryTotalBytes > maxInt64 {
			return &ValidationError{Field: field + ".memory", Message: "exceeds the supported range"}
		}
		if gpu.MemoryUsedBytes != nil && gpu.MemoryTotalBytes != nil && *gpu.MemoryUsedBytes > *gpu.MemoryTotalBytes {
			return &ValidationError{Field: field + ".memory_used_bytes", Message: "must not exceed memory_total_bytes"}
		}
		if gpu.TemperatureCelsius != nil {
			if err := validateRange(field+".temperature_celsius", *gpu.TemperatureCelsius, -100, 300); err != nil {
				return err
			}
		}
		if gpu.PowerWatts != nil {
			if err := validateRange(field+".power_watts", *gpu.PowerWatts, 0, 1_000_000); err != nil {
				return err
			}
		}
		if gpu.FanSpeedPercent != nil {
			if err := validatePercent(field+".fan_speed_percent", *gpu.FanSpeedPercent); err != nil {
				return err
			}
		}
	}

	paths := make(map[string]struct{}, len(metrics.Disks))
	for index, usage := range metrics.Disks {
		field := fmt.Sprintf("disks[%d]", index)
		if strings.TrimSpace(usage.Path) == "" || len(usage.Path) > 1024 {
			return &ValidationError{Field: field + ".path", Message: "must be between 1 and 1024 characters"}
		}
		if _, exists := paths[usage.Path]; exists {
			return &ValidationError{Field: field + ".path", Message: "must be unique"}
		}
		paths[usage.Path] = struct{}{}
		if usage.TotalBytes == 0 || usage.TotalBytes > maxInt64 || usage.UsedBytes > usage.TotalBytes {
			return &ValidationError{Field: field + ".total_bytes", Message: "must be within the supported range"}
		}
		if err := validatePercent(field+".used_percent", usage.UsedPercent); err != nil {
			return err
		}
	}
	return nil
}

func validateMemory(memory agent.MemoryUsage) error {
	if memory.TotalBytes == 0 || memory.TotalBytes > maxInt64 || memory.UsedBytes > memory.TotalBytes || memory.AvailableBytes > memory.TotalBytes {
		return &ValidationError{Field: "memory", Message: "contains invalid byte values"}
	}
	return validatePercent("memory.used_percent", memory.UsedPercent)
}

func validatePercent(field string, value float64) error {
	return validateRange(field, value, 0, 100)
}

func validateRange(field string, value, minimum, maximum float64) error {
	if math.IsNaN(value) || math.IsInf(value, 0) || value < minimum || value > maximum {
		return &ValidationError{Field: field, Message: "is outside the supported range"}
	}
	return nil
}
