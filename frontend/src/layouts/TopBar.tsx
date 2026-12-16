import { Menu, Sun, Moon, LogOut, ChevronRight, LayoutDashboard } from 'lucide-react';
import { Link, useLocation } from 'react-router-dom';
import { useHealth } from '@/services/api/health';
import { useClock } from '@/hooks/useClock';
import { useTheme } from '@/hooks/useTheme';
import { useAuth } from '@/services/auth';

const TITLES: Record<string, string> = {
  dashboard: 'Infrastructure overview', hosts: 'Hosts', events: 'Events', replay: 'Event replay',
  'time-machine': 'Time machine', ai: 'AI analysis', settings: 'Settings',
};

export function TopBar() {
  const { data: health, isLoading } = useHealth();
  const clock = useClock();
  const { theme, toggleTheme } = useTheme();
  const { logout } = useAuth();
  const location = useLocation();
  const section = location.pathname.split('/').filter(Boolean)[0] ?? 'dashboard';
  const title = TITLES[section] ?? (section === 'hosts' ? 'Host details' : section);
  const healthy = health?.status === 'healthy';

  return (
    <header className="sticky top-0 z-30 flex min-h-[76px] items-center justify-between gap-4 border-b border-line bg-base/90 px-4 backdrop-blur-xl sm:px-6 xl:px-8">
      <div className="flex min-w-0 items-center gap-3">
        <button onClick={() => window.dispatchEvent(new Event('sentinel:open-sidebar'))} className="grid h-9 w-9 shrink-0 place-items-center rounded-xl border border-line bg-surface text-text-secondary hover:text-text-primary lg:hidden" aria-label="Open navigation"><Menu className="h-4 w-4" /></button>
        <div className="min-w-0">
          <div className="mb-1 hidden items-center gap-1.5 text-[11px] font-medium text-text-muted sm:flex">
            <Link to="/dashboard" className="hover:text-text-secondary"><LayoutDashboard className="h-3.5 w-3.5" /></Link>
            <ChevronRight className="h-3 w-3" /><span className="capitalize">{title}</span>
          </div>
          <h1 className="truncate text-sm font-semibold text-text-primary sm:text-base">{title}</h1>
        </div>
      </div>

      <div className="flex shrink-0 items-center gap-2 sm:gap-3">
        <div className="hidden items-center gap-2 rounded-full border border-line bg-surface px-3 py-2 sm:flex">
          <span className={`h-2 w-2 rounded-full ${isLoading ? 'animate-pulse bg-amber-400' : healthy ? 'bg-emerald-500' : 'bg-rose-500'}`} />
          <span className="text-[11px] font-medium text-text-secondary">{isLoading ? 'Checking API' : healthy ? 'API operational' : 'API unavailable'}</span>
        </div>
        <span className="hidden font-mono text-xs tabular-nums text-text-muted xl:inline" aria-label="Current time">{clock}</span>
        <button onClick={toggleTheme} className="grid h-9 w-9 place-items-center rounded-xl border border-line bg-surface text-text-secondary transition hover:text-text-primary" aria-label={`Switch to ${theme === 'dark' ? 'light' : 'dark'} mode`} title={`Switch to ${theme === 'dark' ? 'light' : 'dark'} mode`}>
          {theme === 'dark' ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
        </button>
        <button onClick={() => { void logout().catch(() => undefined); }} className="flex h-9 items-center gap-2 rounded-xl border border-line bg-surface px-3 text-xs font-medium text-text-secondary transition hover:text-text-primary" aria-label="Sign out">
          <LogOut className="h-4 w-4" /><span className="hidden sm:inline">Sign out</span>
        </button>
      </div>
    </header>
  );
}
