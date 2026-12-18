export function formatEventTitle(type?: string | null): string {
  const parts = type?.split('.').filter(Boolean).slice(-2) ?? [];
  if (!parts.length) return 'Event update';
  return parts
    .join(' ')
    .split(/[_-]+/)
    .filter(Boolean)
    .flatMap((part) => part.split(/\s+/))
    .map((part) => {
      const word = part.toLowerCase();
      if (['cpu', 'gpu', 'io', 'http', 'https'].includes(word)) return word.toUpperCase();
      return part.charAt(0).toUpperCase() + part.slice(1);
    })
    .join(' ');
}

export function formatEventHost(hostname?: string | null): string {
  return hostname?.trim() || 'Unknown host';
}

export function eventTimestampValue(occurredAt?: string | null, recordedAt?: string | null): string | undefined {
  return occurredAt || recordedAt || undefined;
}

export function formatEventTimestamp(value?: string | null): string {
  if (!value) return 'Time unavailable';
  const date = new Date(value);
  if (!Number.isFinite(date.getTime())) return 'Time unavailable';
  return date.toLocaleString('en-US', { dateStyle: 'medium', timeStyle: 'short' });
}
