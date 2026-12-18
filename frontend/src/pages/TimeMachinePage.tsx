import { useEffect, useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { Activity, Cpu, MemoryStick, HardDrive, Clock3, Server, Gauge, Database, Layers3, CircleHelp } from 'lucide-react';
import { Card } from '@/components/ui/Card';
import { Button } from '@/components/ui/Button';
import { EmptyState } from '@/components/ui/EmptyState';
import { ErrorState } from '@/components/ui/ErrorState';
import { Spinner } from '@/components/ui/Spinner';
import { TimelineSlider } from '@/components/timemachine/TimelineSlider';
import { ReplayControls } from '@/components/timemachine/ReplayControls';
import { InfChart } from '@/components/dashboard/InfChart';
import { useHistoryRange, useHosts } from '@/services/api/dashboard';
import { useHealth } from '@/services/api/health';
import { formatBytes, formatPercent } from '@/lib/format';
import { selectPrimaryDisk } from '@/lib/disk';
import { gpuMemoryTypeLabel, gpuDeviceTypeLabel } from '@/lib/gpuLabels';
import { advanceSnapshotIndex, clampSnapshotIndex, formatReplayTimestamp, isoToLocalDateTime, localDateTimeToIso, metricsForReplay, playbackDelayMs, validateReplayRange, type PlaybackSpeed } from '@/lib/replayState';
import type { DiskUsage, GPUUsage, Metrics } from '@/types/api';

const TABS = [
  { id: 'overview', label: 'Overview', icon: Activity },
  { id: 'cpu', label: 'CPU', icon: Cpu },
  { id: 'memory', label: 'Memory', icon: MemoryStick },
  { id: 'disks', label: 'Disks', icon: HardDrive },
  { id: 'gpus', label: 'GPUs', icon: Gauge },
  { id: 'system', label: 'System', icon: Server },
] as const;
type Tab = (typeof TABS)[number]['id'];
type ViewMode = 'charts' | 'compact';

function toInput(value: number) { return isoToLocalDateTime(new Date(value).toISOString()); }
function diskKey(disk: DiskUsage) { return `${disk.path}\u0000${disk.filesystem}`; }
function localLabel(timestamp: string) { return new Date(timestamp).toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit', second: '2-digit' }); }
function points(metrics: Metrics[], value: (metric: Metrics) => number | null | undefined) {
  return metrics.flatMap((metric) => {
    const v = value(metric);
    return v === undefined || v === null || !Number.isFinite(v) ? [] : [{ timestamp: localLabel(metric.timestamp), value: v }];
  });
}

function Stat({ label, value, detail, icon: Icon }: { label: string; value: string; detail?: string; icon: typeof Cpu }) {
  return <div className="min-w-0 rounded-xl border border-line bg-surface p-4">
    <div className="flex items-center gap-2 text-xs font-medium text-text-muted"><Icon className="h-4 w-4 text-accent" />{label}</div>
    <p className="mt-3 truncate text-xl font-semibold tabular-nums text-text-primary">{value}</p>
    {detail && <p className="mt-1 truncate text-xs text-text-muted">{detail}</p>}
  </div>;
}

function SectionTitle({ title, description }: { title: string; description: string }) {
  return <div className="mb-4"><h2 className="text-base font-semibold text-text-primary">{title}</h2><p className="mt-1 text-sm text-text-muted">{description}</p></div>;
}

function ValueRow({ label, value }: { label: string; value: string }) {
  return <div className="flex min-w-0 items-start justify-between gap-4 border-b border-line/70 py-2.5 last:border-0"><span className="text-sm text-text-muted">{label}</span><span className="max-w-[65%] break-words text-right text-sm font-medium tabular-nums text-text-primary">{value}</span></div>;
}

function DiskDetail({ disk, selected, onSelect }: { disk: DiskUsage; selected: boolean; onSelect: () => void }) {
  const free = Math.max(0, disk.total_bytes - disk.used_bytes);
  return <button type="button" onClick={onSelect} aria-pressed={selected} className={`w-full rounded-xl border p-4 text-left transition-colors ${selected ? 'border-accent/60 bg-accent/5' : 'border-line bg-surface hover:bg-elevated'}`}>
    <div className="flex flex-wrap items-start justify-between gap-3"><div className="min-w-0"><p className="truncate font-medium text-text-primary">{disk.path || 'Mount point unavailable'}</p><p className="mt-1 text-xs text-text-muted">{disk.filesystem || 'Filesystem unavailable'}</p></div><span className="rounded-md bg-elevated px-2 py-1 text-xs tabular-nums text-text-secondary">{formatPercent(disk.used_percent)}</span></div>
    <div className="mt-4 h-1.5 overflow-hidden rounded-full bg-elevated"><div className="h-full rounded-full bg-accent" style={{ width: `${Math.min(100, Math.max(0, disk.used_percent))}%` }} /></div>
    <div className="mt-2 flex flex-wrap justify-between gap-x-3 gap-y-1 text-xs text-text-muted"><span>Used {formatBytes(disk.used_bytes)}</span><span>Free {formatBytes(free)}</span><span>Total {formatBytes(disk.total_bytes)}</span></div>
  </button>;
}

function GpuDetail({ gpu, metrics, hostname }: { gpu: GPUUsage; metrics: Metrics[]; hostname: string }) {
  const util = points(metrics, (metric) => metric.gpus?.find((item) => item.device_id === gpu.device_id)?.utilization_percent);
  const memory = points(metrics, (metric) => {
    const item = metric.gpus?.find((candidate) => candidate.device_id === gpu.device_id);
    if (item?.memory_used_bytes === undefined || !item.memory_total_bytes) return undefined;
    return item.memory_used_bytes / item.memory_total_bytes * 100;
  });
  return <details className="group rounded-xl border border-line bg-surface" open>
    <summary className="flex cursor-pointer list-none flex-wrap items-center justify-between gap-3 p-4 [&::-webkit-details-marker]:hidden">
      <div className="flex min-w-0 items-center gap-3"><div className="rounded-lg bg-accent/10 p-2 text-accent"><Gauge className="h-5 w-5" /></div><div className="min-w-0"><p className="truncate font-semibold text-text-primary">GPU {gpu.index} · {gpu.name || gpu.model || 'Graphics device'}</p><p className="mt-1 text-xs text-text-muted">{gpu.vendor || 'Vendor unavailable'} · {gpuDeviceTypeLabel(gpu)} · {gpuMemoryTypeLabel(gpu)}</p></div></div>
      <span className="text-xs text-text-muted">{gpu.device_id || 'Device ID unavailable'}</span>
    </summary>
    <div className="grid gap-4 border-t border-line p-4 lg:grid-cols-2">
      <div className="space-y-0">
        <ValueRow label="Utilization" value={gpu.utilization_percent === undefined ? 'Unavailable' : formatPercent(gpu.utilization_percent)} />
        <ValueRow label={`${gpuMemoryTypeLabel(gpu)} memory`} value={gpu.memory_used_bytes === undefined ? 'Unavailable' : `${formatBytes(gpu.memory_used_bytes)} used${gpu.memory_total_bytes === undefined ? '' : ` / ${formatBytes(gpu.memory_total_bytes)}`}`} />
        <ValueRow label="Temperature" value={gpu.temperature_celsius === undefined ? 'Unavailable' : `${gpu.temperature_celsius.toFixed(1)} °C`} />
        <ValueRow label="Power" value={gpu.power_watts === undefined ? 'Unavailable' : `${gpu.power_watts.toFixed(1)} W`} />
        <ValueRow label="Fan speed" value={gpu.fan_speed_percent === undefined ? 'Unavailable' : `${gpu.fan_speed_percent.toFixed(0)}%`} />
        <ValueRow label="Index / device ID" value={`${gpu.index} · ${gpu.device_id || 'Unavailable'}`} />
      </div>
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-1">
        {gpu.utilization_percent !== undefined && <InfChart title={`${hostname} GPU ${gpu.index} utilization`} data={util} color="#8b5cf6" unit="%" subtitle="This host and device only" emptyMessage="No utilization samples in this range" />}
        {gpu.memory_used_bytes !== undefined && gpu.memory_total_bytes !== undefined && <InfChart title={`${hostname} GPU ${gpu.index} memory`} data={memory} color="#38bdf8" unit="%" subtitle={`${gpuMemoryTypeLabel(gpu)} memory used · this device only`} emptyMessage="No memory samples in this range" />}
      </div>
    </div>
  </details>;
}

function HardwareExplorer({ tab, snapshot, metrics, hostname, viewMode, selectedDiskKey, setSelectedDiskKey }: { tab: Tab; snapshot?: Metrics; metrics: Metrics[]; hostname: string; viewMode: ViewMode; selectedDiskKey: string; setSelectedDiskKey: (key: string) => void }) {
  const disks = snapshot?.disks ?? [];
  const chosenDisk = disks.find((disk) => diskKey(disk) === selectedDiskKey) ?? selectPrimaryDisk(disks);
  const cpuPoints = points(metrics, (metric) => metric.cpu_usage_percent);
  const memoryPoints = points(metrics, (metric) => metric.memory?.used_percent);
  const selectedDiskPoints = points(metrics, (metric) => {
    if (!chosenDisk) return undefined;
    const disk = (metric.disks ?? []).find((item) => diskKey(item) === diskKey(chosenDisk));
    return disk?.used_percent;
  });

  if (!snapshot) return <EmptyState title="No historical snapshot" description="No stored metrics were found for this host and time range." />;
  const overview = <>
    <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
      <Stat label="CPU utilization" value={formatPercent(snapshot.cpu_usage_percent)} detail="Overall host CPU" icon={Cpu} />
      <Stat label="Memory utilization" value={formatPercent(snapshot.memory?.used_percent)} detail={snapshot.memory ? `${formatBytes(snapshot.memory.used_bytes)} / ${formatBytes(snapshot.memory.total_bytes)}` : 'No memory reading in this snapshot'} icon={MemoryStick} />
      <Stat label="Primary disk" value={chosenDisk ? formatPercent(chosenDisk.used_percent) : 'Unavailable'} detail={chosenDisk ? `${chosenDisk.path} · ${formatBytes(chosenDisk.used_bytes)} / ${formatBytes(chosenDisk.total_bytes)}` : 'No disk statistics'} icon={HardDrive} />
      <Stat label="GPU devices" value={String(snapshot.gpus?.length ?? 0)} detail={snapshot.gpus?.length ? 'Per-device historical readings' : 'No GPU readings in this snapshot'} icon={Gauge} />
    </div>
    <div className="mt-4 grid gap-4 lg:grid-cols-2">
      <InfChart title={`${hostname} CPU utilization`} data={cpuPoints} color="#8b5cf6" unit="%" subtitle="Historical samples for this host" />
      {memoryPoints.length > 0 && <InfChart title={`${hostname} memory utilization`} data={memoryPoints} color="#38bdf8" unit="%" subtitle="Historical samples for this host" />}
      {chosenDisk && <InfChart title={`${hostname} disk utilization`} data={selectedDiskPoints} color="#34d399" unit="%" subtitle={`${chosenDisk.filesystem} · ${chosenDisk.path}`} />}
    </div>
    {(snapshot.gpus ?? []).length > 0 && <div className="mt-4 space-y-3">{snapshot.gpus!.map((gpu) => <GpuDetail key={gpu.device_id || `${gpu.vendor}-${gpu.index}`} gpu={gpu} metrics={metrics} hostname={hostname} />)}</div>}
  </>;

  if (tab === 'overview') return overview;
  if (tab === 'cpu') return <>
    <SectionTitle title="CPU history" description="Overall CPU utilization recorded for the selected host." />
    <div className="grid gap-3 sm:grid-cols-3"><Stat label="Overall utilization" value={formatPercent(snapshot.cpu_usage_percent)} icon={Cpu} /><Stat label="Sample timestamp" value={localLabel(snapshot.timestamp)} detail={formatReplayTimestamp(snapshot.timestamp)} icon={Clock3} /><Stat label="Core count / model" value="Unavailable" detail="Not collected in the stored metrics schema" icon={CircleHelp} /></div>
    {viewMode === 'charts' ? (cpuPoints.length > 0 ? <div className="mt-4"><InfChart title={`${hostname} CPU utilization`} data={cpuPoints} color="#8b5cf6" unit="%" subtitle="One host; no cross-host aggregation" /></div> : <p className="mt-4 text-sm text-text-muted">No CPU readings were recorded for this range.</p>) : <div className="mt-4 rounded-xl border border-line bg-surface p-4"><ValueRow label="Current snapshot" value={formatPercent(snapshot.cpu_usage_percent)} /><ValueRow label="Per-core utilization" value="Unavailable — not collected" /><ValueRow label="CPU model / frequency" value="Unavailable — not stored" /></div>}
  </>;
  if (tab === 'memory') return <>
    <SectionTitle title="Memory" description="Physical memory values from the selected historical snapshot." />
    {!snapshot.memory ? <EmptyState title="Memory unavailable" description="No memory reading was recorded for this snapshot." /> : <><div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4"><Stat label="Utilization" value={formatPercent(snapshot.memory.used_percent)} icon={MemoryStick} /><Stat label="Used" value={formatBytes(snapshot.memory.used_bytes)} icon={Database} /><Stat label="Total" value={formatBytes(snapshot.memory.total_bytes)} icon={Layers3} /><Stat label="Available" value={formatBytes(snapshot.memory.available_bytes)} icon={Activity} /></div>
    {viewMode === 'charts' ? (memoryPoints.length > 0 ? <div className="mt-4"><InfChart title={`${hostname} memory utilization`} data={memoryPoints} color="#38bdf8" unit="%" subtitle="Historical samples for this host" /></div> : <p className="mt-4 text-sm text-text-muted">No memory readings were recorded for this range.</p>) : <div className="mt-4 rounded-xl border border-line bg-surface p-4"><ValueRow label="Swap" value="Unavailable — not collected" /></div>}</>}
  </>;
  if (tab === 'disks') return <>
    <SectionTitle title="Filesystems" description="Mounts present at this snapshot. Select one to inspect its history." />
    {disks.length === 0 ? <EmptyState title="No disk statistics" description="This snapshot did not contain usable disk capacity readings." /> : <div className="grid gap-3 xl:grid-cols-[minmax(0,1fr)_minmax(280px,0.8fr)]"><div className="grid gap-3 sm:grid-cols-2">{disks.map((disk) => <DiskDetail key={diskKey(disk)} disk={disk} selected={diskKey(disk) === diskKey(chosenDisk ?? disk)} onSelect={() => setSelectedDiskKey(diskKey(disk))} />)}</div>{chosenDisk && <InfChart title={`${hostname} disk utilization`} data={selectedDiskPoints} color="#34d399" unit="%" subtitle={`${chosenDisk.filesystem} · ${chosenDisk.path}`} emptyMessage="No samples for this mount in the selected range" />}</div>}
  </>;
  if (tab === 'gpus') return <>
    <SectionTitle title="GPU devices" description="Each device and history series is isolated by host and stable device ID." />
    {(snapshot.gpus ?? []).length === 0 ? <EmptyState title="No GPU readings in this snapshot" description="GPU telemetry may be unavailable or absent in older stored snapshots." /> : <div className="space-y-3">{snapshot.gpus!.map((gpu) => <GpuDetail key={gpu.device_id || `${gpu.vendor}-${gpu.index}`} gpu={gpu} metrics={metrics} hostname={hostname} />)}</div>}
  </>;
  return <>
    <SectionTitle title="System information" description="Host details recorded alongside this historical metric sample." />
    <div className="grid gap-4 lg:grid-cols-2"><Card><ValueRow label="Hostname" value={snapshot.hostname} /><ValueRow label="Operating system" value={snapshot.os || 'Unavailable'} /><ValueRow label="Platform" value="Unavailable — not stored" /><ValueRow label="Architecture" value="Unavailable — not stored" /></Card><Card><ValueRow label="Uptime" value={`${Math.floor(snapshot.uptime_seconds / 86400)}d ${Math.floor(snapshot.uptime_seconds % 86400 / 3600)}h ${Math.floor(snapshot.uptime_seconds % 3600 / 60)}m`} /><ValueRow label="Observed at" value={formatReplayTimestamp(snapshot.timestamp)} /><ValueRow label="System boot time" value="Unavailable — not stored" /></Card></div>
  </>;
}

export default function TimeMachinePage() {
  const [params] = useSearchParams();
  const { data: hostsData } = useHosts();
  const hostnames = useMemo(() => (hostsData?.hosts ?? []).map((host) => host.metrics.hostname), [hostsData]);
  const [hostname, setHostname] = useState(params.get('hostname') ?? '');
  const [tab, setTab] = useState<Tab>('overview');
  const [viewMode, setViewMode] = useState<ViewMode>('charts');
  const [speed, setSpeed] = useState<PlaybackSpeed>(1);
  const [isPlaying, setIsPlaying] = useState(false);
  const [selectedIndex, setSelectedIndex] = useState(0);
  const [rangeError, setRangeError] = useState('');
  const [range, setRange] = useState(() => {
    const end = Date.now();
    return { from: new Date(end - 60 * 60_000).toISOString(), to: new Date(end).toISOString(), fromInput: toInput(end - 60 * 60_000), toInput: toInput(end) };
  });
  const historyQuery = useHistoryRange(hostname, range.from, range.to, 1000);
  const healthQuery = useHealth();
  const metrics = useMemo(() => metricsForReplay(historyQuery.data, hostname), [historyQuery.data, hostname]);
  const safeIndex = clampSnapshotIndex(selectedIndex, metrics.length);
  const snapshot = metrics[safeIndex];
  const [selectedDiskKey, setSelectedDiskKey] = useState('');

  useEffect(() => { setSelectedIndex(0); setIsPlaying(false); setSelectedDiskKey(''); }, [hostname]);
  useEffect(() => { setSelectedIndex((index) => clampSnapshotIndex(index, metrics.length)); }, [metrics.length]);
  useEffect(() => {
    if (!isPlaying || metrics.length < 2) return;
    const timer = window.setTimeout(() => {
      const next = advanceSnapshotIndex(safeIndex, metrics.length);
      if (next.finished) setIsPlaying(false);
      else setSelectedIndex(next.index);
    }, playbackDelayMs(speed));
    return () => window.clearTimeout(timer);
  }, [isPlaying, safeIndex, metrics.length, speed]);
  useEffect(() => {
    if (snapshot?.disks?.length && !snapshot.disks.some((disk) => diskKey(disk) === selectedDiskKey)) {
      const primary = selectPrimaryDisk(snapshot.disks ?? []);
      setSelectedDiskKey(primary ? diskKey(primary) : '');
    }
  }, [snapshot, selectedDiskKey]);

  const applyRange = () => {
    const from = localDateTimeToIso(range.fromInput);
    const to = localDateTimeToIso(range.toInput);
    const error = from && to ? validateReplayRange(from, to) : 'Choose a valid start and end date.';
    if (error || !from || !to) { setRangeError(error ?? 'Choose a valid range.'); return; }
    setRangeError(''); setIsPlaying(false); setSelectedIndex(0); setRange({ from, to, fromInput: range.fromInput, toInput: range.toInput });
  };
  const move = (offset: number) => { setIsPlaying(false); setSelectedIndex((index) => clampSnapshotIndex(index + offset, metrics.length)); };
  const firstAt = metrics[0]?.timestamp;
  const lastAt = metrics.at(-1)?.timestamp;

  return <div className="space-y-5 pb-8">
    <header className="flex flex-col justify-between gap-4 xl:flex-row xl:items-end">
      <div><div className="flex items-center gap-2 text-accent"><Clock3 className="h-5 w-5" /><span className="text-xs font-semibold uppercase tracking-[0.16em]">Historical telemetry</span></div><h1 className="mt-2 text-2xl font-bold text-text-primary">Infrastructure Replay</h1><p className="mt-1 text-sm text-text-muted">Inspect stored host snapshots and move through time without leaving your place.</p></div>
      <div className="flex flex-wrap items-center gap-2 text-xs"><span className="rounded-full border border-line bg-surface px-3 py-1.5 text-text-secondary">Host: <b className="text-text-primary">{hostname || 'Select a host'}</b></span><span className={`rounded-full px-3 py-1.5 ${healthQuery.data?.status === 'healthy' ? 'bg-emerald-500/10 text-emerald-500' : 'bg-elevated text-text-muted'}`}>API {healthQuery.data?.status ?? (healthQuery.isError ? 'unavailable' : 'checking')}</span><span className={`rounded-full px-3 py-1.5 ${isPlaying ? 'bg-accent/10 text-accent' : 'bg-elevated text-text-muted'}`}>{isPlaying ? 'Playing' : 'Paused'}</span></div>
    </header>

    <Card className="space-y-5">
      <div className="grid gap-4 lg:grid-cols-[minmax(220px,0.7fr)_minmax(0,1.6fr)] lg:items-end">
        <label className="block text-xs font-medium text-text-muted">Monitored host<select value={hostname} onChange={(event) => setHostname(event.target.value)} className="mt-2 h-10 w-full rounded-lg border border-line bg-base px-3 text-sm text-text-primary focus:border-accent focus:outline-none"><option value="">Choose a host…</option>{hostnames.map((host) => <option key={host} value={host}>{host}</option>)}</select></label>
        <div className="grid gap-3 sm:grid-cols-[1fr_1fr_auto] sm:items-end"><label className="text-xs font-medium text-text-muted">From<input type="datetime-local" value={range.fromInput} onChange={(event) => setRange((current) => ({ ...current, fromInput: event.target.value }))} className="mt-2 h-10 w-full min-w-0 rounded-lg border border-line bg-base px-3 text-sm text-text-primary focus:border-accent focus:outline-none" /></label><label className="text-xs font-medium text-text-muted">To<input type="datetime-local" value={range.toInput} onChange={(event) => setRange((current) => ({ ...current, toInput: event.target.value }))} className="mt-2 h-10 w-full min-w-0 rounded-lg border border-line bg-base px-3 text-sm text-text-primary focus:border-accent focus:outline-none" /></label><Button onClick={applyRange} disabled={!hostname || historyQuery.isFetching}>Load range</Button></div>
      </div>
      {rangeError && <p role="alert" className="text-sm text-rose-500">{rangeError}</p>}
      <p className="text-xs text-text-muted">Select up to 7 days. History is limited to 1,000 stored samples per request.</p>
      {hostname && <>
        <div className="rounded-xl border border-line bg-base/60 p-4 sm:p-5">
          <div className="mb-4 flex flex-wrap items-center justify-between gap-3"><div><p className="text-sm font-semibold text-text-primary">Playback timeline</p><p className="mt-1 text-xs text-text-muted">{firstAt && lastAt ? `${formatReplayTimestamp(firstAt)} — ${formatReplayTimestamp(lastAt)}` : 'No samples loaded for this range'}</p></div><span className="rounded-lg bg-elevated px-2.5 py-1.5 font-mono text-xs tabular-nums text-accent">{snapshot ? formatReplayTimestamp(snapshot.timestamp) : 'Waiting for history'}</span></div>
          <TimelineSlider min={0} max={Math.max(0, metrics.length - 1)} value={safeIndex} step={1} onChange={(value) => { setIsPlaying(false); setSelectedIndex(value); }} disabled={metrics.length < 2} startLabel={firstAt ? localLabel(firstAt) : 'Start'} endLabel={lastAt ? localLabel(lastAt) : 'End'} currentLabel={snapshot ? `${safeIndex + 1} / ${metrics.length} · ${localLabel(snapshot.timestamp)}` : undefined} />
          <div className="mt-4 flex flex-col gap-3 border-t border-line pt-4 sm:flex-row sm:items-center sm:justify-between"><ReplayControls isPlaying={isPlaying} onPlay={() => { if (metrics.length > 1) { if (safeIndex === metrics.length - 1) setSelectedIndex(0); setIsPlaying(true); } }} onPause={() => setIsPlaying(false)} onPrev={() => move(-1)} onNext={() => move(1)} canPrev={safeIndex > 0} canNext={safeIndex < metrics.length - 1} speed={speed} onSpeedChange={setSpeed} /><span className="text-center text-xs text-text-muted">{metrics.length} stored {metrics.length === 1 ? 'snapshot' : 'snapshots'} · {safeIndex + (metrics.length ? 1 : 0)} selected</span></div>
        </div>
        {historyQuery.isFetching && <p className="text-xs text-text-muted" role="status">Loading the selected range. Previously loaded host history stays visible until it is ready.</p>}
        {historyQuery.isError && <ErrorState title="Could not load history" message={historyQuery.error.message} onRetry={() => void historyQuery.refetch()} />}
        {historyQuery.data && metrics.length >= 1000 && <p className="text-xs text-amber-500">The response reached the 1,000 sample limit; a longer range may be truncated.</p>}
      </>}
    </Card>

    {!hostname ? <EmptyState title="Select a host" description="Choose a monitored host to load its stored historical snapshots." /> : !historyQuery.data && historyQuery.isLoading ? <div className="flex justify-center py-14"><Spinner /></div> : !historyQuery.isError && metrics.length === 0 ? <EmptyState title="No history for this range" description="Try a different date range. No synthetic or live values are substituted." /> : snapshot && <>
      <section className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4" aria-label="Selected snapshot summary">
        <Stat label="CPU" value={formatPercent(snapshot.cpu_usage_percent)} detail="Overall utilization" icon={Cpu} />
        <Stat label="Memory" value={formatPercent(snapshot.memory?.used_percent)} detail={snapshot.memory ? `${formatBytes(snapshot.memory.used_bytes)} of ${formatBytes(snapshot.memory.total_bytes)}` : 'No memory reading'} icon={MemoryStick} />
        <Stat label="Disk" value={(snapshot.disks ?? []).length ? formatPercent((selectPrimaryDisk(snapshot.disks ?? []) as DiskUsage).used_percent) : 'Unavailable'} detail={selectPrimaryDisk(snapshot.disks ?? [])?.path ?? 'No disk statistics'} icon={HardDrive} />
        <Stat label="GPU" value={snapshot.gpus?.length ? `${snapshot.gpus.length} device${snapshot.gpus.length === 1 ? '' : 's'}` : 'Unavailable'} detail={snapshot.gpus?.length ? snapshot.gpus.map((gpu) => `GPU ${gpu.index}`).join(' · ') : 'No GPU telemetry in this snapshot'} icon={Gauge} />
      </section>

      <Card padding={false}>
        <div className="flex flex-col gap-3 border-b border-line px-4 pt-4 sm:flex-row sm:items-center sm:justify-between sm:px-5"><div className="flex min-w-0 items-center gap-3"><div className="rounded-lg bg-accent/10 p-2 text-accent"><Server className="h-5 w-5" /></div><div className="min-w-0"><h2 className="truncate font-semibold text-text-primary">{snapshot.hostname}</h2><p className="text-xs text-text-muted">{snapshot.os} · observed {formatReplayTimestamp(snapshot.timestamp)}</p></div></div><div className="flex rounded-lg border border-line bg-base p-1" role="group" aria-label="Metric display mode"><button type="button" onClick={() => setViewMode('charts')} aria-pressed={viewMode === 'charts'} className={`rounded-md px-3 py-1.5 text-xs ${viewMode === 'charts' ? 'bg-accent text-white' : 'text-text-muted hover:text-text-primary'}`}>Charts</button><button type="button" onClick={() => setViewMode('compact')} aria-pressed={viewMode === 'compact'} className={`rounded-md px-3 py-1.5 text-xs ${viewMode === 'compact' ? 'bg-accent text-white' : 'text-text-muted hover:text-text-primary'}`}>Compact</button></div></div>
        <nav className="flex gap-1 overflow-x-auto border-b border-line px-3 py-2" aria-label="Historical hardware sections">{TABS.map(({ id, label, icon: Icon }) => <button key={id} type="button" onClick={() => setTab(id)} aria-current={tab === id ? 'page' : undefined} className={`inline-flex shrink-0 items-center gap-2 rounded-lg px-3 py-2 text-sm transition-colors ${tab === id ? 'bg-accent/10 font-medium text-accent' : 'text-text-muted hover:bg-elevated hover:text-text-primary'}`}><Icon className="h-4 w-4" />{label}</button>)}</nav>
        <div className="p-4 sm:p-5"><HardwareExplorer tab={tab} snapshot={snapshot} metrics={metrics} hostname={hostname} viewMode={viewMode} selectedDiskKey={selectedDiskKey} setSelectedDiskKey={setSelectedDiskKey} /></div>
      </Card>
    </>}
  </div>;
}
