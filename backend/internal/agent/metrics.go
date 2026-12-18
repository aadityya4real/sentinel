// Package agent collects host-level infrastructure metrics for Sentinel.
package agent

import "time"

// Metrics is a point-in-time snapshot of host resource usage.
type Metrics struct {
	CPUUsagePercent *float64     `json:"cpu_usage_percent,omitempty"`
	Memory          *MemoryUsage `json:"memory,omitempty"`
	Disks           []DiskUsage  `json:"disks"`
	GPUs            []GPUUsage   `json:"gpus,omitempty"`
	Hostname        string       `json:"hostname"`
	OS              string       `json:"os"`
	UptimeSeconds   uint64       `json:"uptime_seconds"`
	Timestamp       time.Time    `json:"timestamp"`
}

// GPUUsage describes one physical GPU. Sensor values are pointers so unsupported
// readings are omitted from JSON instead of being misreported as zero.
type GPUUsage struct {
	Index              int      `json:"index"`
	DeviceID           string   `json:"device_id"`
	Name               string   `json:"name"`
	Vendor             string   `json:"vendor"`
	Model              string   `json:"model"`
	DeviceType         string   `json:"device_type,omitempty"`
	MemoryType         string   `json:"memory_type,omitempty"`
	UtilizationPercent *float64 `json:"utilization_percent,omitempty"`
	MemoryUsedBytes    *uint64  `json:"memory_used_bytes,omitempty"`
	MemoryTotalBytes   *uint64  `json:"memory_total_bytes,omitempty"`
	TemperatureCelsius *float64 `json:"temperature_celsius,omitempty"`
	PowerWatts         *float64 `json:"power_watts,omitempty"`
	FanSpeedPercent    *float64 `json:"fan_speed_percent,omitempty"`
	HardwareID         string   `json:"-"`
}

// MemoryUsage describes the host's physical memory consumption in bytes.
type MemoryUsage struct {
	TotalBytes     uint64  `json:"total_bytes"`
	UsedBytes      uint64  `json:"used_bytes"`
	UsedPercent    float64 `json:"used_percent"`
	AvailableBytes uint64  `json:"available_bytes"`
}

// DiskUsage describes the consumed capacity of a mounted filesystem.
type DiskUsage struct {
	Path        string  `json:"path"`
	Filesystem  string  `json:"filesystem"`
	TotalBytes  uint64  `json:"total_bytes"`
	UsedBytes   uint64  `json:"used_bytes"`
	UsedPercent float64 `json:"used_percent"`
}
