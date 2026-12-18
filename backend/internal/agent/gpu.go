package agent

import (
	"context"
	"sort"
)

const intelPCIVendorID = 0x8086

// GPUProvider discovers and samples GPUs supported by the current host.
// An unavailable provider is represented by an empty result, not a collection error.
type GPUProvider interface {
	Collect(ctx context.Context) ([]GPUUsage, error)
	Close() error
}

type noGPUProvider struct{}

func (noGPUProvider) Collect(context.Context) ([]GPUUsage, error) { return []GPUUsage{}, nil }
func (noGPUProvider) Close() error                                { return nil }

type compositeGPUProvider struct{ providers []GPUProvider }

func (p *compositeGPUProvider) Collect(ctx context.Context) ([]GPUUsage, error) {
	var result []GPUUsage
	var firstErr error
	for _, provider := range p.providers {
		gpus, err := provider.Collect(ctx)
		result = append(result, gpus...)
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return normalizeGPUs(result), firstErr
}

func (p *compositeGPUProvider) Close() error {
	var firstErr error
	for _, provider := range p.providers {
		if err := provider.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// normalizeGPUs orders devices by stable ID, rejects duplicate/empty identities,
// and assigns deterministic display indexes for the current inventory.
func normalizeGPUs(gpus []GPUUsage) []GPUUsage {
	ordered := append([]GPUUsage(nil), gpus...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].DeviceID < ordered[j].DeviceID })
	result := make([]GPUUsage, 0, len(ordered))
	seen := make(map[string]struct{}, len(ordered))
	seenHardware := make(map[string]struct{}, len(ordered))
	for _, gpu := range ordered {
		if gpu.DeviceID == "" {
			continue
		}
		if _, exists := seen[gpu.DeviceID]; exists {
			continue
		}
		if gpu.HardwareID != "" {
			if _, exists := seenHardware[gpu.HardwareID]; exists {
				continue
			}
			seenHardware[gpu.HardwareID] = struct{}{}
		}
		seen[gpu.DeviceID] = struct{}{}
		gpu.Index = len(result)
		result = append(result, gpu)
	}
	return result
}

func discoverProvider(factory func() (GPUProvider, error)) GPUProvider {
	provider, err := factory()
	if err != nil || provider == nil {
		return noGPUProvider{}
	}
	return provider
}

func discoverProviders(factories ...func() (GPUProvider, error)) GPUProvider {
	providers := make([]GPUProvider, 0, len(factories))
	for _, factory := range factories {
		provider, err := factory()
		if err != nil || provider == nil {
			if provider != nil {
				_ = provider.Close()
			}
			continue
		}
		providers = append(providers, provider)
	}
	if len(providers) == 0 {
		return noGPUProvider{}
	}
	if len(providers) == 1 {
		return providers[0]
	}
	return &compositeGPUProvider{providers: providers}
}
