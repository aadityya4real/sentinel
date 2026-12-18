//go:build linux && amd64

package agent

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

type linuxIntelAdapter struct {
	usage  GPUUsage
	device string
	pmu    []*linuxIntelEngineCounter
}

type linuxIntelGPUProvider struct {
	adapters []linuxIntelAdapter
	closed   bool
}

type linuxPerfEventAttr struct {
	Type         uint32
	Size         uint32
	Config       uint64
	Sample       uint64
	SampleType   uint64
	ReadFormat   uint64
	Flags        uint64
	WakeupEvents uint32
	BPType       uint32
	Config1      uint64
	Config2      uint64
}

type linuxIntelEngineCounter struct {
	file           *os.File
	previousValue  uint64
	previousEnable uint64
	previousRun    uint64
	seeded         bool
}

var uhd630DeviceIDs = map[uint16]struct{}{
	0x3e91: {}, 0x3e92: {}, 0x3e98: {}, 0x3e9b: {}, 0x9bc5: {}, 0x9bc8: {},
}

func newIntelGPUProvider() (GPUProvider, error) { return newIntelGPUProviderAtSysfs("/sys") }

func newIntelGPUProviderAtSysfs(sysRoot string) (GPUProvider, error) {
	cards, err := filepath.Glob(filepath.Join(sysRoot, "class", "drm", "card[0-9]*"))
	if err != nil {
		return nil, err
	}
	provider := &linuxIntelGPUProvider{}
	for _, card := range cards {
		if !isDRMCard(filepath.Base(card)) {
			continue
		}
		devicePath, err := filepath.EvalSymlinks(filepath.Join(card, "device"))
		if err != nil {
			continue
		}
		vendor, err := readPCIHex(filepath.Join(devicePath, "vendor"))
		if err != nil || vendor != intelPCIVendorID {
			continue
		}
		deviceID, err := readPCIHex(filepath.Join(devicePath, "device"))
		if err != nil {
			continue
		}
		bdf := strings.ToLower(filepath.Base(devicePath))
		if !isPCIAddress(bdf) {
			continue
		}
		name := intelLinuxModel(uint16(deviceID))
		deviceType, memoryType := "unknown", ""
		if _, integrated := uhd630DeviceIDs[uint16(deviceID)]; integrated {
			deviceType, memoryType = "integrated", "shared"
		}
		usage := GPUUsage{
			DeviceID: "intel:pci:" + bdf, HardwareID: "pci:" + bdf,
			Name: name, Model: name, Vendor: "intel", DeviceType: deviceType, MemoryType: memoryType,
		}
		provider.adapters = append(provider.adapters, linuxIntelAdapter{usage: usage, device: devicePath})
	}
	if len(provider.adapters) == 0 {
		return nil, errors.New("i915 DRM sysfs found no Intel graphics adapters")
	}
	provider.attachPMUCounters(sysRoot)
	return provider, nil
}

func (p *linuxIntelGPUProvider) attachPMUCounters(sysRoot string) {
	pmuRoot := filepath.Join(sysRoot, "bus", "event_source", "devices")
	paths, _ := filepath.Glob(filepath.Join(pmuRoot, "i915*"))
	for index := range p.adapters {
		adapter := &p.adapters[index]
		bdfKey := normalizePCIKey(filepath.Base(adapter.device))
		var selected string
		for _, path := range paths {
			name := filepath.Base(path)
			if strings.Contains(normalizePCIKey(name), bdfKey) {
				selected = path
				break
			}
		}
		if selected == "" && len(p.adapters) == 1 {
			for _, path := range paths {
				if filepath.Base(path) == "i915" {
					selected = path
					break
				}
			}
		}
		if selected == "" {
			continue
		}
		pmuType, err := readDecimal(filepath.Join(selected, "type"))
		if err != nil || pmuType > math.MaxUint32 {
			continue
		}
		events, _ := filepath.Glob(filepath.Join(selected, "events", "*-busy"))
		for _, eventPath := range events {
			config, err := parseIntelPMUConfig(eventPath, filepath.Join(selected, "format"))
			if err != nil {
				continue
			}
			fd, err := openLinuxPerfEvent(uint32(pmuType), config)
			if err == nil {
				adapter.pmu = append(adapter.pmu, &linuxIntelEngineCounter{file: os.NewFile(uintptr(fd), filepath.Base(eventPath))})
			}
		}
	}
}

func parseIntelPMUConfig(eventPath, formatDir string) (uint64, error) {
	contents, err := os.ReadFile(eventPath)
	if err != nil {
		return 0, err
	}
	var config uint64
	for _, field := range strings.Split(strings.TrimSpace(string(contents)), ",") {
		parts := strings.SplitN(strings.TrimSpace(field), "=", 2)
		if len(parts) != 2 {
			continue
		}
		value, err := strconv.ParseUint(strings.TrimSpace(parts[1]), 0, 64)
		if err != nil {
			continue
		}
		layout, err := os.ReadFile(filepath.Join(formatDir, parts[0]))
		if err != nil {
			continue
		}
		sections := strings.SplitN(strings.TrimSpace(string(layout)), ":", 2)
		if len(sections) != 2 || sections[0] != "config" {
			continue
		}
		for _, bitRange := range strings.Split(sections[1], ",") {
			bounds := strings.SplitN(bitRange, "-", 2)
			low, lowErr := strconv.Atoi(bounds[0])
			high := low
			if len(bounds) == 2 {
				high, _ = strconv.Atoi(bounds[1])
			}
			if lowErr != nil || low < 0 || high < low || high > 63 {
				continue
			}
			mask := uint64(1)<<uint(high-low+1) - 1
			config |= (value & mask) << uint(low)
		}
	}
	if config == 0 {
		return 0, errors.New("Intel GPU PMU event has no usable config")
	}
	return config, nil
}

