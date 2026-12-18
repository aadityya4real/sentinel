export interface HealthResponse {
  status: 'healthy' | 'unhealthy';
  database: 'connected' | 'disconnected';
  redis: 'connected' | 'disconnected';
  uptime: string;
  version: string;
}

export interface DiskUsage {
  path: string;
  filesystem: string;
  total_bytes: number;
  used_bytes: number;
  used_percent: number;
}

export interface MemoryUsage {
  total_bytes: number;
  used_bytes: number;
  used_percent: number;
  available_bytes: number;
}

export interface Metrics {
  cpu_usage_percent?: number | null;
  memory?: MemoryUsage | null;
  disks?: DiskUsage[] | null;
  gpus?: GPUUsage[];
  hostname: string;
  os: string;
  uptime_seconds: number;
  timestamp: string;
}

export interface GPUUsage {
  index: number;
  device_id: string;
  name: string;
  vendor: string;
  model: string;
  device_type?: 'integrated' | 'discrete' | 'unknown';
  memory_type?: 'shared' | 'dedicated';
  utilization_percent?: number;
  memory_used_bytes?: number;
  memory_total_bytes?: number;
  temperature_celsius?: number;
  power_watts?: number;
  fan_speed_percent?: number;
}

export interface Overview {
  total_hosts: number;
  active_hosts: number;
  active_within_seconds: number;
  average_cpu_usage_percent?: number | null;
  average_memory_usage_percent?: number | null;
  latest_metric_at?: string;
}

export interface HostSnapshot {
  metrics: Metrics;
  status: 'active' | 'stale';
}

export interface HostsPage {
  hosts: HostSnapshot[];
  limit: number;
}

export interface History {
  hostname: string;
  from: string;
  to: string;
  metrics: Metrics[];
  limit: number;
}

export interface Event {
  id: number;
  key: string;
  type: string;
  subject_type: string;
  subject_id: string;
  occurred_at: string;
  recorded_at: string;
  payload: unknown;
}

export interface Timeline {
  hostname: string;
  from: string;
  to: string;
  events: Event[];
  limit: number;
  next_cursor?: string;
}

export interface Snapshot {
  hostname: string;
  requested_at: string;
  observed_at: string;
  event_id: number;
  metrics: Metrics;
}

export interface Evidence {
  event_id: number;
  observation: string;
}

export interface Analysis {
  hostname: string;
  from: string;
  to: string;
  analyzed_event_count: number;
  summary: string;
  severity: string;
  probable_causes: string[];
  evidence: Evidence[];
  recommended_actions: string[];
  confidence: number;
}

export interface IncidentRequest {
  hostname: string;
  from: string;
  to: string;
  event_limit: number;
}

export interface ApiError {
  error: {
    code: string;
    message: string;
  };
}

/** Sparkline data point */
export interface SparklinePoint {
  x: string;
  y: number;
}

/** Sortable host column keys */
export type HostSortKey = 'hostname' | 'cpu_usage_percent' | 'memory.used_percent' | 'status';
