//go:build linux && amd64

package agent

import "github.com/ebitengine/purego"

func loadNVML() (nvmlFunctions, func() error, error) {
	var handle uintptr
	var err error
	for _, name := range []string{"libnvidia-ml.so.1", "libnvidia-ml.so"} {
		handle, err = purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err == nil {
			break
		}
	}
	if err != nil {
		return nvmlFunctions{}, nil, err
	}
	api, err := bindNVML(func(name string) (uintptr, error) { return purego.Dlsym(handle, name) })
	if err != nil {
		_ = purego.Dlclose(handle)
		return nvmlFunctions{}, nil, err
	}
	return api, func() error { return purego.Dlclose(handle) }, nil
}