func openLinuxPerfEvent(pmuType uint32, config uint64) (int, error) {
	attr := linuxPerfEventAttr{
		Type: pmuType, Size: uint32(unsafeSizeofPerfEventAttr), Config: config,
		ReadFormat: 1 | 2, // PERF_FORMAT_TOTAL_TIME_ENABLED | PERF_FORMAT_TOTAL_TIME_RUNNING
	}
	fd, _, errno := syscall.Syscall6(298, uintptr(unsafe.Pointer(&attr)), ^uintptr(0), 0, ^uintptr(0), 0, 0) // perf_event_open on amd64
	if errno != 0 {
		return -1, errno
	}
	return int(fd), nil
}

const unsafeSizeofPerfEventAttr = 72

func (p *linuxIntelGPUProvider) Collect(ctx context.Context) ([]GPUUsage, error) {
	if p.closed {
		return nil, errors.New("Intel GPU provider is closed")
	}
	result := make([]GPUUsage, 0, len(p.adapters))
	for index := range p.adapters {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		adapter := &p.adapters[index]
		gpu := adapter.usage
		var maxBusy float64
		sampled := false
		for _, counter := range adapter.pmu {
			if utilization, ok := counter.sample(); ok {
				sampled = true
				if utilization > maxBusy {
					maxBusy = utilization
				}
			}
		}
		if sampled && maxBusy >= 0 && maxBusy <= 100 {
			gpu.UtilizationPercent = &maxBusy
		}
		collectIntelHwmon(adapter.device, &gpu)
		result = append(result, gpu)
	}
	return normalizeGPUs(result), nil
}

func (c *linuxIntelEngineCounter) sample() (float64, bool) {
	var buffer [24]byte
	if _, err := c.file.Read(buffer[:]); err != nil {
		return 0, false
	}
	value := binary.NativeEndian.Uint64(buffer[0:8])
	enabled := binary.NativeEndian.Uint64(buffer[8:16])
	running := binary.NativeEndian.Uint64(buffer[16:24])
	if running == 0 || enabled == 0 {
		return 0, false
	}
	if !c.seeded {
		c.previousValue, c.previousEnable, c.previousRun, c.seeded = value, enabled, running, true
		return 0, false
	}
	if value < c.previousValue || enabled <= c.previousEnable || running < c.previousRun {
		c.previousValue, c.previousEnable, c.previousRun = value, enabled, running
		return 0, false
	}
	deltaEnabled, deltaRunning := enabled-c.previousEnable, running-c.previousRun
	deltaValue := value - c.previousValue
	c.previousValue, c.previousEnable, c.previousRun = value, enabled, running
	if deltaEnabled == 0 || deltaRunning == 0 {
		return 0, false
	}
	if deltaEnabled > deltaRunning {
		deltaValue = uint64(float64(deltaValue) * float64(deltaEnabled) / float64(deltaRunning))
	}
	percent := float64(deltaValue) / float64(deltaEnabled) * 100
	return percent, percent >= 0 && percent <= 100 && !math.IsNaN(percent) && !math.IsInf(percent, 0)
}

func collectIntelHwmon(devicePath string, gpu *GPUUsage) {
	hwmonDirs, _ := filepath.Glob(filepath.Join(devicePath, "hwmon", "hwmon*"))
	for _, hwmon := range hwmonDirs {
		if gpu.TemperatureCelsius == nil {
			files, _ := filepath.Glob(filepath.Join(hwmon, "temp*_input"))
			for _, file := range files {
				value, err := readSignedDecimal(file)
				if err == nil && value >= -100000 && value <= 300000 {
					temperature := float64(value) / 1000
					gpu.TemperatureCelsius = &temperature
					break
				}
			}
		}
		if gpu.PowerWatts == nil {
			files, _ := filepath.Glob(filepath.Join(hwmon, "power*_input"))
			for _, file := range files {
				value, err := readDecimal(file)
				if err == nil && value <= math.MaxInt64 {
					watts := float64(value) / 1_000_000
					if watts >= 0 && watts <= 1_000_000 {
						gpu.PowerWatts = &watts
						break
					}
				}
			}
		}
	}
}

func (p *linuxIntelGPUProvider) Close() error {
	if p.closed {
		return nil
	}
	p.closed = true
	var firstErr error
	for _, adapter := range p.adapters {
		for _, counter := range adapter.pmu {
			if err := counter.file.Close(); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

func isDRMCard(name string) bool {
	if !strings.HasPrefix(name, "card") || len(name) == 4 {
		return false
	}
	_, err := strconv.Atoi(name[4:])
	return err == nil
}

func isPCIAddress(value string) bool {
	if len(value) != 12 || value[4] != ':' || value[7] != ':' || value[10] != '.' {
		return false
	}
	_, err := strconv.ParseUint(value[:4]+value[5:7]+value[8:10]+value[11:], 16, 32)
	return err == nil
}

func normalizePCIKey(value string) string {
	return strings.NewReplacer(":", "", ".", "", "_", "").Replace(strings.ToLower(value))
}

func readPCIHex(path string) (uint64, error) {
	value, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.ParseUint(strings.TrimSpace(string(value)), 0, 32)
}

func readDecimal(path string) (uint64, error) {
	value, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.ParseUint(strings.TrimSpace(string(value)), 10, 64)
}

func readSignedDecimal(path string) (int64, error) {
	value, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(strings.TrimSpace(string(value)), 10, 64)
}

func intelLinuxModel(deviceID uint16) string {
	if _, ok := uhd630DeviceIDs[deviceID]; ok {
		return "Intel UHD Graphics 630"
	}
	return fmt.Sprintf("Intel Graphics (8086:%04x)", deviceID)
}
