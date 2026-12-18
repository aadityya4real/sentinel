//go:build windows && amd64

package agent

import "testing"

func TestWindowsUHD630UsesIntegratedSharedMemorySemantics(t *testing.T) {
	sharedLimit := uintptr(8 << 30)
	adapter := windowsGPUAdapterFromDesc(dxgiAdapterDesc1{
		Description:        [128]uint16{'I', 'n', 't', 'e', 'l', ' ', 'U', 'H', 'D', ' ', 'G', 'r', 'a', 'p', 'h', 'i', 'c', 's', ' ', '6', '3', '0'},
		VendorID:           intelPCIVendorID,
		DeviceID:           0x3e92,
		SubSysID:           0x12345678,
		Revision:           1,
		SharedSystemMemory: sharedLimit,
		AdapterLUID:        dxgiLUID{LowPart: 0x24, HighPart: 0},
	})
	if adapter.usage.DeviceType != "integrated" || adapter.usage.MemoryType != "shared" {
		t.Fatalf("UHD 630 classification = %q/%q, want integrated/shared", adapter.usage.DeviceType, adapter.usage.MemoryType)
	}
	if adapter.usage.MemoryTotalBytes == nil || *adapter.usage.MemoryTotalBytes != uint64(sharedLimit) {
		t.Fatalf("UHD 630 shared memory limit = %v, want %d", adapter.usage.MemoryTotalBytes, sharedLimit)
	}
	if adapter.usage.MemoryUsedBytes != nil || adapter.usage.TemperatureCelsius != nil || adapter.usage.PowerWatts != nil {
		t.Fatalf("unsupported WDDM sensors should be omitted: %+v", adapter.usage)
	}
}

func TestWindowsPerfCounterLUIDMatchesDXGIAdapter(t *testing.T) {
	if got := parsePerformanceLUID("luid_0x0_0x24_phys_0_eng_0_engtype_3D_pid_100"); got != "luid_0x00000000_0x00000024" {
		t.Fatalf("parsePerformanceLUID() = %q", got)
	}
	adapter := windowsGPUAdapterFromDesc(dxgiAdapterDesc1{DeviceID: 0x3e92, SubSysID: 0x12345678, Revision: 1})
	controllers := []windowsVideoController{{
		Name: "Intel UHD Graphics 630", PNPDeviceID: `PCI\VEN_8086&DEV_3E92&SUBSYS_12345678&REV_01\3&11583659&0&10`,
	}}
	if got := findWindowsController(adapter.usage.Name, adapter.usage.HardwareID, controllers, map[int]bool{}); got != 0 {
		t.Fatalf("findWindowsController() = %d, want PNP hardware match", got)
	}
}
