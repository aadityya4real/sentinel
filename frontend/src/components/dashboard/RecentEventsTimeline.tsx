import { motion } from 'framer-motion';
import { EmptyState } from '@/components/ui/EmptyState';
import { eventTimestampValue, formatEventHost, formatEventTimestamp, formatEventTitle } from '@/lib/recentEvents';
import type { Event } from '@/types/api';

interface TimelineEntryProps {
  event: Event;
  index: number;
}

interface RecentEventsTimelineProps {
  events: Event[];
  isLoading?: boolean;
  isUnavailable?: boolean;
}

function eventIndicatorColor(type: string): string {
  const normalized = type.toLowerCase();
  if (/error|failed|critical|unhealthy/.test(normalized)) return 'bg-rose-400';
  if (/warning|degraded/.test(normalized)) return 'bg-amber-400';
  if (/recovered|healthy|connected/.test(normalized)) return 'bg-emerald-400';
  return 'bg-accent-bright';
}

export function TimelineEntry({ event, index }: TimelineEntryProps) {
  const title = formatEventTitle(event.type);
  const hostname = formatEventHost(event.subject_id);
  const timestampValue = eventTimestampValue(event.occurred_at, event.recorded_at);

  return (
    <motion.div
      initial={{ opacity: 0, x: -4 }}
      animate={{ opacity: 1, x: 0 }}
      transition={{ delay: index * 0.03 }}
      title={event.key || undefined}
      className="group flex min-w-0 items-start gap-3 border-b border-line py-3 last:border-b-0 last:pb-0"
    >
      <span aria-hidden="true" className={`mt-1.5 h-2 w-2 shrink-0 rounded-full ring-4 ring-surface ${eventIndicatorColor(event.type)}`} />
      <div className="flex min-w-0 flex-1 flex-col gap-1 sm:flex-row sm:items-start sm:justify-between sm:gap-3">
        <div className="min-w-0 flex-1">
          <p className="break-words text-sm font-medium leading-snug text-text-primary [overflow-wrap:anywhere]">
            {title}
          </p>
          <p className="mt-1 break-words text-xs leading-relaxed text-text-muted [overflow-wrap:anywhere]">
            {hostname}
          </p>
        </div>
        <time
          dateTime={timestampValue || undefined}
          className="min-w-0 text-xs leading-relaxed text-text-muted tabular-nums transition-colors group-hover:text-text-secondary sm:w-36 sm:shrink-0 sm:text-right [overflow-wrap:anywhere]"
        >
          {formatEventTimestamp(timestampValue)}
        </time>
      </div>
    </motion.div>
  );
}

export function RecentEventsTimeline({ events, isLoading, isUnavailable = false }: RecentEventsTimelineProps) {
  if (isLoading) {
    return <RecentEventsSkeleton />;
  }

  if (!events.length && isUnavailable) {
    return (
      <div className="card min-w-0 overflow-hidden p-5">
        <h3 className="mb-3 text-sm font-medium text-text-primary">Recent Events</h3>
        <p className="text-sm text-rose-400">Events unavailable</p>
      </div>
    );
  }

  if (!events.length) {
    return (
      <div className="card min-w-0 overflow-hidden p-5">
        <EmptyState title="No events" description="Events will appear here as agents start reporting." />
      </div>
    );
  }

  return (
    <div className="card min-w-0 overflow-hidden p-5">
      <h3 className="mb-3 text-sm font-medium text-text-primary">Recent Events</h3>
      <div className="max-h-[320px] min-w-0 overflow-x-hidden overflow-y-auto pr-1 scrollbar-thin">
        {events.map((event, i) => (
          <TimelineEntry key={event.id} event={event} index={i} />
        ))}
      </div>
    </div>
  );
}

function RecentEventsSkeleton() {
  return (
    <div className="card min-w-0 overflow-hidden p-5 space-y-4">
      <div className="h-4 w-24 rounded bg-elevated animate-shimmer" style={{ backgroundImage: 'linear-gradient(90deg, transparent, rgba(139,92,246,0.06), transparent)', backgroundSize: '200% 100%' }} />
      {Array.from({ length: 5 }).map((_, i) => (
        <div key={i} className="flex min-w-0 items-start gap-3">
          <div className="mt-2 h-2 w-2 shrink-0 rounded-full bg-elevated" />
          <div className="min-w-0 flex-1 space-y-2">
            <div className="h-3 w-16 rounded bg-elevated animate-shimmer" style={{ backgroundImage: 'linear-gradient(90deg, transparent, rgba(139,92,246,0.06), transparent)', backgroundSize: '200% 100%' }} />
            <div className="h-3 w-40 max-w-full rounded bg-elevated animate-shimmer" style={{ backgroundImage: 'linear-gradient(90deg, transparent, rgba(139,92,246,0.06), transparent)', backgroundSize: '200% 100%' }} />
          </div>
        </div>
      ))}
    </div>
  );
}
