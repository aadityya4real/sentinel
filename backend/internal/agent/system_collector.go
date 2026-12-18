package agent

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
)

// SystemCollector gathers metrics from the operating system.
type SystemCollector struct {
	cpuSampleInterval time.Duration
	gpuProvider       GPUProvider
	collectCPU        func(context.Context, time.Duration) ([]float64, error)
	collectMemory     func(context.Context) (*mem.VirtualMemoryStat, error)
	collectHost       func(context.Context) (*host.InfoStat, error)
	collectDisks      func(context.Context) ([]DiskUsage, error)
}

// NewSystemCollector creates a system collector that samples CPU usage for the supplied interval.
func NewSystemCollector(cpuSampleInterval time.Duration) (*SystemCollector, error) {
	if cpuSampleInterval <= 0 {
		return nil, fmt.Errorf("cpu sample interval must be greater than zero")
	}

	return NewSystemCollectorWithGPUProvider(cpuSampleInterval, discoverGPUProvider())
}

// NewSystemCollectorWithGPUProvider creates a collector with an injected optional GPU provider.
func NewSystemCollectorWithGPUProvider(cpuSampleInterval time.Duration, provider GPUProvider) (*SystemCollector, error) {
	if cpuSampleInterval <= 0 {
		return nil, fmt.Errorf("cpu sample interval must be greater than zero")
	}
	if provider == nil {
		provider = noGPUProvider{}
	}
	return &SystemCollector{
		cpuSampleInterval: cpuSampleInterval,
		gpuProvider:       provider,
		collectCPU: func(ctx context.Context, interval time.Duration) ([]float64, error) {
			return cpu.PercentWithContext(ctx, interval, false)
		},
		collectMemory: mem.VirtualMemoryWithContext,
		collectHost:   host.InfoWithContext,
		collectDisks:  collectDiskUsage,
	}, nil
}

// Close releases optional provider resources.
func (c *SystemCollector) Close() error { return c.gpuProvider.Close() }

// Collect gathers CPU, memory, disk, host, uptime, and timestamp metrics.
func (c *SystemCollector) Collect(ctx context.Context) (Metrics, error) {
	if err := ctx.Err(); err != nil {
		return Metrics{}, err
	}
	var failures []CollectorFailure
	var cpuUsage *float64
	cpuValues, err := c.collectCPU(ctx, c.cpuSampleInterval)
	if err != nil {
		if ctx.Err() != nil {
			return Metrics{}, ctx.Err()
		}
		failures = append(failures, CollectorFailure{Component: "CPU", Err: fmt.Errorf("collect usage: %w", err)})
	} else if len(cpuValues) != 1 {
		failures = append(failures, CollectorFailure{Component: "CPU", Err: fmt.Errorf("expected one aggregate value, got %d", len(cpuValues))})
	} else if math.IsNaN(cpuValues[0]) || math.IsInf(cpuValues[0], 0) || cpuValues[0] < 0 || cpuValues[0] > 100 {
		failures = append(failures, CollectorFailure{Component: "CPU", Err: fmt.Errorf("collector returned out-of-range usage %v", cpuValues[0])})
	} else {
		value := cpuValues[0]
		cpuUsage = &value
	}

	var memoryUsage *MemoryUsage
	memory, err := c.collectMemory(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return Metrics{}, ctx.Err()
		}
		failures = append(failures, CollectorFailure{Component: "memory", Err: fmt.Errorf("collect usage: %w", err)})
	} else {
		candidate := MemoryUsage{
			TotalBytes:     memory.Total,
			UsedBytes:      memory.Used,
			UsedPercent:    memory.UsedPercent,
			AvailableBytes: memory.Available,
		}
		if err := validateCollectedMemory(candidate); err != nil {
			failures = append(failures, CollectorFailure{Component: "memory", Err: err})
		} else {
			memoryUsage = &candidate
		}
	}

	hostInfo, err := c.collectHost(ctx)
	if err != nil {
		return Metrics{}, &CollectionError{Failures: []CollectorFailure{{Component: "host information", Err: err}}, NoMetrics: true}
	}
	disks, err := c.collectDisks(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return Metrics{}, ctx.Err()
		}
		var diskFailures *DiskCollectionError
		if errors.As(err, &diskFailures) {
			failures = append(failures, CollectorFailure{Component: "disk", Err: diskFailures})
		} else {
			failures = append(failures, CollectorFailure{Component: "disk", Err: err})
		}
	}
	gpus, gpuErr := c.gpuProvider.Collect(ctx)
	if gpuErr != nil {
		if ctx.Err() != nil {
			return Metrics{}, ctx.Err()
		}
		failures = append(failures, CollectorFailure{Component: "GPU", Err: gpuErr})
	}
	gpus = normalizeGPUs(gpus)
	if disks == nil {
		disks = make([]DiskUsage, 0)
	}

	metrics := Metrics{
		CPUUsagePercent: cpuUsage,
		Memory:          memoryUsage,
		Disks:           disks,
		GPUs:            gpus,
		Hostname:        hostInfo.Hostname,
		OS:              hostInfo.Platform,
		UptimeSeconds:   hostInfo.Uptime,
		Timestamp:       time.Now().UTC(),
	}
	hasReadings := metrics.CPUUsagePercent != nil || metrics.Memory != nil || len(metrics.Disks) > 0 || len(metrics.GPUs) > 0
	collectionErr := newCollectionError(failures, !hasReadings)
	if collectionErr != nil {
		return metrics, collectionErr
	}
	return metrics, nil
}

