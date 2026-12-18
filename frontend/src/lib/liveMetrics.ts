import type { HostsPage, Metrics } from '@/types/api';

const HOST_ACTIVE_WINDOW_MS = 30_000;

/**
 * Patch only hosts already present in the authoritative dashboard inventory.
 * WebSocket broadcasts include every ingested host, including hosts excluded
 * from the normal fleet view, so an unknown stream message must not create a
 * new inventory row.
 */
export function updateHostsPageFromMetric(
  page: HostsPage,
  metric: Metrics,
  now = Date.now(),
): HostsPage {
  const timestamp = Date.parse(metric.timestamp);
  if (!Number.isFinite(timestamp)) return page;
  const index = page.hosts.findIndex((host) => host.metrics.hostname === metric.hostname);
  if (index < 0) return page;

  const existing = page.hosts[index];
  const previousTimestamp = Date.parse(existing.metrics.timestamp);
  if (Number.isFinite(previousTimestamp) && timestamp <= previousTimestamp) return page;

  const hosts = page.hosts.slice();
  hosts[index] = {
    ...existing,
    metrics: metric,
    status: timestamp >= now - HOST_ACTIVE_WINDOW_MS ? 'active' : 'stale',
  };
  return { ...page, hosts };
}

/** Append only newer host samples, retaining chronological order and a bounded buffer. */
export function appendLatestMetric(buffer: Metrics[], metric: Metrics, limit: number): Metrics[] {
  const timestamp = Date.parse(metric.timestamp);
  if (!Number.isFinite(timestamp)) return buffer;
  const hostSamples = buffer.filter((sample) => sample.hostname === metric.hostname);
  const latest = hostSamples.reduce<Metrics | undefined>((current, sample) =>
    !current || Date.parse(sample.timestamp) > Date.parse(current.timestamp) ? sample : current, undefined);
  if (latest && Date.parse(latest.timestamp) >= timestamp) return buffer;

  return [...buffer, metric]
    .sort((left, right) => Date.parse(left.timestamp) - Date.parse(right.timestamp))
    .slice(-Math.max(1, limit));
}
