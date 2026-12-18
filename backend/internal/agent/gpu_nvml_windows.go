//go:build windows && amd64

package agent

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

func loadNVML() (nvmlFunctions, func() error, error) {
	candidates := []string{}
	if programFiles := os.Getenv("ProgramW6432"); programFiles != "" {
		candidates = append(candidates, filepath.Join(programFiles, "NVIDIA Corporation", "NVSMI", "nvml.dll"))
	}
	if windowsDir := os.Getenv("WINDIR"); windowsDir != "" {
		candidates = append(candidates, filepath.Join(windowsDir, "System32", "nvml.dll"))
	}
	var handle windows.Handle
	var err error
	for _, candidate := range candidates {
		handle, err = windows.LoadLibrary(candidate)
		if err == nil {
			break
		}
	}
	if err != nil {
		return nvmlFunctions{}, nil, fmt.Errorf("load optional NVIDIA NVML library: %w", err)
	}
	api, err := bindNVML(func(name string) (uintptr, error) {
		address, lookupErr := windows.GetProcAddress(handle, name)
		return address, lookupErr
	})
	if err != nil {
		_ = windows.FreeLibrary(handle)
		return nvmlFunctions{}, nil, err
	}
	return api, func() error { return windows.FreeLibrary(handle) }, nil
}
