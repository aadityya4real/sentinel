import assert from 'node:assert/strict';
import test from 'node:test';
import { gpuDeviceTypeLabel, gpuMemoryTypeLabel } from '../src/lib/gpuLabels.ts';

test('GPU cards distinguish integrated shared memory from discrete dedicated VRAM', () => {
  const intel = { device_type: 'integrated', memory_type: 'shared' };
  const nvidia = { device_type: 'discrete', memory_type: 'dedicated' };
  assert.equal(gpuDeviceTypeLabel(intel), 'Integrated GPU');
  assert.equal(gpuMemoryTypeLabel(intel), 'Shared system memory');
  assert.equal(gpuDeviceTypeLabel(nvidia), 'Dedicated GPU');
  assert.equal(gpuMemoryTypeLabel(nvidia), 'Dedicated VRAM');
});

test('legacy GPU records retain generic labels when classification is absent', () => {
  assert.equal(gpuDeviceTypeLabel({}), 'GPU');
  assert.equal(gpuMemoryTypeLabel({}), 'GPU memory');
});
