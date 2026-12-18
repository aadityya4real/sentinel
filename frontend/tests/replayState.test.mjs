import assert from 'node:assert/strict';
import test from 'node:test';
import {
  advanceSnapshotIndex,
  clampSnapshotIndex,
  metricsForReplay,
  playbackDelayMs,
  validateReplayRange,
} from '../src/lib/replayState.ts';

const sample = (hostname, timestamp, extra = {}) => ({
  hostname,
  timestamp,
  cpu_usage_percent: 12,
  memory: { total_bytes: 100, used_bytes: 20, available_bytes: 80, used_percent: 20 },
  disks: [],
  os: 'linux',
  uptime_seconds: 10,
  ...extra,
});

test('playback speed maps to predictable timer delays', () => {
  assert.equal(playbackDelayMs(0.5), 2000);
  assert.equal(playbackDelayMs(1), 1000);
  assert.equal(playbackDelayMs(2), 500);
  assert.equal(playbackDelayMs(4), 250);
});

test('seek indices clamp safely and playback stops at the final snapshot', () => {
  assert.equal(clampSnapshotIndex(-2, 3), 0);
  assert.equal(clampSnapshotIndex(8, 3), 2);
  assert.deepEqual(advanceSnapshotIndex(0, 3), { index: 1, finished: false });
  assert.deepEqual(advanceSnapshotIndex(2, 3), { index: 2, finished: true });
  assert.deepEqual(advanceSnapshotIndex(0, 0), { index: 0, finished: true });
});

test('history remains isolated to one host, ordered, and accepts older snapshots without GPUs', () => {
  const history = {
    hostname: 'windows-a',
    metrics: [
      sample('ubuntu-b', '2026-01-01T00:00:00Z'),
      sample('windows-a', '2026-01-01T00:02:00Z'),
      sample('windows-a', '2026-01-01T00:01:00Z'),
    ],
  };
  const result = metricsForReplay(history, 'windows-a');
  assert.deepEqual(result.map((metric) => metric.timestamp), ['2026-01-01T00:01:00Z', '2026-01-01T00:02:00Z']);
  assert.equal(result[0].gpus, undefined);
  assert.deepEqual(metricsForReplay(history, 'ubuntu-b'), []);
});

test('range validation rejects future, reversed and oversized ranges', () => {
  const now = Date.parse('2026-12-18T00:00:00Z');
  assert.match(validateReplayRange('2026-12-17T00:00:00Z', '2026-12-16T00:00:00Z', now), /after/);
  assert.match(validateReplayRange('2026-12-17T00:00:00Z', '2026-12-18T01:00:00Z', now), /future/);
  assert.match(validateReplayRange('2026-12-01T00:00:00Z', '2026-12-10T00:00:00Z', now), /seven days/);
  assert.equal(validateReplayRange('2026-12-17T00:00:00Z', '2026-12-18T00:00:00Z', now), undefined);
});
