import assert from 'node:assert/strict';
import test from 'node:test';
import {
  diskHistoryPoints,
  gpuDevicesForHosts,
  gpuHistoryPoints,
  metricHistoryPoints,
  metricsForHost,
} from '../src/lib/dashboardHistory.ts';

function metric(hostname, timestamp, overrides = {}) {
  return {
    hostname,
    timestamp,
    cpu_usage_percent: overrides.cpu ?? 0,
    memory: { used_percent: overrides.memory ?? 0 },
    disks: overrides.disks ?? [],
    gpus: overrides.gpus,
  };
}

test('history data is limited to the requested host and rejects a mismatched response', () => {
  const windows = metric('windows-demo', '2026-12-18T12:00:00Z', { cpu: 25 });
  const linux = metric('linux-demo', '2026-12-18T12:00:05Z', { cpu: 70 });
  const result = metricsForHost({ hostname: 'windows-demo', metrics: [windows, linux] }, 'windows-demo');
  assert.deepEqual(result, [windows]);
  assert.deepEqual(metricsForHost({ hostname: 'linux-demo', metrics: [linux] }, 'windows-demo'), []);
  assert.deepEqual(metricsForHost(undefined, 'windows-demo'), []);
});

test('disk history remains on the latest selected filesystem and skips missing samples', () => {
  const selected = { path: '/', filesystem: 'ext4', total_bytes: 1000, used_bytes: 200, used_percent: 20 };
  const first = metric('linux-demo', '2026-12-18T12:00:00Z', {
    disks: [selected, { path: '/data', filesystem: 'ext4', total_bytes: 5000, used_bytes: 3000, used_percent: 60 }],
  });
  const second = metric('linux-demo', '2026-12-18T12:00:05Z', {
    disks: [{ ...selected, used_bytes: 400, used_percent: 40 }],
  });
  const missing = metric('linux-demo', '2026-12-18T12:00:10Z', {
    disks: [{ path: '/data', filesystem: 'ext4', total_bytes: 5000, used_bytes: 3500, used_percent: 70 }],
  });
  const points = diskHistoryPoints([first, second, missing], selected, 'linux-demo');
  assert.deepEqual(points.map(({ value }) => value), [20, 40]);
  assert.ok(points.every(({ detail }) => detail === 'linux-demo · ext4 · /'));
  assert.deepEqual(diskHistoryPoints([first], undefined, 'linux-demo'), []);
});

test('CPU and memory history omit unavailable samples instead of plotting zero', () => {
  const samples = [
    { hostname: 'partial-host', timestamp: '2026-12-18T12:00:00Z', disks: [] },
    { hostname: 'partial-host', timestamp: '2026-12-18T12:00:05Z', cpu_usage_percent: 0, disks: [] },
    { hostname: 'partial-host', timestamp: '2026-12-18T12:00:10Z', memory: { used_percent: 0 }, disks: [] },
    { hostname: 'partial-host', timestamp: '2026-12-18T12:00:15Z', cpu_usage_percent: 25, memory: { used_percent: 40 }, disks: [] },
  ];
  assert.deepEqual(metricHistoryPoints(samples, 'cpu').map(({ value }) => value), [0, 25]);
  assert.deepEqual(metricHistoryPoints(samples, 'memory').map(({ value }) => value), [0, 40]);
});

test('GPU snapshots with the same device ID stay separate by host and missing sensors create gaps', () => {
  const windowsGPU = { index: 0, device_id: 'nvidia:shared', name: 'GPU', vendor: 'nvidia', model: 'GPU', utilization_percent: 25, memory_used_bytes: 250, memory_total_bytes: 1000 };
  const linuxGPU = { ...windowsGPU, utilization_percent: 80, memory_used_bytes: 800 };
  const windows = metric('windows-demo', '2026-12-18T12:00:00Z', { gpus: [windowsGPU, { ...windowsGPU, index: 1, device_id: 'nvidia:windows-1' }] });
  const linux = metric('linux-demo', '2026-12-18T12:00:00Z', { gpus: [linuxGPU, { ...linuxGPU, index: 1, device_id: 'nvidia:linux-1' }] });
  const hosts = [{ metrics: windows }, { metrics: linux }];
  assert.deepEqual(gpuDevicesForHosts(hosts).map(({ hostname }) => hostname), ['windows-demo', 'windows-demo', 'linux-demo', 'linux-demo']);
  const mixed = [windows, linux, metric('windows-demo', '2026-12-18T12:00:05Z', { gpus: [{ ...windowsGPU, utilization_percent: undefined, memory_used_bytes: undefined, memory_total_bytes: undefined }] })];
  assert.deepEqual(gpuHistoryPoints(mixed, 'windows-demo', 'nvidia:shared', 'utilization_percent').map(({ value }) => value), [25]);
  assert.deepEqual(gpuHistoryPoints(mixed, 'linux-demo', 'nvidia:shared', 'memory_percent').map(({ value }) => value), [80]);
  assert.deepEqual(gpuHistoryPoints([], 'windows-demo', 'nvidia:shared', 'utilization_percent'), []);
});
