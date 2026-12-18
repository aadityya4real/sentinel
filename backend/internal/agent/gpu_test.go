package agent

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"
)

type fakeGPUProvider struct {
	gpus []GPUUsage
	err  error
}

func (p fakeGPUProvider) Collect(context.Context) ([]GPUUsage, error) { return p.gpus, p.err }
func (fakeGPUProvider) Close() error                                  { return nil }

func TestNormalizeGPUsAssignsStableIndexesAndDropsDuplicateIDs(t *testing.T) {
	got := normalizeGPUs([]GPUUsage{{DeviceID: "pci-b"}, {DeviceID: "pci-a"}, {DeviceID: "pci-b"}, {}})
	if len(got) != 2 || got[0].DeviceID != "pci-a" || got[0].Index != 0 || got[1].DeviceID != "pci-b" || got[1].Index != 1 {
		t.Fatalf("normalizeGPUs() = %+v, want unique devices sorted by stable ID and indexed from zero", got)
	}
}

func TestDiscoverProviderFallsBackWhenNVMLIsUnavailable(t *testing.T) {
	provider := discoverProvider(func() (GPUProvider, error) { return nil, errors.New("NVML not installed") })
	gpus, err := provider.Collect(context.Background())
	if err != nil || len(gpus) != 0 {
		t.Fatalf("unavailable provider Collect() = %v, %v; want empty successful result", gpus, err)
	}
}

func TestOptionalProviderDiscoveryKeepsNVIDIAWhenIntelRuntimeIsMissing(t *testing.T) {
	nvidia := GPUUsage{DeviceID: "nvidia:uuid-0", Name: "NVIDIA", Vendor: "nvidia", Model: "NVIDIA", DeviceType: "discrete", MemoryType: "dedicated"}
	provider := discoverProviders(
		func() (GPUProvider, error) { return fakeGPUProvider{gpus: []GPUUsage{nvidia}}, nil },
		func() (GPUProvider, error) { return nil, errors.New("Intel runtime unavailable") },
	)
	gpus, err := provider.Collect(context.Background())
	if err != nil || len(gpus) != 1 || gpus[0].Vendor != "nvidia" {
		t.Fatalf("optional provider result = %+v, %v; missing Intel runtime must preserve NVIDIA", gpus, err)
	}
}

func TestCompositeProviderKeepsIntelAndNVIDIASeparateAndDeduplicatesPhysicalIdentity(t *testing.T) {
	usage, used, total := 41.0, uint64(512<<20), uint64(8<<30)
	sharedIntel := GPUUsage{
		DeviceID: "intel:pci:0000:00:02.0", HardwareID: "pci:0000:00:02.0", Name: "Intel UHD Graphics 630",
		Vendor: "intel", Model: "Intel UHD Graphics 630", DeviceType: "integrated", MemoryType: "shared",
		UtilizationPercent: &usage, MemoryUsedBytes: &used, MemoryTotalBytes: &total,
	}
	nvidia := GPUUsage{
		DeviceID: "nvidia:uuid-0", Name: "NVIDIA GeForce GTX 1050", Vendor: "nvidia", Model: "NVIDIA GeForce GTX 1050",
		DeviceType: "discrete", MemoryType: "dedicated",
	}
	duplicateIntel := sharedIntel
	duplicateIntel.DeviceID = "intel:alternate-provider-id"
	provider := &compositeGPUProvider{providers: []GPUProvider{
		fakeGPUProvider{gpus: []GPUUsage{nvidia}},
		fakeGPUProvider{gpus: []GPUUsage{duplicateIntel, sharedIntel}},
	}}
	gpus, err := provider.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(gpus) != 2 || gpus[0].DeviceID != duplicateIntel.DeviceID || gpus[0].Index != 0 || gpus[1].DeviceID != nvidia.DeviceID || gpus[1].Index != 1 {
		t.Fatalf("composite GPU inventory = %+v, want one Intel and one NVIDIA device with deterministic indexes", gpus)
	}
	if gpus[0].DeviceType != "integrated" || gpus[0].MemoryType != "shared" || gpus[0].MemoryUsedBytes == nil || *gpus[0].MemoryUsedBytes != used {
		t.Fatalf("Intel shared-memory semantics lost: %+v", gpus[0])
	}
	if gpus[1].DeviceType != "discrete" || gpus[1].MemoryType != "dedicated" {
		t.Fatalf("NVIDIA dedicated-memory semantics lost: %+v", gpus[1])
	}
}

func TestCompositeProviderRetainsHealthyProviderWhenAnotherFails(t *testing.T) {
	good := GPUUsage{DeviceID: "intel:pci:0000:00:02.0", Name: "Intel GPU", Vendor: "intel", Model: "Intel GPU"}
	provider := &compositeGPUProvider{providers: []GPUProvider{
		fakeGPUProvider{gpus: []GPUUsage{good}},
		fakeGPUProvider{err: errors.New("driver sampling failed")},
	}}
	gpus, err := provider.Collect(context.Background())
	if err == nil || len(gpus) != 1 || gpus[0].DeviceID != good.DeviceID {
		t.Fatalf("partial provider result = %+v, %v; a provider failure must not discard healthy GPU data", gpus, err)
	}
}

