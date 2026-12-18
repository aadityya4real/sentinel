//go:build windows && amd64

package agent

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/yusufpapurcu/wmi"
	"golang.org/x/sys/windows"
)

type dxgiGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type dxgiLUID struct {
	LowPart  uint32
	HighPart int32
}

type dxgiAdapterDesc1 struct {
	Description           [128]uint16
	VendorID              uint32
	DeviceID              uint32
	SubSysID              uint32
	Revision              uint32
	DedicatedVideoMemory  uintptr
	DedicatedSystemMemory uintptr
	SharedSystemMemory    uintptr
	AdapterLUID           dxgiLUID
	Flags                 uint32
}

type windowsGPUAdapter struct {
	usage     GPUUsage
	luid      string
	shared    uint64
	dedicated uint64
}

type intelWindowsGPUProvider struct{ adapters []windowsGPUAdapter }

type windowsVideoController struct {
	Name                 string
	PNPDeviceID          string
	AdapterCompatibility string
}

type windowsGPUEngineCounter struct {
	Name                  string
	UtilizationPercentage uint64
}

type windowsGPUAdapterMemoryCounter struct {
	Name           string
	SharedUsage    uint64
	DedicatedUsage uint64
}

var (
	pnpPCIIdentity  = regexp.MustCompile(`(?i)VEN_([0-9A-F]{4})&DEV_([0-9A-F]{4})(?:&SUBSYS_([0-9A-F]{8}))?(?:&REV_([0-9A-F]{2}))?`)
	performanceLUID = regexp.MustCompile(`(?i)luid_0x([0-9a-f]+)_0x([0-9a-f]+)`)
	engineType      = regexp.MustCompile(`(?i)engtype_([^_]+)`)
)

var windowsIntegratedIntelGPUDeviceIDs = map[uint32]struct{}{
	0x3e91: {}, 0x3e92: {}, 0x3e98: {}, 0x3e9b: {}, 0x9bc5: {}, 0x9bc8: {},
}

func newIntelGPUProvider() (GPUProvider, error) {
	adapters, err := enumerateIntelDXGIAdapters()
	if err != nil {
		return nil, err
	}
	if len(adapters) == 0 {
		return nil, fmt.Errorf("DXGI found no Intel graphics adapters")
	}

	var controllers []windowsVideoController
	_ = wmi.Query("SELECT Name, PNPDeviceID, AdapterCompatibility FROM Win32_VideoController", &controllers)
	usedControllers := make(map[int]bool)
	for index := range adapters {
		adapter := &adapters[index]
		controllerIndex := findWindowsController(adapter.usage.Name, adapter.usage.HardwareID, controllers, usedControllers)
		if controllerIndex >= 0 {
			controller := controllers[controllerIndex]
			usedControllers[controllerIndex] = true
			if strings.TrimSpace(controller.Name) != "" {
				adapter.usage.Name = strings.TrimSpace(controller.Name)
				adapter.usage.Model = adapter.usage.Name
			}
			if strings.TrimSpace(controller.PNPDeviceID) != "" {
				pnpID := strings.ToLower(strings.TrimSpace(controller.PNPDeviceID))
				adapter.usage.DeviceID = "intel:" + pnpID
				adapter.usage.HardwareID = "pci:" + pnpID
			}
		}
	}
	return &intelWindowsGPUProvider{adapters: adapters}, nil
}

func findWindowsController(name, hardwareID string, controllers []windowsVideoController, used map[int]bool) int {
	identity := pnpPCIIdentity.FindStringSubmatch(hardwareID)
	for index, controller := range controllers {
		if used[index] || !strings.Contains(strings.ToUpper(controller.PNPDeviceID), "VEN_8086") {
			continue
		}
		if identity != nil {
			candidate := pnpPCIIdentity.FindStringSubmatch(controller.PNPDeviceID)
			if candidate != nil && strings.EqualFold(identity[1], candidate[1]) && strings.EqualFold(identity[2], candidate[2]) && (identity[3] == "" || strings.EqualFold(identity[3], candidate[3])) {
				return index
			}
		}
		if strings.EqualFold(strings.TrimSpace(controller.Name), strings.TrimSpace(name)) {
			return index
		}
	}
	return -1
}

