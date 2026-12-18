// Package alerts evaluates live host metrics against configured thresholds
// and produces structured Alert values that can be persisted and queried.
package alerts

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/aadityya4real/sentinel/backend/internal/agent"
)

// Severity ranks the urgency of a triggered alert.
type Severity string

const (
	SeverityInfo     Severity = "info"
	SeverityWarning  Severity = "warning"
	SeverityCritical Severity = "critical"
)

// Kind identifies which metric exceeded its threshold.
type Kind string

const (
	KindCPU    Kind = "cpu"
	KindMemory Kind = "memory"
	KindDisk   Kind = "disk"
)

// Alert represents a threshold violation detected in a metric snapshot.
type Alert struct {
	ID          int64      `json:"id"`
	Hostname    string     `json:"hostname"`
	Kind        Kind       `json:"kind"`
	Severity    Severity   `json:"severity"`
	Message     string     `json:"message"`
	MetricValue float64    `json:"metric_value"`
	Threshold   float64    `json:"threshold"`
	Path        string     `json:"path,omitempty"` // populated for disk alerts
	TriggeredAt time.Time  `json:"triggered_at"`
	ResolvedAt  *time.Time `json:"resolved_at,omitempty"`
}

// NewAlert is the input required to persist a fresh alert.
type NewAlert struct {
	Hostname    string
	Kind        Kind
	Severity    Severity
	Message     string
	MetricValue float64
	Threshold   float64
	Path        string
	TriggeredAt time.Time
}

// Thresholds defines the per-severity percent limits for CPU, memory, and disk.
type Thresholds struct {
	CPUWarning     float64
	CPUCritical    float64
	MemoryWarning  float64
	MemoryCritical float64
	DiskWarning    float64
	DiskCritical   float64
}

// DefaultThresholds returns safe production-grade defaults.
func DefaultThresholds() Thresholds {
	return Thresholds{
		CPUWarning:     75,
		CPUCritical:    90,
		MemoryWarning:  80,
		MemoryCritical: 95,
		DiskWarning:    80,
		DiskCritical:   95,
	}
}

// Validate ensures all thresholds are within the valid (0, 100] range and
// that warning thresholds are strictly below their critical counterparts.
func (t Thresholds) Validate() error {
	type check struct {
		name     string
		warning  float64
		critical float64
	}
	for _, c := range []check{
		{"cpu", t.CPUWarning, t.CPUCritical},
		{"memory", t.MemoryWarning, t.MemoryCritical},
		{"disk", t.DiskWarning, t.DiskCritical},
	} {
		if c.warning <= 0 || c.warning > 100 {
			return fmt.Errorf("%s warning threshold must be between 1 and 100", c.name)
		}
		if c.critical <= 0 || c.critical > 100 {
			return fmt.Errorf("%s critical threshold must be between 1 and 100", c.name)
		}
		if c.warning >= c.critical {
			return fmt.Errorf("%s warning threshold must be less than critical threshold", c.name)
		}
	}
	return nil
}

// Store persists and retrieves alerts.
type Store interface {
	// CreateAlert persists a new alert and returns it with its assigned ID.
	CreateAlert(ctx context.Context, alert NewAlert) (Alert, error)

	// ListAlerts returns alerts matching the given filter.
	ListAlerts(ctx context.Context, filter Filter) ([]Alert, error)

	// ResolveAlert marks an alert as resolved at the given time.
	ResolveAlert(ctx context.Context, id int64, resolvedAt time.Time) error
}

// Filter restricts which alerts are returned by ListAlerts.
type Filter struct {
	Hostname   string
	Kind       Kind
	Severity   Severity
	Unresolved bool // when true, only unresolved alerts are returned
	From       time.Time
	To         time.Time
	Limit      int
}

// Evaluator checks a metric snapshot against a set of thresholds and returns
// any alert values that need to be persisted. It does not call the store
// itself — that separation lets callers batch or deduplicate before writing.
type Evaluator struct {
	thresholds Thresholds
}

// NewEvaluator returns an Evaluator that uses the supplied thresholds.
func NewEvaluator(thresholds Thresholds) (*Evaluator, error) {
	if err := thresholds.Validate(); err != nil {
		return nil, fmt.Errorf("invalid alert thresholds: %w", err)
	}
	return &Evaluator{thresholds: thresholds}, nil
}