func TestSystemCollectorRetainsOtherGPUWhenOneDeviceSamplingFails(t *testing.T) {
	good := GPUUsage{DeviceID: "nvidia:device-0", Name: "GPU 0", Vendor: "nvidia", Model: "GPU 0"}
	collector, err := NewSystemCollectorWithGPUProvider(10*time.Millisecond, fakeGPUProvider{
		gpus: []GPUUsage{good},
		err:  errors.New("GPU 1 sampling failed"),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer collector.Close()
	metrics, err := collector.Collect(context.Background())
	var collectionError *CollectionError
	if !errors.As(err, &collectionError) || collectionError.NoMetrics {
		t.Fatalf("Collect() error = %v, want a device diagnostic with other readings preserved", err)
	}
	if len(metrics.GPUs) != 1 || metrics.GPUs[0].DeviceID != good.DeviceID || metrics.GPUs[0].Index != 0 {
		t.Fatalf("GPU readings = %+v, want successful GPU preserved at stable index 0", metrics.GPUs)
	}
	if metrics.CPUUsagePercent == nil || metrics.Memory == nil {
		t.Fatalf("system readings lost after GPU sampling error: CPU=%v memory=%+v", metrics.CPUUsagePercent, metrics.Memory)
	}
}

func TestIntelOnlyInventoryStartsAtDisplayIndexZero(t *testing.T) {
	provider := &compositeGPUProvider{providers: []GPUProvider{
		fakeGPUProvider{gpus: []GPUUsage{{
			DeviceID: "intel:pci:0000:00:02.0", HardwareID: "pci:0000:00:02.0", Name: "Intel UHD Graphics 630",
			Vendor: "intel", Model: "Intel UHD Graphics 630", DeviceType: "integrated", MemoryType: "shared",
		}}},
	}}
	gpus, err := provider.Collect(context.Background())
	if err != nil || len(gpus) != 1 || gpus[0].Index != 0 || gpus[0].Vendor != "intel" {
		t.Fatalf("Intel-only inventory = %+v, %v; want Intel GPU 0", gpus, err)
	}
}

func TestSystemCollectorKeepsBaseMetricsWhenGPUProviderFails(t *testing.T) {
	collector, err := NewSystemCollectorWithGPUProvider(10*time.Millisecond, fakeGPUProvider{err: errors.New("driver disappeared")})
	if err != nil {
		t.Fatal(err)
	}
	defer collector.Close()
	metrics, err := collector.Collect(context.Background())
	var collectionError *CollectionError
	if !errors.As(err, &collectionError) || collectionError.NoMetrics {
		t.Fatalf("Collect() error = %v; want a diagnostic GPU failure alongside valid host metrics", err)
	}
	if metrics.Hostname == "" || len(metrics.Disks) == 0 || len(metrics.GPUs) != 0 {
		t.Fatalf("base metrics or empty GPU result missing: hostname=%q disks=%d gpus=%v", metrics.Hostname, len(metrics.Disks), metrics.GPUs)
	}
}

func TestSystemCollectorCollectsMultipleGPUsWithPartialSensors(t *testing.T) {
	usage := 35.0
	total, used := uint64(16<<30), uint64(4<<30)
	collector, err := NewSystemCollectorWithGPUProvider(10*time.Millisecond, fakeGPUProvider{gpus: []GPUUsage{
		{DeviceID: "GPU-b", Name: "NVIDIA B", Vendor: "nvidia", Model: "NVIDIA B", UtilizationPercent: &usage},
		{DeviceID: "GPU-a", Name: "NVIDIA A", Vendor: "nvidia", Model: "NVIDIA A", DeviceType: "discrete", MemoryType: "dedicated", MemoryUsedBytes: &used, MemoryTotalBytes: &total},
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer collector.Close()
	metrics, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(metrics.GPUs) != 2 || metrics.GPUs[0].DeviceID != "GPU-a" || metrics.GPUs[0].Index != 0 || metrics.GPUs[1].DeviceID != "GPU-b" || metrics.GPUs[1].Index != 1 {
		t.Fatalf("GPUs = %+v, want stable ordering and separate entries", metrics.GPUs)
	}
	encoded, err := json.Marshal(metrics.GPUs[0])
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	if _, exists := fields["temperature_celsius"]; exists {
		t.Fatalf("unsupported temperature must be omitted, JSON = %s", encoded)
	}
	if fields["memory_type"] != "dedicated" || fields["device_type"] != "discrete" {
		t.Fatalf("GPU classification fields = %s, want dedicated memory and discrete device", encoded)
	}
	if !reflect.DeepEqual(metrics.GPUs[0].MemoryTotalBytes, &total) {
		t.Fatalf("memory total = %v, want %d", metrics.GPUs[0].MemoryTotalBytes, total)
	}
}
