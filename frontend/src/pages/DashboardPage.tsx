import { useMemo } from 'react';
import { motion } from 'framer-motion';
import { Cpu, MemoryStick, Server, Activity, AlertTriangle, Wifi, ArrowUpRight } from 'lucide-react';
import { Link } from 'react-router-dom';
import { useOverview, useHosts, useHistory } from '@/services/api/dashboard';
import { useEvents } from '@/services/api/events';
import { getRefreshInterval } from '@/services/api/refresh';
import { useMetricStream } from '@/hooks/useMetricStream';
import { MetricCard } from '@/components/dashboard/MetricCard';
import { InfChart } from '@/components/dashboard/InfChart';
import { RecentEventsTimeline } from '@/components/dashboard/RecentEventsTimeline';
import { HostTable } from '@/components/dashboard/HostTable';
import { StreamStatusBadge } from '@/components/dashboard/StreamStatusBadge';

/* ── helpers ─────────────────────────────────────────── */

interface ChartPoint {
  timestamp: string;
  value: number;
}

function calcTrend(before: number, after: number) {
  if (before <= 0) return { direction: 'flat' as const, value: 0 };
  const diff = ((after - before) / before) * 100;
  const dir = Math.abs(diff) < 2 ? ('flat' as const) : diff > 0 ? ('up' as const) : ('down' as const);
  return { direction: dir, value: Math.round(Math.abs(diff)) };
}

/* ── page ────────────────────────────────────────────── */

