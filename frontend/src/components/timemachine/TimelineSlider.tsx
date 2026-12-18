interface TimelineSliderProps {
  min: number;
  max: number;
  value: number;
  onChange: (value: number) => void;
  step?: number;
  startLabel?: string;
  endLabel?: string;
  currentLabel?: string;
  disabled?: boolean;
}

function formatTick(ts: number): string {
  return new Date(ts).toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit' });
}

export function TimelineSlider({
  min,
  max,
  value,
  onChange,
  step = 1,
  startLabel,
  endLabel,
  currentLabel,
  disabled = false,
}: TimelineSliderProps) {
  const range = max - min;
  const pct = range > 0 ? ((value - min) / range) * 100 : 0;

  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between gap-4 text-xs text-text-muted">
        <span>{startLabel ?? new Date(min).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })}</span>
        <span>{endLabel ?? new Date(max).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })}</span>
      </div>
      <div className="relative">
        <input
          type="range"
          min={min}
          max={max}
          value={value}
          step={step}
          onChange={(e) => onChange(Number(e.target.value))}
          disabled={disabled || range <= 0}
          className="h-2 w-full cursor-pointer appearance-none rounded-full bg-line outline-none accent-accent disabled:cursor-not-allowed disabled:opacity-50"
          style={{
            background: `linear-gradient(to right, var(--accent) ${pct}%, var(--border-line) ${pct}%)`,
          }}
          aria-label="Historical snapshot position"
        />
      </div>
      <p className="text-center font-mono text-sm tabular-nums text-accent">
        {currentLabel ?? formatTick(value)}
      </p>
    </div>
  );
}