// Evaluate inspects a metric snapshot and returns zero or more NewAlert values
// for any resource that has crossed a warning or critical threshold.
func (e *Evaluator) Evaluate(metrics agent.Metrics) []NewAlert {
	var triggered []NewAlert
	now := time.Now().UTC()

	// CPU and memory checks are skipped when their collectors did not provide
	// readings; an unavailable value must not be interpreted as zero.
	if metrics.CPUUsagePercent != nil {
		cpu := *metrics.CPUUsagePercent
		if cpu >= e.thresholds.CPUCritical {
			triggered = append(triggered, NewAlert{
				Hostname:    metrics.Hostname,
				Kind:        KindCPU,
				Severity:    SeverityCritical,
				Message:     fmt.Sprintf("CPU usage is critical: %.1f%% (threshold %.0f%%)", cpu, e.thresholds.CPUCritical),
				MetricValue: cpu,
				Threshold:   e.thresholds.CPUCritical,
				TriggeredAt: now,
			})
		} else if cpu >= e.thresholds.CPUWarning {
			triggered = append(triggered, NewAlert{
				Hostname:    metrics.Hostname,
				Kind:        KindCPU,
				Severity:    SeverityWarning,
				Message:     fmt.Sprintf("CPU usage is elevated: %.1f%% (threshold %.0f%%)", cpu, e.thresholds.CPUWarning),
				MetricValue: cpu,
				Threshold:   e.thresholds.CPUWarning,
				TriggeredAt: now,
			})
		}
	}

	// Memory check.
	if metrics.Memory != nil {
		mem := metrics.Memory.UsedPercent
		if mem >= e.thresholds.MemoryCritical {
			triggered = append(triggered, NewAlert{
				Hostname:    metrics.Hostname,
				Kind:        KindMemory,
				Severity:    SeverityCritical,
				Message:     fmt.Sprintf("Memory usage is critical: %.1f%% (threshold %.0f%%)", mem, e.thresholds.MemoryCritical),
				MetricValue: mem,
				Threshold:   e.thresholds.MemoryCritical,
				TriggeredAt: now,
			})
		} else if mem >= e.thresholds.MemoryWarning {
			triggered = append(triggered, NewAlert{
				Hostname:    metrics.Hostname,
				Kind:        KindMemory,
				Severity:    SeverityWarning,
				Message:     fmt.Sprintf("Memory usage is elevated: %.1f%% (threshold %.0f%%)", mem, e.thresholds.MemoryWarning),
				MetricValue: mem,
				Threshold:   e.thresholds.MemoryWarning,
				TriggeredAt: now,
			})
		}
	}

	// Disk checks — one alert per partition that crosses a threshold.
	for _, disk := range metrics.Disks {
		if disk.UsedPercent >= e.thresholds.DiskCritical {
			triggered = append(triggered, NewAlert{
				Hostname:    metrics.Hostname,
				Kind:        KindDisk,
				Severity:    SeverityCritical,
				Message:     fmt.Sprintf("Disk %s usage is critical: %.1f%% (threshold %.0f%%)", disk.Path, disk.UsedPercent, e.thresholds.DiskCritical),
				MetricValue: disk.UsedPercent,
				Threshold:   e.thresholds.DiskCritical,
				Path:        disk.Path,
				TriggeredAt: now,
			})
		} else if disk.UsedPercent >= e.thresholds.DiskWarning {
			triggered = append(triggered, NewAlert{
				Hostname:    metrics.Hostname,
				Kind:        KindDisk,
				Severity:    SeverityWarning,
				Message:     fmt.Sprintf("Disk %s usage is elevated: %.1f%% (threshold %.0f%%)", disk.Path, disk.UsedPercent, e.thresholds.DiskWarning),
				MetricValue: disk.UsedPercent,
				Threshold:   e.thresholds.DiskWarning,
				Path:        disk.Path,
				TriggeredAt: now,
			})
		}
	}

	return triggered
}

// ParseSeverity converts a string severity label to its typed constant.
// It returns an error for any unrecognised value.
func ParseSeverity(s string) (Severity, error) {
	switch Severity(strings.ToLower(strings.TrimSpace(s))) {
	case SeverityInfo:
		return SeverityInfo, nil
	case SeverityWarning:
		return SeverityWarning, nil
	case SeverityCritical:
		return SeverityCritical, nil
	default:
		return "", fmt.Errorf("unknown severity %q; must be info, warning, or critical", s)
	}
}

// ParseKind converts a string kind label to its typed constant.
func ParseKind(s string) (Kind, error) {
	switch Kind(strings.ToLower(strings.TrimSpace(s))) {
	case KindCPU:
		return KindCPU, nil
	case KindMemory:
		return KindMemory, nil
	case KindDisk:
		return KindDisk, nil
	default:
		return "", fmt.Errorf("unknown alert kind %q; must be cpu, memory, or disk", s)
	}
}
