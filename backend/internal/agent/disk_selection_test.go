package agent

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/shirou/gopsutil/v4/disk"
)

func TestCollectDiskUsageFiltersReadOnlyISOButKeepsLegitimateReadOnlyMount(t *testing.T) {
	partitions := []disk.PartitionStat{
		{Device: "/dev/cdrom", Mountpoint: "/mnt/wsl/docker-desktop/cli-tools", Fstype: "iso9660", Opts: []string{"ro"}},
		{Device: "/dev/vdb1", Mountpoint: "/mnt/snapshot", Fstype: "ext4", Opts: []string{"ro"}},
		{Device: "tmpfs", Mountpoint: "/run", Fstype: "tmpfs", Opts: []string{"rw"}},
		{Device: "/dev/vda1", Mountpoint: "/", Fstype: "ext4", Opts: []string{"rw"}},
	}
	var queried []string
	usage, err := collectDiskUsageFromPartitions(context.Background(), partitions, func(_ context.Context, path string) (*disk.UsageStat, error) {
		queried = append(queried, path)
		return testUsage(100, 25), nil
	})
	if err != nil {
		t.Fatalf("collectDiskUsageFromPartitions() error = %v", err)
	}
	if !reflect.DeepEqual(queried, []string{"/", "/mnt/snapshot"}) {
		t.Fatalf("usage queried for %v, want root and the legitimate read-only ext4 mount", queried)
	}
	if len(usage) != 2 || usage[0].Path != "/" || usage[0].Filesystem != "ext4" || usage[1].Path != "/mnt/snapshot" || usage[1].Filesystem != "ext4" {
		t.Fatalf("usage = %+v, want root and mounted ext4 filesystems", usage)
	}
}

func TestCollectDiskUsageKeepsLegitimateMountsInDeterministicOrder(t *testing.T) {
	partitions := []disk.PartitionStat{
		{Device: "archive", Mountpoint: "/mnt/archive", Fstype: "nfs", Opts: []string{"rw"}},
		{Device: "/dev/vdb1", Mountpoint: "/data", Fstype: "xfs", Opts: []string{"rw"}},
		{Device: "/dev/vda1", Mountpoint: "/", Fstype: "ext4", Opts: []string{"rw"}},
	}
	usageForPath := func(_ context.Context, path string) (*disk.UsageStat, error) {
		if path == "/data" {
			return testUsage(100, 100), nil // A genuinely full writable disk is still useful data.
		}
		return testUsage(200, 50), nil
	}

	first, err := collectDiskUsageFromPartitions(context.Background(), partitions, usageForPath)
	if err != nil {
		t.Fatalf("collectDiskUsageFromPartitions() error = %v", err)
	}
	second, err := collectDiskUsageFromPartitions(context.Background(), []disk.PartitionStat{partitions[2], partitions[0], partitions[1]}, usageForPath)
	if err != nil {
		t.Fatalf("collectDiskUsageFromPartitions() with permuted partitions error = %v", err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("partition order changed output:\nfirst:  %+v\nsecond: %+v", first, second)
	}

	wantPaths := []string{"/", "/data", "/mnt/archive"}
	gotPaths := make([]string, len(first))
	for i, item := range first {
		gotPaths[i] = item.Path
	}
	if !reflect.DeepEqual(gotPaths, wantPaths) {
		t.Fatalf("paths = %v, want %v", gotPaths, wantPaths)
	}
	if first[1].UsedPercent != 100 {
		t.Fatalf("full writable filesystem usage = %v, want 100", first[1].UsedPercent)
	}
}

func TestCollectDiskUsageKeepsWritableOverlayRoot(t *testing.T) {
	usage, err := collectDiskUsageFromPartitions(
		context.Background(),
		[]disk.PartitionStat{{Device: "overlay", Mountpoint: "/", Fstype: "overlay", Opts: []string{"rw"}}},
		func(_ context.Context, _ string) (*disk.UsageStat, error) { return testUsage(100, 10), nil },
	)
	if err != nil {
		t.Fatalf("collectDiskUsageFromPartitions() error = %v", err)
	}
	if len(usage) != 1 || usage[0].Path != "/" || usage[0].Filesystem != "overlay" {
		t.Fatalf("usage = %+v, want writable overlay root to remain available", usage)
	}
}

func TestCollectDiskUsageReturnsErrorWhenNoUsableStatistics(t *testing.T) {
	partitions := []disk.PartitionStat{
		{Device: "/dev/cdrom", Mountpoint: "/media/iso", Fstype: "iso9660", Opts: []string{"ro"}},
		{Device: "/dev/vda1", Mountpoint: "/", Fstype: "ext4", Opts: []string{"rw"}},
	}
	usage, err := collectDiskUsageFromPartitions(context.Background(), partitions, func(_ context.Context, _ string) (*disk.UsageStat, error) {
		return nil, errors.New("statfs unavailable")
	})
	if err == nil {
		t.Fatal("collectDiskUsageFromPartitions() error = nil, want an error when no usable statistics exist")
	}
	if usage != nil {
		t.Fatalf("usage = %+v, want nil when no statistics are usable", usage)
	}
}

func TestOneInaccessibleMountPreservesOtherDiskReadings(t *testing.T) {
	partitions := []disk.PartitionStat{
		{Device: "/dev/vdb1", Mountpoint: "/data", Fstype: "xfs"},
		{Device: "/dev/vda1", Mountpoint: "/", Fstype: "ext4"},
		{Device: "nas", Mountpoint: "/mnt/nas", Fstype: "nfs"},
	}
	usage, err := collectDiskUsageFromPartitions(context.Background(), partitions, func(_ context.Context, path string) (*disk.UsageStat, error) {
		if path == "/mnt/nas" {
			return nil, errors.New("mount is temporarily unavailable")
		}
		return testUsage(100, 20), nil
	})
	var collectionError *DiskCollectionError
	if !errors.As(err, &collectionError) || collectionError.FailedMounts != 1 {
		t.Fatalf("collection error = %v, want one isolated mount failure", err)
	}
	if len(usage) != 2 || usage[0].Path != "/" || usage[1].Path != "/data" {
		t.Fatalf("valid mount readings = %+v, want root and /data preserved in deterministic order", usage)
	}
}

func testUsage(total, used uint64) *disk.UsageStat {
	return &disk.UsageStat{
		Total:       total,
		Used:        used,
		UsedPercent: float64(used) / float64(total) * 100,
	}
}
