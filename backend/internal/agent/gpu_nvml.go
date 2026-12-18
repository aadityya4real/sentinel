//go:build amd64 && (linux || windows)

package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ebitengine/purego"
)

const nvmlSuccess int32 = 0

type nvmlDeviceHandle uintptr
type nvmlReturn int32

type nvmlUtilization struct{ GPU, Memory uint32 }
type nvmlMemoryInfo struct{ Total, Free, Used uint64 }

type nvmlFunctions struct {
	init          func() nvmlReturn
	shutdown      func() nvmlReturn
	deviceCount   func(*uint32) nvmlReturn
	deviceByIndex func(uint32, *nvmlDeviceHandle) nvmlReturn
	deviceUUID    func(nvmlDeviceHandle, *byte, uint32) nvmlReturn
	deviceName    func(nvmlDeviceHandle, *byte, uint32) nvmlReturn
	utilization   func(nvmlDeviceHandle, *nvmlUtilization) nvmlReturn
	memory        func(nvmlDeviceHandle, *nvmlMemoryInfo) nvmlReturn
	temperature   func(nvmlDeviceHandle, uint32, *uint32) nvmlReturn
	power         func(nvmlDeviceHandle, *uint32) nvmlReturn
	fan           func(nvmlDeviceHandle, *uint32) nvmlReturn
}

type nvmlDevice struct {
	handle nvmlDeviceHandle
	id     string
	name   string
}

type nvmlProvider struct {
	api      nvmlFunctions
	devices  []nvmlDevice
	closeLib func() error
	closed   bool
}

func discoverGPUProvider() GPUProvider {
	return discoverProviders(newNVMLProvider, newIntelGPUProvider)
}

func newNVMLProvider() (GPUProvider, error) {
	api, closeLib, err := loadNVML()
	if err != nil {
		return nil, err
	}
	if api.init() != nvmlReturn(nvmlSuccess) {
		_ = closeLib()
		return nil, errors.New("NVML initialization failed")
	}
	provider := &nvmlProvider{api: api, closeLib: closeLib}
	var count uint32
	if api.deviceCount(&count) != nvmlReturn(nvmlSuccess) {
		_ = api.shutdown()
		_ = closeLib()
		return nil, errors.New("NVML device enumeration failed")
	}
	for index := uint32(0); index < count; index++ {
		var handle nvmlDeviceHandle
		if api.deviceByIndex(index, &handle) != nvmlReturn(nvmlSuccess) {
			continue
		}
		id, idOK := nvmlString(func(buffer *byte, size uint32) nvmlReturn { return api.deviceUUID(handle, buffer, size) })
		name, nameOK := nvmlString(func(buffer *byte, size uint32) nvmlReturn { return api.deviceName(handle, buffer, size) })
		if idOK && nameOK && id != "" && name != "" {
			provider.devices = append(provider.devices, nvmlDevice{handle: handle, id: id, name: name})
		}
	}
	if len(provider.devices) == 0 {
		_ = provider.Close()
		return nil, errors.New("NVML found no devices with stable identities")
	}
	return provider, nil
}

func nvmlString(read func(*byte, uint32) nvmlReturn) (string, bool) {
	buffer := make([]byte, 128)
	if read(&buffer[0], uint32(len(buffer))) != nvmlReturn(nvmlSuccess) {
		return "", false
	}
	if end := strings.IndexByte(string(buffer), 0); end >= 0 {
		buffer = buffer[:end]
	}
	return strings.TrimSpace(string(buffer)), true
}

func (p *nvmlProvider) Collect(ctx context.Context) ([]GPUUsage, error) {
	if p.closed {
		return nil, errors.New("NVML provider is closed")
	}
	devices := append([]nvmlDevice(nil), p.devices...)
	result := make([]GPUUsage, 0, len(devices))
	for _, device := range devices {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		gpu := GPUUsage{DeviceID: "nvidia:" + device.id, Name: device.name, Vendor: "nvidia", Model: device.name, DeviceType: "discrete", MemoryType: "dedicated"}
		var utilization nvmlUtilization
		if p.api.utilization != nil && p.api.utilization(device.handle, &utilization) == nvmlReturn(nvmlSuccess) && utilization.GPU <= 100 {
			value := float64(utilization.GPU)
			gpu.UtilizationPercent = &value
		}
		var memory nvmlMemoryInfo
		if p.api.memory != nil && p.api.memory(device.handle, &memory) == nvmlReturn(nvmlSuccess) && memory.Total > 0 && memory.Used <= memory.Total {
			used, total := memory.Used, memory.Total
			gpu.MemoryUsedBytes, gpu.MemoryTotalBytes = &used, &total
		}
		var value uint32
		if p.api.temperature != nil && p.api.temperature(device.handle, 0, &value) == nvmlReturn(nvmlSuccess) && value <= 200 {
			temperature := float64(value)
			gpu.TemperatureCelsius = &temperature
		}
		if p.api.power != nil && p.api.power(device.handle, &value) == nvmlReturn(nvmlSuccess) {
			watts := float64(value) / 1000
			gpu.PowerWatts = &watts
		}
		if p.api.fan != nil && p.api.fan(device.handle, &value) == nvmlReturn(nvmlSuccess) && value <= 100 {
			fan := float64(value)
			gpu.FanSpeedPercent = &fan
		}
		result = append(result, gpu)
	}
	return normalizeGPUs(result), nil
}

func (p *nvmlProvider) Close() error {
	if p.closed {
		return nil
	}
	p.closed = true
	shutdownErr := error(nil)
	if result := p.api.shutdown(); result != nvmlReturn(nvmlSuccess) {
		shutdownErr = fmt.Errorf("NVML shutdown returned status %d", result)
	}
	return errors.Join(shutdownErr, p.closeLib())
}

func bindNVML(lookup func(string) (uintptr, error)) (nvmlFunctions, error) {
	var api nvmlFunctions
	bind := func(target any, names ...string) error {
		var last error
		for _, name := range names {
			address, err := lookup(name)
			if err == nil {
				purego.RegisterFunc(target, address)
				return nil
			}
			last = err
		}
		return last
	}
	bindings := []struct {
		target any
		names  []string
	}{
		{&api.init, []string{"nvmlInit_v2", "nvmlInit"}},
		{&api.shutdown, []string{"nvmlShutdown"}},
		{&api.deviceCount, []string{"nvmlDeviceGetCount_v2", "nvmlDeviceGetCount"}},
		{&api.deviceByIndex, []string{"nvmlDeviceGetHandleByIndex_v2", "nvmlDeviceGetHandleByIndex"}},
		{&api.deviceUUID, []string{"nvmlDeviceGetUUID"}},
		{&api.deviceName, []string{"nvmlDeviceGetName"}},
	}
	for _, binding := range bindings {
		if err := bind(binding.target, binding.names...); err != nil {
			return nvmlFunctions{}, fmt.Errorf("load NVML symbol %s: %w", binding.names[0], err)
		}
	}
	optionalBindings := []struct {
		target any
		name   string
	}{
		{&api.utilization, "nvmlDeviceGetUtilizationRates"},
		{&api.memory, "nvmlDeviceGetMemoryInfo"},
		{&api.temperature, "nvmlDeviceGetTemperature"},
		{&api.power, "nvmlDeviceGetPowerUsage"},
		{&api.fan, "nvmlDeviceGetFanSpeed"},
	}
	for _, binding := range optionalBindings {
		_ = bind(binding.target, binding.name)
	}
	return api, nil
}