func enumerateIntelDXGIAdapters() ([]windowsGPUAdapter, error) {
	dll, err := windows.LoadLibraryEx("dxgi.dll", 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	if err != nil {
		return nil, fmt.Errorf("load Windows DXGI: %w", err)
	}
	defer windows.FreeLibrary(dll)
	address, err := windows.GetProcAddress(dll, "CreateDXGIFactory1")
	if err != nil {
		return nil, fmt.Errorf("locate CreateDXGIFactory1: %w", err)
	}
	var createFactory func(*dxgiGUID, *uintptr) int32
	purego.RegisterFunc(&createFactory, address)
	factoryIID := dxgiGUID{Data1: 0x770aae78, Data2: 0xf26f, Data3: 0x4dba, Data4: [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87}}
	var factory uintptr
	if result := createFactory(&factoryIID, &factory); result < 0 || factory == 0 {
		return nil, fmt.Errorf("CreateDXGIFactory1 failed with HRESULT 0x%08x", uint32(result))
	}
	defer releaseCOM(factory)

	result := make([]windowsGPUAdapter, 0, 2)
	for index := uint32(0); ; index++ {
		var adapter uintptr
		hresult, _, _ := purego.SyscallN(comMethod(factory, 12), factory, uintptr(index), uintptr(unsafe.Pointer(&adapter)))
		if uint32(hresult) == 0x887a0002 { // DXGI_ERROR_NOT_FOUND
			break
		}
		if int32(hresult) < 0 || adapter == 0 {
			break
		}
		var desc dxgiAdapterDesc1
		descResult, _, _ := purego.SyscallN(comMethod(adapter, 10), adapter, uintptr(unsafe.Pointer(&desc)))
		if int32(descResult) >= 0 && desc.VendorID == intelPCIVendorID {
			result = append(result, windowsGPUAdapterFromDesc(desc))
		}
		releaseCOM(adapter)
	}
	return result, nil
}

func windowsGPUAdapterFromDesc(desc dxgiAdapterDesc1) windowsGPUAdapter {
	name := decodeUTF16(desc.Description[:])
	if name == "" {
		name = fmt.Sprintf("Intel Graphics (%04x)", desc.DeviceID)
	}
	hardwareID := fmt.Sprintf("PCI\\VEN_8086&DEV_%04X&SUBSYS_%08X&REV_%02X", desc.DeviceID, desc.SubSysID, desc.Revision)
	luid := fmt.Sprintf("luid_0x%08x_0x%08x", uint32(desc.AdapterLUID.HighPart), desc.AdapterLUID.LowPart)
	deviceID := fmt.Sprintf("intel:pci:8086:%04x:%08x:%02x:%s", desc.DeviceID, desc.SubSysID, desc.Revision, luid)
	deviceType, memoryType := "unknown", ""
	var memoryTotal *uint64
	if _, integrated := windowsIntegratedIntelGPUDeviceIDs[desc.DeviceID]; integrated {
		deviceType, memoryType = "integrated", "shared"
		if desc.SharedSystemMemory > 0 {
			total := uint64(desc.SharedSystemMemory)
			memoryTotal = &total
		}
	} else if desc.DedicatedVideoMemory > 0 {
		deviceType, memoryType = "discrete", "dedicated"
		total := uint64(desc.DedicatedVideoMemory)
		memoryTotal = &total
	} else if desc.SharedSystemMemory > 0 {
		deviceType, memoryType = "integrated", "shared"
		total := uint64(desc.SharedSystemMemory)
		memoryTotal = &total
	}
	return windowsGPUAdapter{
		usage: GPUUsage{
			DeviceID: deviceID, HardwareID: strings.ToLower(hardwareID), Name: name, Vendor: "intel", Model: name,
			DeviceType: deviceType, MemoryType: memoryType, MemoryTotalBytes: memoryTotal,
		},
		luid: luid, shared: uint64(desc.SharedSystemMemory), dedicated: uint64(desc.DedicatedVideoMemory),
	}
}

func (p *intelWindowsGPUProvider) Collect(ctx context.Context) ([]GPUUsage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	engines := make([]windowsGPUEngineCounter, 0)
	_ = wmi.Query("SELECT Name, UtilizationPercentage FROM Win32_PerfFormattedData_GPUPerformanceCounters_GPUEngine", &engines)
	memory := make([]windowsGPUAdapterMemoryCounter, 0)
	_ = wmi.Query("SELECT Name, SharedUsage, DedicatedUsage FROM Win32_PerfFormattedData_GPUPerformanceCounters_GPUAdapterMemory", &memory)
	engineSums := make(map[string]map[string]float64)
	for _, counter := range engines {
		luid := parsePerformanceLUID(counter.Name)
		kind := engineType.FindStringSubmatch(counter.Name)
		if luid == "" || kind == nil {
			continue
		}
		if engineSums[luid] == nil {
			engineSums[luid] = make(map[string]float64)
		}
		engineSums[luid][strings.ToLower(kind[1])] += float64(counter.UtilizationPercentage)
	}
	memoryByLUID := make(map[string]windowsGPUAdapterMemoryCounter)
	for _, counter := range memory {
		if luid := parsePerformanceLUID(counter.Name); luid != "" {
			memoryByLUID[luid] = counter
		}
	}

	result := make([]GPUUsage, 0, len(p.adapters))
	for _, adapter := range p.adapters {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		gpu := adapter.usage
		var maxEngine float64
		for _, utilization := range engineSums[adapter.luid] {
			if utilization > maxEngine {
				maxEngine = utilization
			}
		}
		if maxEngine >= 0 && maxEngine <= 100 && len(engineSums[adapter.luid]) > 0 {
			gpu.UtilizationPercent = &maxEngine
		}
		if counter, ok := memoryByLUID[adapter.luid]; ok {
			switch gpu.MemoryType {
			case "shared":
				if adapter.shared > 0 && counter.SharedUsage <= adapter.shared {
					used, total := counter.SharedUsage, adapter.shared
					gpu.MemoryUsedBytes, gpu.MemoryTotalBytes = &used, &total
				}
			case "dedicated":
				if adapter.dedicated > 0 && counter.DedicatedUsage <= adapter.dedicated {
					used, total := counter.DedicatedUsage, adapter.dedicated
					gpu.MemoryUsedBytes, gpu.MemoryTotalBytes = &used, &total
				}
			}
		}
		result = append(result, gpu)
	}
	return normalizeGPUs(result), nil
}

func (*intelWindowsGPUProvider) Close() error { return nil }

func parsePerformanceLUID(name string) string {
	match := performanceLUID.FindStringSubmatch(name)
	if match == nil {
		return ""
	}
	high, highErr := strconv.ParseUint(match[1], 16, 32)
	low, lowErr := strconv.ParseUint(match[2], 16, 32)
	if highErr != nil || lowErr != nil {
		return ""
	}
	return fmt.Sprintf("luid_0x%08x_0x%08x", uint32(high), uint32(low))
}

func decodeUTF16(value []uint16) string {
	for index, character := range value {
		if character == 0 {
			value = value[:index]
			break
		}
	}
	return strings.TrimSpace(string(utf16.Decode(value)))
}

func comMethod(object uintptr, index int) uintptr {
	vtable := *(*uintptr)(unsafe.Pointer(object))
	return (*[16]uintptr)(unsafe.Pointer(vtable))[index]
}

func releaseCOM(object uintptr) {
	if object != 0 {
		_, _, _ = purego.SyscallN(comMethod(object, 2), object)
	}
}
