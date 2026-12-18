import { SkipBack, Play, Pause, SkipForward } from 'lucide-react';
import { PLAYBACK_SPEEDS, type PlaybackSpeed } from '@/lib/replayState';

interface ReplayControlsProps {
  isPlaying: boolean;
  onPlay: () => void;
  onPause: () => void;
  onPrev: () => void;
  onNext: () => void;
  canPrev: boolean;
  canNext: boolean;
  speed: PlaybackSpeed;
  onSpeedChange: (speed: PlaybackSpeed) => void;
}

export function ReplayControls({ isPlaying, onPlay, onPause, onPrev, onNext, canPrev, canNext, speed, onSpeedChange }: ReplayControlsProps) {
  return (
    <div className="flex flex-wrap items-center justify-center gap-3">
      <button
        type="button"
        onClick={onPrev}
        disabled={!canPrev}
        className="flex h-10 w-10 items-center justify-center rounded-lg border border-line bg-surface text-text-secondary transition-colors hover:bg-elevated disabled:opacity-30"
        aria-label="Previous snapshot"
      >
        <SkipBack className="h-4 w-4" />
      </button>

      {isPlaying ? (
        <button
          type="button"
          onClick={onPause}
          className="flex h-12 w-12 items-center justify-center rounded-full bg-accent text-white shadow-glow transition-transform hover:scale-105"
          aria-label="Pause"
        >
          <Pause className="h-5 w-5" />
        </button>
      ) : (
        <button
          type="button"
          onClick={onPlay}
          className="flex h-12 w-12 items-center justify-center rounded-full bg-accent text-white shadow-glow transition-transform hover:scale-105"
          aria-label="Play"
        >
          <Play className="ml-0.5 h-5 w-5" />
        </button>
      )}

      <button
        type="button"
        onClick={onNext}
        disabled={!canNext}
        className="flex h-10 w-10 items-center justify-center rounded-lg border border-line bg-surface text-text-secondary transition-colors hover:bg-elevated disabled:opacity-30"
        aria-label="Next snapshot"
      >
        <SkipForward className="h-4 w-4" />
      </button>

      <label className="flex items-center gap-2 text-xs text-text-muted">
        <span>Speed</span>
        <select
          value={speed}
          onChange={(event) => onSpeedChange(Number(event.target.value) as PlaybackSpeed)}
          className="h-9 rounded-lg border border-line bg-surface px-2 text-sm text-text-primary focus:border-accent focus:outline-none"
          aria-label="Playback speed"
        >
          {PLAYBACK_SPEEDS.map((option) => <option key={option} value={option}>{option}×</option>)}
        </select>
      </label>
    </div>
  );
}