export default function DashboardPage() {
  const { data: overview, isLoading: oLoading, isError: oError, error: oErr, refetch: refetchOverview } = useOverview();
  const { data: hostsData, isLoading: hLoading, isError: hError, error: hErr, refetch: refetchHosts } = useHosts();
  const { data: eventData, isLoading: eLoading, isError: eError, error: eErr, refetch: refetchEvents } = useEvents(20);
  const { state: wsState, attempts, buffer } = useMetricStream();
  const events = eventData?.events ?? [];

  const connected = wsState === 'connected';
  const hosts = hostsData?.hosts ?? [];
  const loading = oLoading || hLoading;
  const anyError = oError || hError || eError;
  const historyRefreshInterval = connected || wsState === 'mock' ? false : getRefreshInterval();

  /* ── history queries — called at top level so React Query can manage them ── */
  const firstFourHostnames = hosts.slice(0, 4).map((h) => h.metrics.hostname);

  // We always call hooks for a fixed set of hostnames to keep the hook call count stable.
  // If there are fewer than 4 hosts we alias them; extra ones resolve to empty strings
  // and the query simply returns no results.
  const n1 = firstFourHostnames[0] ?? '';
  const n2 = firstFourHostnames[1] ?? '';
  const n3 = firstFourHostnames[2] ?? '';
  const n4 = firstFourHostnames[3] ?? '';

  const h1 = useHistory(n1, 100, historyRefreshInterval);
  const h2 = useHistory(n2, 100, historyRefreshInterval);
  const h3 = useHistory(n3, 100, historyRefreshInterval);
  const h4 = useHistory(n4, 100, historyRefreshInterval);

  /* ── prefers WebSocket buffer when available ── */
  const hasBuffer = buffer.length > 2;

  /* ── build chart data from real history API or WS buffer ── */
  const cpuData = useMemo<ChartPoint[]>(() => {
    if (hasBuffer && buffer.length > 2) {
      return buffer.map((m) => ({
        timestamp: new Date(m.timestamp).toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit' }),
        value: m.cpu_usage_percent,
      }));
    }
    let points: ChartPoint[] = [];
    for (const hist of [h1.data, h2.data, h3.data, h4.data]) {
      if (!hist?.metrics?.length) continue;
      for (const m of hist.metrics) {
        points.push({
          timestamp: new Date(m.timestamp).toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit' }),
          value: m.cpu_usage_percent,
        });
      }
    }
    return points;
  }, [hasBuffer, buffer, h1.data, h2.data, h3.data, h4.data]);

  const memData = useMemo<ChartPoint[]>(() => {
    if (hasBuffer && buffer.length > 2) {
      return buffer.map((m) => ({
        timestamp: new Date(m.timestamp).toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit' }),
        value: m.memory.used_percent,
      }));
    }
    let points: ChartPoint[] = [];
    for (const hist of [h1.data, h2.data, h3.data, h4.data]) {
      if (!hist?.metrics?.length) continue;
      for (const m of hist.metrics) {
        points.push({
          timestamp: new Date(m.timestamp).toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit' }),
          value: m.memory.used_percent,
        });
      }
    }
    return points;
  }, [hasBuffer, buffer, h1.data, h2.data, h3.data, h4.data]);

  const diskData = useMemo<ChartPoint[]>(() => {
    if (hasBuffer && buffer.length > 2) {
      return buffer.filter((m) => m.disks.length > 0).map((m) => ({
        timestamp: new Date(m.timestamp).toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit' }),
        value: m.disks[0].used_percent,
      }));
    }
    let points: ChartPoint[] = [];
    for (const hist of [h1.data, h2.data, h3.data, h4.data]) {
      if (!hist?.metrics?.length) continue;
      for (const m of hist.metrics) {
        if (!m.disks[0]) continue;
        points.push({
          timestamp: new Date(m.timestamp).toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit' }),
          value: m.disks[0].used_percent,
        });
      }
    }
    return points;
  }, [hasBuffer, buffer, h1.data, h2.data, h3.data, h4.data]);

  /* ── sparklines & trends ── */
  const displayCpuSpark = hasBuffer
    ? buffer.slice(-15).map((m) => m.cpu_usage_percent)
    : cpuData.map((p) => p.value);
  const displayMemSpark = hasBuffer
    ? buffer.slice(-15).map((m) => m.memory.used_percent)
    : memData.map((p) => p.value);

  const latestCpu = hasBuffer
    ? buffer[buffer.length - 1].cpu_usage_percent
    : (displayCpuSpark[displayCpuSpark.length - 1] ?? hosts[0]?.metrics.cpu_usage_percent);
  const prevCpu = hasBuffer && buffer.length > 10
    ? buffer[buffer.length - 11].cpu_usage_percent
    : (displayCpuSpark[0] ?? latestCpu);
  const latestMem = hasBuffer
    ? buffer[buffer.length - 1].memory.used_percent
    : (displayMemSpark[displayMemSpark.length - 1] ?? hosts[0]?.metrics.memory.used_percent);
  const prevMem = hasBuffer && buffer.length > 10
    ? buffer[buffer.length - 11].memory.used_percent
    : (displayMemSpark[0] ?? latestMem);
  const trendCPU = prevCpu === undefined || latestCpu === undefined ? undefined : calcTrend(prevCpu, latestCpu);
  const trendMem = prevMem === undefined || latestMem === undefined ? undefined : calcTrend(prevMem, latestMem);

  /* ── card values ── */
  const activeCount = hosts.filter((h) => h.status === 'active').length;
  const staleCount = hosts.filter((h) => h.status === 'stale').length;
  const totalCount = overview?.total_hosts ?? hosts.length;
  const cpuAverage = overview?.average_cpu_usage_percent ?? (hosts.length ? hosts.reduce((sum, host) => sum + host.metrics.cpu_usage_percent, 0) / hosts.length : undefined);
  const memoryAverage = overview?.average_memory_usage_percent ?? (hosts.length ? hosts.reduce((sum, host) => sum + host.metrics.memory.used_percent, 0) / hosts.length : undefined);
  const cpuValue = oError && hosts.length === 0 ? 'Unavailable' : cpuAverage === undefined ? 'No telemetry' : `${Math.round(cpuAverage)}%`;
  const memoryValue = oError && hosts.length === 0 ? 'Unavailable' : memoryAverage === undefined ? 'No telemetry' : `${Math.round(memoryAverage)}%`;
  const activeValue = hError && !hostsData ? 'Unavailable' : String(overview?.active_hosts ?? activeCount);
  const offlineCount = Math.max(0, totalCount - (overview?.active_hosts ?? activeCount));
  const staleValue = hError && !hostsData ? 'Unavailable' : String(offlineCount);
  const infrastructureState = totalCount === 0 ? 'Awaiting telemetry' : offlineCount > 0 ? 'Needs attention' : 'All systems healthy';
  const historyLoading = [h1, h2, h3, h4].some((history) => history.isLoading);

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
        <MetricCard data={{ label: 'CPU average', value: cpuValue, icon: Cpu, sparklineData: displayCpuSpark, trend: displayCpuSpark.length > 1 ? trendCPU : undefined, accentColor: 'text-accent-bright' }} isLoading={loading} index={4} />
        <MetricCard data={{ label: 'Memory average', value: memoryValue, icon: MemoryStick, sparklineData: displayMemSpark, trend: displayMemSpark.length > 1 ? trendMem : undefined, accentColor: 'text-violet-500' }} isLoading={loading} index={5} />
      </div>

      <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
        <InfChart title="CPU utilization" data={cpuData} color="var(--accent)" unit="%" isLoading={loading || (historyLoading && cpuData.length === 0 && !hasBuffer)} emptyMessage={hError && !hostsData ? 'Telemetry unavailable' : 'No data yet'} />
        <InfChart title="Memory utilization" data={memData} color="var(--accent-cyan)" unit="%" isLoading={loading || (historyLoading && memData.length === 0 && !hasBuffer)} emptyMessage={hError && !hostsData ? 'Telemetry unavailable' : 'No data yet'} />
      </div>

      <div className="grid grid-cols-1 gap-4 xl:grid-cols-3">
        <div className="xl:col-span-2">{hError && !hostsData ? <div className="card p-5 text-sm text-rose-500">Host data unavailable</div> : <HostTable hosts={hosts} isLoading={loading} />}</div>
        <div className="space-y-4">
          <InfChart title="Disk utilization" data={diskData} color="var(--accent-cyan)" unit="%" isLoading={loading || (historyLoading && diskData.length === 0 && !hasBuffer)} emptyMessage={hError && !hostsData ? 'Telemetry unavailable' : 'No disk telemetry yet'} />
          <RecentEventsTimeline events={events} isLoading={eLoading} isUnavailable={eError && !eventData} />
        </div>
      </div>
    </motion.div>
  );
}
