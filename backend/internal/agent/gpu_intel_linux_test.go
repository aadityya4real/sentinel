//go:build linux && amd64

package agent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLinuxSysfsDetectsUHD630WithoutDriverCounters(t *testing.T) {
	root := t.TempDir()
	sysRoot := filepath.Join(root, "sys")
	pciDevice := filepath.Join(sysRoot, "devices", "pci0000:00", "0000:00:02.0")
	card := filepath.Join(sysRoot, "class", "drm", "card0")
	if err := os.MkdirAll(pciDevice, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(card, 0o755); err != nil {
		t.Fatal(err)
	}
	for path, value := range map[string]string{"vendor": "0x8086\n", "device": "0x3e92\n"} {
		if err := os.WriteFile(filepath.Join(pciDevice, path), []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(pciDevice, filepath.Join(card, "device")); err != nil {
		t.Fatal(err)
	}
	provider, err := newIntelGPUProviderAtSysfs(sysRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer provider.Close()
	gpus, err := provider.Collect(t.Context())
	if err != nil || len(gpus) != 1 {
		t.Fatalf("Collect() = %+v, %v, want one Intel GPU", gpus, err)
	}
	gpu := gpus[0]
	if gpu.DeviceID != "intel:pci:0000:00:02.0" || gpu.Index != 0 || gpu.Name != "Intel UHD Graphics 630" {
		t.Fatalf("UHD 630 identity = %+v", gpu)
	}
	if gpu.DeviceType != "integrated" || gpu.MemoryType != "shared" || gpu.UtilizationPercent != nil || gpu.MemoryUsedBytes != nil || gpu.MemoryTotalBytes != nil {
		t.Fatalf("unsupported i915 readings must remain absent: %+v", gpu)
	}
}

func TestIntelPMUConfigUsesKernelFormatMap(t *testing.T) {
	root := t.TempDir()
	events := filepath.Join(root, "events")
	format := filepath.Join(root, "format")
	if err := os.MkdirAll(events, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(format, 0o755); err != nil {
		t.Fatal(err)
	}
	eventPath := filepath.Join(events, "rcs0-busy")
	if err := os.WriteFile(eventPath, []byte("event=0x29\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(format, "event"), []byte("config:0-7\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	config, err := parseIntelPMUConfig(eventPath, format)
	if err != nil || config != 0x29 {
		t.Fatalf("parseIntelPMUConfig() = %#x, %v; want %#x", config, err, uint64(0x29))
	}
}