func validateCollectedMemory(memory MemoryUsage) error {
	if memory.TotalBytes == 0 || memory.TotalBytes > uint64(^uint64(0)>>1) || memory.UsedBytes > memory.TotalBytes || memory.AvailableBytes > memory.TotalBytes {
		return fmt.Errorf("collector returned invalid byte totals")
	}
	if math.IsNaN(memory.UsedPercent) || math.IsInf(memory.UsedPercent, 0) || memory.UsedPercent < 0 || memory.UsedPercent > 100 {
		return fmt.Errorf("collector returned out-of-range usage %v", memory.UsedPercent)
	}
	return nil
}

// DiskCollectionError describes skipped mounts without discarding usable disk
// readings from other mounts.
type DiskCollectionError struct {
	FailedMounts int
	Cause        error
}

func (e *DiskCollectionError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%d mount(s) unavailable: %v", e.FailedMounts, e.Cause)
	}
	return fmt.Sprintf("%d mount(s) returned invalid capacity statistics", e.FailedMounts)
}

func (e *DiskCollectionError) Unwrap() error { return e.Cause }

func collectDiskUsage(ctx context.Context) ([]DiskUsage, error) {
	partitions, err := disk.PartitionsWithContext(ctx, false)
	if err != nil {
		return nil, fmt.Errorf("list disk partitions: %w", err)
	}
	return collectDiskUsageFromPartitions(ctx, partitions, disk.UsageWithContext)
}

var unsuitablePseudoFilesystems = map[string]struct{}{
	"autofs": {}, "binfmt_misc": {}, "bpf": {}, "cgroup": {}, "cgroup2": {},
	"configfs": {}, "debugfs": {}, "devpts": {}, "devtmpfs": {}, "efivarfs": {},
	"fusectl": {}, "hugetlbfs": {}, "mqueue": {}, "nsfs": {}, "proc": {},
	"overlay": {}, "pstore": {}, "ramfs": {}, "rpc_pipefs": {}, "securityfs": {},
	"sysfs": {}, "tmpfs": {}, "tracefs": {},
}

var unsuitableReadOnlyFilesystems = map[string]struct{}{
	"cramfs": {}, "erofs": {}, "iso9660": {}, "romfs": {}, "squashfs": {}, "udf": {},
}

