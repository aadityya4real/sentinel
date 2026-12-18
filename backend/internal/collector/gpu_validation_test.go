package collector

import (
	"testing"

	"github.com/aadityya4real/sentinel/backend/internal/agent"
)

func TestValidateAcceptsLegacyMetricsWithoutGPUs(t *testing.T) {
	if err := Validate(validMetrics()); err != nil {
		t.Fatalf("legacy metrics without gpus rejected: %v", err)
	}
}

func TestValidateAcceptsGPUWithUnsupportedSensorsOmitted(t *testing.T) {
	metrics := validMetrics()
	metrics.GPUs = []agent.GPUUsage{{Index: 0, DeviceID: "nvidia:GPU-a", Name: "Example", Vendor: "nvidia", Model: "Example"}}
	if err := Validate(metrics); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestValidateAcceptsIntegratedSharedMemoryGPU(t *testing.T) {
	used, total := uint64(512<<20), uint64(8<<30)
	metrics := validMetrics()
	metrics.GPUs = []agent.GPUUsage{{
		Index: 0, DeviceID: "intel:pci:0000:00:02.0", Name: "Intel UHD Graphics 630", Vendor: "intel", Model: "Intel UHD Graphics 630",
		DeviceType: "integrated", MemoryType: "shared", MemoryUsedBytes: &used, MemoryTotalBytes: &total,
	}}
	if err := Validate(metrics); err != nil {
		t.Fatalf("Validate() error = %v, want shared integrated GPU accepted", err)
	}
}

func TestValidateRejectsUnknownGPUClassification(t *testing.T) {
	metrics := validMetrics()
	metrics.GPUs = []agent.GPUUsage{{Index: 0, DeviceID: "intel:pci:0000:00:02.0", Name: "Intel GPU", Vendor: "intel", Model: "Intel GPU", MemoryType: "shared-vram"}}
	if err := Validate(metrics); err == nil {
		t.Fatal("Validate() error = nil, want invalid GPU memory type rejected")
	}
}

func TestValidateRejectsInvalidGPUReadings(t *testing.T) {
	value := 101.0
	metrics := validMetrics()
	metrics.GPUs = []agent.GPUUsage{{Index: 0, DeviceID: "nvidia:GPU-a", Name: "Example", Vendor: "nvidia", Model: "Example", UtilizationPercent: &value}}
	if err := Validate(metrics); err == nil {
		t.Fatal("Validate() error = nil, want invalid GPU utilization rejected")
	}
}
