import type { DiskUsage, GPUUsage, History, Metrics } from '@/types/api';

export interface ChartPoint {
  timestamp: string;
  value: number;
  detail?: string;
}

export type GPUHistoryField = 'utilization_percent' | 'memory_percent';

export function metricsForHost(
  history: History | undefined,
  hostname: string,
  liveMetrics: Metrics[] = [],
): Metrics[] {
  const hostLiveMetrics = liveMetrics.filter((metric) => metric.hostname === hostname);
  if (hostLiveMetrics.length >= 3) return hostLiveMetrics;
  if (history?.hostname !== hostname) return [];
  return history.metrics.filter((metric) => metric.hostname === hostname);
}

export function metricHistoryPoints(
  metrics: Metrics[],
  field: 'cpu' | 'memory',
): ChartPoint[] {
  return metrics.flatMap((metric) => {
    const value = field === 'cpu' ? metric.cpu_usage_percent : metric.memory?.used_percent;
    return value === undefined || value === null ? [] : [{
      timestamp: new Date(metric.timestamp).toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit' }),
      value,
    }];
  });
}

function normalizeDiskIdentity(disk: DiskUsage): string {
  return `${disk.path.replace(/\\/g, '/').replace(/\/+$/, '').toLowerCase() || '/'}\u0000${disk.filesystem.toLowerCase()}`;
}

export function diskHistoryPoints(metrics: Metrics[], selectedDisk: DiskUsage | undefined, hostname: string): ChartPoint[] {
  if (!selectedDisk) return [];
  const identity = normalizeDiskIdentity(selectedDisk);
  const points: ChartPoint[] = [];
  for (const metric of metrics) {
    const disk = (metric.disks ?? []).find((candidate) => normalizeDiskIdentity(candidate) === identity);
    if (!disk) continue;
    points.push({
      timestamp: new Date(metric.timestamp).toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit' }),
      value: disk.used_percent,
      detail: `${hostname} · ${disk.filesystem} · ${disk.path}`,
    });
  }
  return points;
}

export function gpuDevicesForHosts(hosts: { metrics: Metrics }[]): { hostname: string; gpu: GPUUsage }[] {
  return hosts.flatMap(({ metrics }) => (metrics.gpus ?? []).map((gpu) => ({ hostname: metrics.hostname, gpu })));
}

export function gpuHistoryPoints(metrics: Metrics[], hostname: string, deviceId: string, field: GPUHistoryField): ChartPoint[] {
  const points: ChartPoint[] = [];
  for (const metric of metrics) {
    if (metric.hostname !== hostname) continue;
    const gpu = metric.gpus?.find((candidate) => candidate.device_id === deviceId);
    const value = field === 'utilization_percent'
      ? gpu?.utilization_percent
      : gpu?.memory_used_bytes !== undefined && gpu.memory_total_bytes !== undefined && gpu.memory_total_bytes > 0
        ? gpu.memory_used_bytes / gpu.memory_total_bytes * 100
        : undefined;
    if (value === undefined) continue;
    points.push({
      timestamp: new Date(metric.timestamp).toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit' }),
      value,
    });
  }
  return points;
}
