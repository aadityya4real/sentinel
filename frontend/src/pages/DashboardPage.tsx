import { useMemo } from 'react';
import { motion } from 'framer-motion';
import { Cpu, MemoryStick, Server, Activity, AlertTriangle, Wifi, ArrowUpRight } from 'lucide-react';
import { Link } from 'react-router-dom';
import { useOverview, useHosts, useHistories } from '@/services/api/dashboard';
import { useEvents } from '@/services/api/events';
import { getRefreshInterval } from '@/services/api/refresh';
import { useMetricStream } from '@/hooks/useMetricStream';
import { MetricCard } from '@/components/dashboard/MetricCard';
import { InfChart } from '@/components/dashboard/InfChart';
import { RecentEventsTimeline } from '@/components/dashboard/RecentEventsTimeline';
import { HostTable } from '@/components/dashboard/HostTable';
import { StreamStatusBadge } from '@/components/dashboard/StreamStatusBadge';
import { selectPrimaryDisk } from '@/lib/disk';
import { formatBytes } from '@/lib/format';
import { diskHistoryPoints, gpuDevicesForHosts, metricHistoryPoints, metricsForHost } from '@/lib/dashboardHistory';
import { gpuDeviceTypeLabel, gpuMemoryTypeLabel } from '@/lib/gpuLabels';

/* ── helpers ─────────────────────────────────────────── */

/* ── page ────────────────────────────────────────────── */