func collectDiskUsageFromPartitions(
	ctx context.Context,
	partitions []disk.PartitionStat,
	usageForPath func(context.Context, string) (*disk.UsageStat, error),
) ([]DiskUsage, error) {
	partitions = append([]disk.PartitionStat(nil), partitions...)
	usablePartitions := partitions[:0]
	for _, partition := range partitions {
		if suitableDiskPartition(partition) {
			usablePartitions = append(usablePartitions, partition)
		}
	}
	partitions = usablePartitions

	// Keep the root filesystem first and sort all remaining mounts by stable
	// fields. This makes the wire representation deterministic across platforms.
	sort.Slice(partitions, func(i, j int) bool {
		left, right := partitions[i], partitions[j]
		leftRoot, rightRoot := isRootMountpoint(left.Mountpoint), isRootMountpoint(right.Mountpoint)
		if leftRoot != rightRoot {
			return leftRoot
		}
		leftPath, rightPath := strings.ToLower(left.Mountpoint), strings.ToLower(right.Mountpoint)
		if leftPath != rightPath {
			return leftPath < rightPath
		}
		if left.Mountpoint != right.Mountpoint {
			return left.Mountpoint < right.Mountpoint
		}
		leftFilesystem, rightFilesystem := strings.ToLower(left.Fstype), strings.ToLower(right.Fstype)
		if leftFilesystem != rightFilesystem {
			return leftFilesystem < rightFilesystem
		}
		return left.Device < right.Device
	})

	usage := make([]DiskUsage, 0, len(partitions))
	seenPaths := make(map[string]struct{}, len(partitions))
	failedMounts := 0
	var firstCause error
	for _, partition := range partitions {
		// Ignore partitions the operating system reports but does not expose as
		// readable filesystems; the API only needs the usable mounted disks.
		if partition.Mountpoint == "" {
			continue
		}
		if _, exists := seenPaths[partition.Mountpoint]; exists {
			continue
		}

		stats, err := usageForPath(ctx, partition.Mountpoint)
		if err != nil || stats == nil {
			failedMounts++
			if err != nil && firstCause == nil {
				firstCause = err
			}
			continue
		}
		if stats.Total == 0 || stats.Used > stats.Total || math.IsNaN(stats.UsedPercent) || math.IsInf(stats.UsedPercent, 0) || stats.UsedPercent < 0 || stats.UsedPercent > 100 {
			failedMounts++
			continue
		}

		seenPaths[partition.Mountpoint] = struct{}{}
		usage = append(usage, DiskUsage{
			Path:        partition.Mountpoint,
			Filesystem:  partition.Fstype,
			TotalBytes:  stats.Total,
			UsedBytes:   stats.Used,
			UsedPercent: stats.UsedPercent,
		})
	}
	if failedMounts > 0 {
		if len(usage) == 0 {
			usage = nil
		}
		return usage, &DiskCollectionError{FailedMounts: failedMounts, Cause: firstCause}
	}
	if len(usage) == 0 {
		return usage, nil
	}

	return usage, nil
}

func suitableDiskPartition(partition disk.PartitionStat) bool {
	if strings.TrimSpace(partition.Mountpoint) == "" {
		return false
	}

	filesystem := strings.ToLower(strings.TrimSpace(partition.Fstype))
	if _, unsuitable := unsuitablePseudoFilesystems[filesystem]; unsuitable {
		// A writable overlay root is still the only meaningful filesystem
		// available to an agent running inside a container.
		if filesystem != "overlay" || !isRootMountpoint(partition.Mountpoint) {
			return false
		}
	}
	if _, readOnly := unsuitableReadOnlyFilesystems[filesystem]; readOnly {
		return false
	}

	// A read-only mount can still be a legitimate disk with meaningful capacity
	// (for example, an ext4 snapshot mounted for inspection). Exclude known
	// pseudo/read-only filesystem types above, but do not reject disks solely
	// because the mount options include "ro".
	return true
}

func isRootMountpoint(mountpoint string) bool {
	cleaned := filepath.Clean(mountpoint)
	return cleaned == string(filepath.Separator) || cleaned == "/"
}
