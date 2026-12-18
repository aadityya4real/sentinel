import assert from 'node:assert/strict';
import test from 'node:test';
import { withMockFallback, withMockMutationFallback } from '../src/services/mock/index.ts';

test('live mode preserves the real API error instead of replacing it with a generic fallback error', async () => {
  const apiError = Object.assign(new Error('Request failed (503)'), { status: 503, code: 'dashboard_unavailable' });
  await assert.rejects(
    withMockFallback(['overview'], async () => { throw apiError; }, () => ({ fake: true }), {
      enabled: false,
      isEmpty: () => false,
    }),
    (error) => error === apiError,
  );
  await assert.rejects(
    withMockMutationFallback(async () => { throw apiError; }, () => ({ fake: true }), { enabled: false }),
    (error) => error === apiError,
  );
});

test('mock values remain gated behind the explicit enabled setting', async () => {
  assert.deepEqual(
    await withMockFallback(['hosts'], async () => [], () => ['sample'], { enabled: true, isEmpty: (value) => value.length === 0 }),
    ['sample'],
  );
  assert.deepEqual(
    await withMockFallback(['hosts'], async () => { throw new Error('offline'); }, () => ['sample'], { enabled: true, isEmpty: () => false }),
    ['sample'],
  );
});
