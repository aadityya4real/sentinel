import { useParams, Link } from 'react-router-dom';
import { motion } from 'framer-motion';
import { ArrowLeft, Clock } from 'lucide-react';
import { useHistory } from '@/services/api/dashboard';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { CardSkeleton } from '@/components/ui/Skeleton';
import { ErrorState } from '@/components/ui/ErrorState';
import { EmptyState } from '@/components/ui/EmptyState';
import { AreaChartCard } from '@/components/charts/AreaChartCard';
import { Card } from '@/components/ui/Card';
import { formatPercent, formatBytes, formatUptime } from '@/lib/format';
import { gpuHistoryPoints } from '@/lib/dashboardHistory';
import { gpuDeviceTypeLabel, gpuMemoryTypeLabel } from '@/lib/gpuLabels';
import type { Metrics } from '@/types/api';

function toChartData(
  metrics: Metrics[],
  field: 'cpu' | 'memory',
) {
  return metrics.flatMap((metric) => {
    const value = field === 'cpu' ? metric.cpu_usage_percent : metric.memory?.used_percent;
    return value == null ? [] : [{
      timestamp: new Date(metric.timestamp).toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit' }),
      value,
    }];
  });
}

export default function HostDetailPage() {
  const { hostname } = useParams<{ hostname: string }>();
  const { data, isLoading, isError, error, refetch } = useHistory(hostname ?? '', 60);

  if (isLoading) {
    return (
      <div className="space-y-6">
        <CardSkeleton />
        <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
          <CardSkeleton />
          <CardSkeleton />
          <CardSkeleton />
        </div>
      </div>
    );
  }

  if (isError) return <ErrorState message={error?.message} onRetry={refetch} />;
  if (!data || data.metrics.length === 0) {
    return <EmptyState title="No history" description={`No metrics recorded for ${hostname}`} />;
  }

  const latest = data.metrics[data.metrics.length - 1];
  const gpus = latest.gpus ?? [];
  const cpuHistory = toChartData(data.metrics, 'cpu');
  const memoryHistory = toChartData(data.metrics, 'memory');
  const hostStatus = Date.now() - new Date(latest.timestamp).getTime() <= 30_000 ? 'active' : 'stale';

  return (
    <motion.div initial={{ opacity: 0 }} animate={{ opacity: 1 }} className="space-y-6">
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-4">
          <Link to="/hosts" className="text-slate-400 hover:text-slate-200">
            <ArrowLeft className="h-5 w-5" />
          </Link>
          <div>
            <div className="flex items-center gap-3">
              <h1 className="text-xl font-bold text-slate-100">{data.hostname}</h1>
              <Badge variant={hostStatus}>{hostStatus}</Badge>
            </div>
            <p className="text-sm text-slate-500">
              {latest.os} · Uptime {formatUptime(latest.uptime_seconds)}
            </p>
          </div>
        </div>
        <Link to={`/time-machine?hostname=${data.hostname}`}>
          <Button variant="secondary" size="sm">
            <Clock className="h-4 w-4" /> Time Machine
          </Button>
        </Link>
      </div>

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
        {cpuHistory.length > 0
          ? <AreaChartCard title={`CPU Usage · ${data.hostname}`} data={cpuHistory} color="#7c3aed" />
          : <Card><h2 className="text-sm font-medium text-slate-200">CPU Usage · {data.hostname}</h2><p className="mt-4 text-sm text-slate-500">No CPU readings are available in this history.</p></Card>}
        {memoryHistory.length > 0
          ? <AreaChartCard title={`Memory Usage · ${data.hostname}`} data={memoryHistory} color="#8b5cf6" />
          : <Card><h2 className="text-sm font-medium text-slate-200">Memory Usage · {data.hostname}</h2><p className="mt-4 text-sm text-slate-500">No memory readings are available in this history.</p></Card>}
      </div>

      {gpus.length > 0 && <section className="space-y-4">
        <div><h2 className="text-sm font-semibold text-slate-200">GPU telemetry</h2><p className="mt-1 text-xs text-slate-500">Devices and history are kept separate by stable device ID.</p></div>
        <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
          {gpus.map((gpu) => {
            const utilization = gpuHistoryPoints(data.metrics, data.hostname, gpu.device_id, 'utilization_percent');
            const memory = gpuHistoryPoints(data.metrics, data.hostname, gpu.device_id, 'memory_percent');
            return <div key={gpu.device_id} className="space-y-4">
              <Card>
                <div className="flex items-start justify-between gap-3"><div><p className="text-xs text-slate-500">GPU {gpu.index} · {gpuDeviceTypeLabel(gpu)} · {gpu.vendor}</p><h3 className="mt-1 text-sm font-semibold text-slate-100">{gpu.name}</h3><p className="mt-1 break-all text-[11px] text-slate-500">{gpu.device_id} · {gpu.model}</p></div></div>
                <div className="mt-4 grid grid-cols-2 gap-2 text-xs sm:grid-cols-3">
                  {gpu.utilization_percent !== undefined && <div className="rounded-lg bg-elevated p-2"><p className="text-slate-500">Utilization</p><p className="mt-1 font-medium text-slate-200">{formatPercent(gpu.utilization_percent)}</p></div>}
                  {gpu.memory_used_bytes !== undefined && gpu.memory_total_bytes !== undefined && <div className="rounded-lg bg-elevated p-2"><p className="text-slate-500">{gpuMemoryTypeLabel(gpu)}</p><p className="mt-1 font-medium text-slate-200">{formatBytes(gpu.memory_used_bytes)} / {formatBytes(gpu.memory_total_bytes)}</p></div>}
                  {gpu.temperature_celsius !== undefined && <div className="rounded-lg bg-elevated p-2"><p className="text-slate-500">Temperature</p><p className="mt-1 font-medium text-slate-200">{gpu.temperature_celsius.toFixed(1)} °C</p></div>}
                  {gpu.power_watts !== undefined && <div className="rounded-lg bg-elevated p-2"><p className="text-slate-500">Power</p><p className="mt-1 font-medium text-slate-200">{gpu.power_watts.toFixed(1)} W</p></div>}
                  {gpu.fan_speed_percent !== undefined && <div className="rounded-lg bg-elevated p-2"><p className="text-slate-500">Fan</p><p className="mt-1 font-medium text-slate-200">{formatPercent(gpu.fan_speed_percent)}</p></div>}
                </div>
              </Card>
              {utilization.length > 0 && <AreaChartCard title={`${data.hostname} · GPU ${gpu.index} utilization`} data={utilization} color="#06b6d4" />}
              {memory.length > 0 && <AreaChartCard title={`${data.hostname} · GPU ${gpu.index} ${gpuMemoryTypeLabel(gpu).toLowerCase()} use`} data={memory} color="#8b5cf6" />}
              {utilization.length === 0 && memory.length === 0 && <p className="text-xs text-slate-500">No GPU utilization or memory history for {data.hostname} · GPU {gpu.index}.</p>}
            </div>;
          })}
        </div>
      </section>}

      <Card>
        <h3 className="mb-4 text-sm font-medium text-slate-200">Disks</h3>
        <div className="space-y-2">
          {(latest.disks ?? []).map((disk) => (
            <div key={disk.path} className="flex items-center justify-between py-2">
              <div>
                <span className="font-mono text-sm text-slate-200">Mount {disk.path}</span>
                <span className="ml-2 text-xs text-slate-500">Filesystem {disk.filesystem}</span>
              </div>
              <div className="text-right">
                <span className="text-sm text-slate-300">
                  {formatBytes(disk.used_bytes)} / {formatBytes(disk.total_bytes)}
                </span>
                <span className="ml-2 text-xs text-slate-500">{formatPercent(disk.used_percent)}</span>
              </div>
            </div>
          ))}
          {(latest.disks ?? []).length === 0 && <p className="py-2 text-sm text-slate-500">No usable disk statistics in this snapshot.</p>}
        </div>
      </Card>
    </motion.div>
  );
}
