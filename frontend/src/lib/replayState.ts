import type { History, Metrics } from '@/types/api';

export const PLAYBACK_SPEEDS = [0.5, 1, 2, 4] as const;
export type PlaybackSpeed = (typeof PLAYBACK_SPEEDS)[number];

export const MAX_REPLAY_RANGE_MS = 7 * 24 * 60 * 60 * 1000;
export const REPLAY_HISTORY_LIMIT = 1000;

export function playbackDelayMs(speed: PlaybackSpeed): number {
  return 1000 / speed;
}

export function clampSnapshotIndex(index: number, count: number): number {
  if (count <= 0) return 0;
  return Math.min(Math.max(Math.trunc(index), 0), count - 1);
}

export function advanceSnapshotIndex(index: number, count: number): { index: number; finished: boolean } {
  const current = clampSnapshotIndex(index, count);
  if (count <= 1 || current >= count - 1) return { index: current, finished: true };
  return { index: current + 1, finished: false };
}

/** Keep replay data scoped to the selected host and ordered by observation time. */
export function metricsForReplay(history: History | undefined, hostname: string): Metrics[] {
  if (!history || !hostname || history.hostname !== hostname) return [];
  return history.metrics
    .filter((metric) => metric.hostname === hostname)
    .slice()
    .sort((left, right) => Date.parse(left.timestamp) - Date.parse(right.timestamp));
}

export function localDateTimeToIso(value: string): string | undefined {
  if (!value) return undefined;
  const milliseconds = new Date(value).getTime();
  return Number.isFinite(milliseconds) ? new Date(milliseconds).toISOString() : undefined;
}

export function isoToLocalDateTime(value: string): string {
  const date = new Date(value);
  if (!Number.isFinite(date.getTime())) return '';
  const local = new Date(date.getTime() - date.getTimezoneOffset() * 60_000);
  return local.toISOString().slice(0, 16);
}

export function validateReplayRange(from: string, to: string, now = Date.now()): string | undefined {
  const fromMs = new Date(from).getTime();
  const toMs = new Date(to).getTime();
  if (!Number.isFinite(fromMs) || !Number.isFinite(toMs)) return 'Choose a valid start and end date.';
  if (fromMs >= toMs) return 'The end time must be after the start time.';
  if (toMs > now) return 'The end time cannot be in the future.';
  if (toMs - fromMs > MAX_REPLAY_RANGE_MS) return 'Choose a range of seven days or less.';
  return undefined;
}

export function formatReplayTimestamp(timestamp: string): string {
  const date = new Date(timestamp);
  if (!Number.isFinite(date.getTime())) return 'Timestamp unavailable';
  return new Intl.DateTimeFormat(undefined, {
    dateStyle: 'medium',
    timeStyle: 'medium',
  }).format(date);
}
