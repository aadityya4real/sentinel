package agent

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
)

func TestDiskCollectionFailurePreservesCPUAndMemory(t *testing.T) {
	collector := &SystemCollector{
		cpuSampleInterval: time.Millisecond,
		gpuProvider:       noGPUProvider{},
		collectCPU: func(context.Context, time.Duration) ([]float64, error) {
			return []float64{0}, nil // zero is a valid CPU reading
		},
		collectMemory: func(context.Context) (*mem.VirtualMemoryStat, error) {
			return &mem.VirtualMemoryStat{Total: 100, Used: 40, Available: 60, UsedPercent: 40}, nil
		},
		collectHost: func(context.Context) (*host.InfoStat, error) {
			return &host.InfoStat{Hostname: "agent-test", Platform: "linux", Uptime: 10}, nil
		},
		collectDisks: func(context.Context) ([]DiskUsage, error) {
			return nil, &DiskCollectionError{FailedMounts: 1, Cause: errors.New("statfs unavailable")}
		},
	}

	metrics, err := collector.Collect(context.Background())
	var collectionError *CollectionError
	if !errors.As(err, &collectionError) || collectionError.NoMetrics {
		t.Fatalf("Collect() error = %v, want a partial snapshot and disk diagnostic", err)
	}
	if metrics.CPUUsagePercent == nil || *metrics.CPUUsagePercent != 0 {
		t.Fatalf("CPU reading = %v, want a valid zero reading", metrics.CPUUsagePercent)
	}
	if metrics.Memory == nil || metrics.Memory.UsedPercent != 40 {
		t.Fatalf("memory reading = %+v, want valid memory preserved", metrics.Memory)
	}
	if len(metrics.Disks) != 0 {
		t.Fatalf("disk readings = %+v, want no fabricated disks", metrics.Disks)
	}
}

func TestCPUAndMemoryFailuresAreReportedWithoutFabricatedReadings(t *testing.T) {
	collector := &SystemCollector{
		cpuSampleInterval: time.Millisecond,
		gpuProvider:       noGPUProvider{},
		collectCPU: func(context.Context, time.Duration) ([]float64, error) {
			return nil, errors.New("CPU source unavailable")
		},
		collectMemory: func(context.Context) (*mem.VirtualMemoryStat, error) {
			return nil, errors.New("memory source unavailable")
		},
		collectHost: func(context.Context) (*host.InfoStat, error) {
			return &host.InfoStat{Hostname: "agent-test", Platform: "linux", Uptime: 10}, nil
		},
		collectDisks: func(context.Context) ([]DiskUsage, error) { return nil, nil },
	}
	metrics, err := collector.Collect(context.Background())
	var collectionError *CollectionError
	if !errors.As(err, &collectionError) || !collectionError.NoMetrics {
		t.Fatalf("Collect() error = %v, want no-metrics collection diagnostic", err)
	}
	if metrics.CPUUsagePercent != nil || metrics.Memory != nil {
		t.Fatalf("failed collectors produced readings: CPU=%v memory=%+v", metrics.CPUUsagePercent, metrics.Memory)
	}
	if len(collectionError.Failures) != 2 || collectionError.Failures[0].Component != "CPU" || collectionError.Failures[1].Component != "memory" {
		t.Fatalf("collector failures = %+v, want explicit CPU and memory diagnostics", collectionError.Failures)
	}
}
