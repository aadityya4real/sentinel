//go:build (!linux && !windows) || (!amd64 && linux) || (!amd64 && windows)

package agent

import "errors"

func discoverGPUProvider() GPUProvider { return noGPUProvider{} }

func newIntelGPUProvider() (GPUProvider, error) {
	return nil, errors.New("Intel GPU collection is unsupported on this platform")
}