export default function DashboardPage() {
  const { data: overview, isLoading: oLoading, isError: oError, error: oErr, refetch: refetchOverview } = useOverview();
  const { data: hostsData, isLoading: hLoading, isError: hError, error: hErr, refetch: refetchHosts } = useHosts();
  const { data: eventData, isLoading: eLoading, isError: eError, error: eErr, refetch: refetchEvents } = useEvents(20);
  const { state: wsState, attempts, buffer } = useMetricStream();
  const events = eventData?.events ?? [];

  const connected = wsState === 'connected';
  const hosts = hostsData?.hosts ?? [];
  const gpuDevices = gpuDevicesForHosts(hosts);
  const loading = oLoading || hLoading;
  const anyError = oError || hError || eError;
  const historyRefreshInterval = connected || wsState === 'mock' ? false : getRefreshInterval();

  const chartHosts = hosts.slice(0, 4);
  const historyQueries = useHistories(chartHosts.map((host) => host.metrics.hostname), 100, historyRefreshInterval);
  const hostCharts = useMemo(() => chartHosts.map((host, index) => {
    const hostname = host.metrics.hostname;
    const history = historyQueries[index]?.data;
    const liveMetrics = connected ? buffer.filter((metric) => metric.hostname === hostname) : [];
    const metrics = metricsForHost(history, hostname, liveMetrics);
    const disk = selectPrimaryDisk(host.metrics.disks ?? []);
    return {
      hostname,
      status: host.status,
      cpu: metricHistoryPoints(metrics, 'cpu'),
      memory: metricHistoryPoints(metrics, 'memory'),
      disk: diskHistoryPoints(metrics, disk, hostname),
      diskLabel: disk ? `${disk.filesystem} · ${disk.path}` : 'No selected filesystem',
      loading: historyQueries[index]?.isLoading ?? false,
      error: historyQueries[index]?.isError ?? false,
    };
  }), [chartHosts, historyQueries, buffer, connected]);
  /* ── card values ── */
  const activeCount = hosts.filter((h) => h.status === 'active').length;
  const staleCount = hosts.filter((h) => h.status === 'stale').length;
  const totalCount = overview?.total_hosts ?? hosts.length;
  const cpuValues = hosts.flatMap((host) => host.metrics.cpu_usage_percent == null ? [] : [host.metrics.cpu_usage_percent]);
  const memoryValues = hosts.flatMap((host) => host.metrics.memory?.used_percent == null ? [] : [host.metrics.memory.used_percent]);
  const cpuAverage = overview?.average_cpu_usage_percent ?? (cpuValues.length ? cpuValues.reduce((sum, value) => sum + value, 0) / cpuValues.length : undefined);
  const memoryAverage = overview?.average_memory_usage_percent ?? (memoryValues.length ? memoryValues.reduce((sum, value) => sum + value, 0) / memoryValues.length : undefined);
  const cpuValue = oError && hosts.length === 0 ? 'Unavailable' : cpuAverage === undefined ? 'No telemetry' : `${Math.round(cpuAverage)}%`;
  const memoryValue = oError && hosts.length === 0 ? 'Unavailable' : memoryAverage === undefined ? 'No telemetry' : `${Math.round(memoryAverage)}%`;
  const activeValue = hError && !hostsData ? 'Unavailable' : String(overview?.active_hosts ?? activeCount);
  const offlineCount = Math.max(0, totalCount - (overview?.active_hosts ?? activeCount));
  const staleValue = hError && !hostsData ? 'Unavailable' : String(offlineCount);
  const infrastructureState = totalCount === 0 ? 'Awaiting telemetry' : offlineCount > 0 ? 'Needs attention' : 'All systems healthy';
  return (
    <motion.div initial={{ opacity: 0 }} animate={{ opacity: 1 }} className="mx-auto max-w-[1600px] space-y-5 sm:space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <p className="text-sm text-text-secondary">Monitor the health and activity of your infrastructure.</p>
        </div>
        <div className="flex items-center gap-2"><span className="text-[11px] font-medium text-text-muted">Metric stream</span><StreamStatusBadge state={connected ? 'connected' : wsState} attempts={attempts} /></div>
      </div>

      {anyError && !loading && (
        <div className="rounded-lg border border-rose-500/30 bg-rose-500/5 p-3 text-xs text-rose-400 flex items-center gap-2">
          <span>{oErr?.message ?? hErr?.message ?? eErr?.message ?? 'Error loading data'}</span>
          <button onClick={() => { refetchOverview(); refetchHosts(); refetchEvents(); }} className="ml-auto underline cursor-pointer hover:text-rose-300 transition-colors">Retry</button>
        </div>
      )}

      <section className="relative overflow-hidden rounded-2xl bg-gradient-to-r from-indigo-600 via-violet-600 to-blue-500 p-5 text-white shadow-glow sm:p-6">
        <div className="pointer-events-none absolute -right-8 -top-24 h-64 w-64 rounded-full bg-white/10 blur-3xl" />
        <div className="relative flex flex-wrap items-center justify-between gap-5">
          <div className="flex items-center gap-4">
            <div className="grid h-12 w-12 place-items-center rounded-2xl bg-white/15 ring-1 ring-white/20"><Activity className="h-6 w-6" /></div>
            <div><p className="text-xs font-medium text-white/75">Infrastructure health</p><p className="mt-1 text-xl font-semibold tracking-tight">{loading ? 'Loading status…' : infrastructureState}</p><p className="mt-1 text-xs text-white/70">{totalCount} monitored {totalCount === 1 ? 'host' : 'hosts'} · {activeValue} reporting</p></div>
          </div>
          <Link to="/hosts" className="inline-flex items-center gap-2 rounded-xl bg-white/15 px-4 py-2.5 text-xs font-semibold text-white ring-1 ring-white/20 transition hover:bg-white/25">View host fleet <ArrowUpRight className="h-4 w-4" /></Link>
        </div>
      </section>

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-6">
        <MetricCard data={{ label: 'Monitored hosts', value: hError && !hostsData ? 'Unavailable' : String(totalCount), icon: Server, sparklineData: [], accentColor: 'text-accent-bright' }} isLoading={loading} index={0} />
        <MetricCard data={{ label: 'Online hosts', value: activeValue, icon: Wifi, sparklineData: [], accentColor: 'text-emerald-500' }} isLoading={loading} index={1} />
        <MetricCard data={{ label: 'Offline / stale', value: staleValue, icon: AlertTriangle, sparklineData: [], critical: staleCount > 0, accentColor: staleCount > 0 ? 'text-rose-500' : 'text-text-muted' }} isLoading={loading} index={2} />
        <MetricCard data={{ label: 'Critical alerts', value: 'Unavailable', supportingText: 'Alert service is not connected', icon: AlertTriangle, sparklineData: [], accentColor: 'text-amber-500' }} isLoading={false} index={3} />
        <MetricCard data={{ label: 'CPU average', value: cpuValue, icon: Cpu, sparklineData: [], accentColor: 'text-accent-bright' }} isLoading={loading} index={4} />
        <MetricCard data={{ label: 'Memory average', value: memoryValue, icon: MemoryStick, sparklineData: [], accentColor: 'text-violet-500' }} isLoading={loading} index={5} />
      </div>

      {gpuDevices.length > 0 && (
        <section className="space-y-3">
          <div><h2 className="text-sm font-semibold text-text-primary">GPU devices</h2><p className="mt-1 text-xs text-text-muted">Separate live readings for each detected device.</p></div>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-3">
            {gpuDevices.map(({ hostname, gpu }) => (
              <Link key={`${hostname}:${gpu.device_id}`} to={`/hosts/${hostname}`} className="card block p-4 transition hover:border-accent/40">
                <div className="flex items-start justify-between gap-3">
                  <div className="min-w-0"><p className="text-xs text-text-muted">{hostname} · GPU {gpu.index} · {gpuDeviceTypeLabel(gpu)}</p><p className="mt-1 truncate text-sm font-semibold text-text-primary">{gpu.name}</p><p className="mt-1 truncate text-[11px] text-text-muted">{gpu.vendor} · {gpu.model}</p></div>
                  <Cpu className="h-4 w-4 shrink-0 text-accent-bright" />
                </div>
                <div className="mt-4 grid grid-cols-2 gap-2 text-xs">
                  {gpu.utilization_percent !== undefined && <div className="rounded-lg bg-elevated p-2"><p className="text-text-muted">Utilization</p><p className="mt-1 font-semibold text-text-primary">{gpu.utilization_percent.toFixed(1)}%</p></div>}
                  {gpu.memory_used_bytes !== undefined && gpu.memory_total_bytes !== undefined && <div className="rounded-lg bg-elevated p-2"><p className="text-text-muted">{gpuMemoryTypeLabel(gpu)}</p><p className="mt-1 font-semibold text-text-primary">{formatBytes(gpu.memory_used_bytes)} / {formatBytes(gpu.memory_total_bytes)}</p></div>}
                  {gpu.temperature_celsius !== undefined && <div className="rounded-lg bg-elevated p-2"><p className="text-text-muted">Temperature</p><p className="mt-1 font-semibold text-text-primary">{gpu.temperature_celsius.toFixed(1)} °C</p></div>}
                  {gpu.power_watts !== undefined && <div className="rounded-lg bg-elevated p-2"><p className="text-text-muted">Power</p><p className="mt-1 font-semibold text-text-primary">{gpu.power_watts.toFixed(1)} W</p></div>}
                  {gpu.fan_speed_percent !== undefined && <div className="rounded-lg bg-elevated p-2"><p className="text-text-muted">Fan</p><p className="mt-1 font-semibold text-text-primary">{gpu.fan_speed_percent.toFixed(1)}%</p></div>}
                </div>
              </Link>
            ))}
          </div>
        </section>
      )}

      {chartHosts.length === 0 && !loading && (
        <div className="card p-5 text-sm text-text-muted">{hError && !hostsData ? 'Host history is unavailable.' : 'No host history is available yet.'}</div>
      )}
      <div className="space-y-5">
        {hostCharts.map((chart) => (
          <section key={chart.hostname} className="space-y-3">
            <div className="flex items-baseline gap-2"><h2 className="text-sm font-semibold text-text-primary">{chart.hostname}</h2><span className="text-[11px] text-text-muted">{chart.status} · host-specific history</span></div>
            <div className="grid grid-cols-1 gap-4 xl:grid-cols-3">
              <InfChart title="CPU utilization" subtitle={chart.hostname} data={chart.cpu} color="var(--accent)" unit="%" isLoading={loading || (chart.loading && chart.cpu.length === 0)} emptyMessage={chart.error ? `History unavailable for ${chart.hostname}` : `No CPU history for ${chart.hostname}`} />
              <InfChart title="Memory utilization" subtitle={chart.hostname} data={chart.memory} color="var(--accent-cyan)" unit="%" isLoading={loading || (chart.loading && chart.memory.length === 0)} emptyMessage={chart.error ? `History unavailable for ${chart.hostname}` : `No memory history for ${chart.hostname}`} />
              <InfChart title="Disk utilization" subtitle={`${chart.hostname} · ${chart.diskLabel}`} data={chart.disk} color="var(--accent-cyan)" unit="%" isLoading={loading || (chart.loading && chart.disk.length === 0)} emptyMessage={chart.error ? `History unavailable for ${chart.hostname}` : `No history for ${chart.hostname} · ${chart.diskLabel}`} />
            </div>
          </section>
        ))}
      </div>

      <div className="grid grid-cols-1 gap-4 xl:grid-cols-3">
        <div className="xl:col-span-2">{hError && !hostsData ? <div className="card p-5 text-sm text-rose-500">Host data unavailable</div> : <HostTable hosts={hosts} isLoading={loading} />}</div>
        <RecentEventsTimeline events={events} isLoading={eLoading} isUnavailable={eError && !eventData} />
      </div>
    </motion.div>
  );
}
