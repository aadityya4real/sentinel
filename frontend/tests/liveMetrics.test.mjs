import assert from 'node:assert/strict';
import test from 'node:test';
import { appendLatestMetric, updateHostsPageFromMetric } from '../src/lib/liveMetrics.ts';

function metric(hostname, timestamp, cpu = 10) {
  return {
    hostname,
    timestamp,
    cpu_usage_percent: cpu,
    memory: { total_bytes: 100, used_bytes: 10, available_bytes: 90, used_percent: 10 },
    disks: [],
    os: 'test',
    uptime_seconds: 100,
  };
}

function page(...metrics) {
  return { limit: 100, hosts: metrics.map((item) => ({ metrics: item, status: 'stale' })) };
}

test('WebSocket broadcasts do not add excluded or otherwise unknown hosts to inventory', () => {
  const current = page(metric('windows-a', '2026-12-18T00:00:00Z'));
  const updated = updateHostsPageFromMetric(current, metric('integration-fixture', '2026-12-18T00:00:10Z'), Date.parse('2026-12-18T00:00:10Z'));
  assert.equal(updated, current);
  assert.deepEqual(updated.hosts.map((host) => host.metrics.hostname), ['windows-a']);
});

test('WebSocket updates retain the newest sample and compute stale status from telemetry time', () => {
  const current = page(metric('windows-a', '2026-12-18T00:00:00Z', 10));
  const now = Date.parse('2026-12-18T00:00:40Z');
  const updated = updateHostsPageFromMetric(current, metric('windows-a', '2026-12-18T00:00:20Z', 45), now);
  assert.equal(updated.hosts[0].metrics.cpu_usage_percent, 45);
  assert.equal(updated.hosts[0].status, 'active');

  const stale = updateHostsPageFromMetric(updated, metric('windows-a', '2026-12-18T00:00:21Z', 60), now + 30_000);
  assert.equal(stale.hosts[0].status, 'stale');
});

test('late and duplicate telemetry cannot roll back a host latest snapshot or history buffer', () => {
  const newer = metric('windows-a', '2026-12-18T00:00:20Z', 80);
  const current = page(newer);
  assert.equal(updateHostsPageFromMetric(current, metric('windows-a', '2026-12-18T00:00:10Z', 5)), current);
  const buffer = [newer];
  assert.equal(appendLatestMetric(buffer, metric('windows-a', '2026-12-18T00:00:20Z', 1), 60), buffer);
  assert.deepEqual(appendLatestMetric(buffer, metric('linux-b', '2026-12-18T00:00:15Z'), 60).map((item) => item.hostname), ['linux-b', 'windows-a']);
});
