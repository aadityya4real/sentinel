import assert from 'node:assert/strict';
import test from 'node:test';
import {
  eventTimestampValue,
  formatEventHost,
  formatEventTimestamp,
  formatEventTitle,
} from '../src/lib/recentEvents.ts';

test('event titles stay concise across event types and have a missing-type fallback', () => {
  assert.equal(formatEventTitle('host.cpu.threshold_exceeded'), 'CPU Threshold Exceeded');
  assert.equal(formatEventTitle('gpu.temperature.warning'), 'Temperature Warning');
  assert.equal(formatEventTitle(''), 'Event update');
});

test('hostnames preserve their value while missing names receive a readable fallback', () => {
  const longHostname = 'very-long-hostname-for-a-narrow-mobile-dashboard.example.internal';
  assert.equal(formatEventHost(longHostname), longHostname);
  assert.equal(formatEventHost('   '), 'Unknown host');
  assert.equal(formatEventHost(null), 'Unknown host');
});

test('timestamps use the event time, fall back to recorded time, and handle invalid values', () => {
  assert.equal(eventTimestampValue('2026-12-18T10:30:00Z', '2026-12-18T10:31:00Z'), '2026-12-18T10:30:00Z');
  assert.equal(eventTimestampValue('', '2026-12-18T10:31:00Z'), '2026-12-18T10:31:00Z');
  assert.equal(eventTimestampValue('', ''), undefined);
  assert.notEqual(formatEventTimestamp('2026-12-18T10:30:00Z'), 'Time unavailable');
  assert.ok(formatEventTimestamp('2026-12-18T10:30:00.123456789Z').length < 40);
  assert.equal(formatEventTimestamp('not a timestamp'), 'Time unavailable');
  assert.equal(formatEventTimestamp(undefined), 'Time unavailable');
});
