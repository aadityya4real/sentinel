import { useEffect, useState } from 'react';
import { NavLink } from 'react-router-dom';
import {
  Shield, LayoutDashboard, Server, Activity, History, Clock, Brain, Settings,
  PanelLeftClose, PanelLeft, X,
} from 'lucide-react';
import { cn } from '@/lib/cn';

const navItems = [
  { label: 'Overview', path: '/dashboard', icon: LayoutDashboard },
  { label: 'Hosts', path: '/hosts', icon: Server },
  { label: 'Events', path: '/events', icon: Activity },
  { label: 'Replay', path: '/replay', icon: History },
  { label: 'Time Machine', path: '/time-machine', icon: Clock },
  { label: 'AI analysis', path: '/ai', icon: Brain },
];

export function Sidebar() {
  const [collapsed, setCollapsed] = useState(false);
  const [mobileOpen, setMobileOpen] = useState(false);

  useEffect(() => {
    const open = () => setMobileOpen(true);
    window.addEventListener('sentinel:open-sidebar', open);
    return () => window.removeEventListener('sentinel:open-sidebar', open);
  }, []);

  return (
    <>
      {mobileOpen && <button aria-label="Close navigation" onClick={() => setMobileOpen(false)} className="fixed inset-0 z-40 bg-slate-950/40 backdrop-blur-sm lg:hidden" />}
      <aside className={cn(
        'fixed inset-y-0 left-0 z-50 flex w-64 flex-col border-r border-line bg-surface transition-[width,transform] duration-200 lg:static lg:z-auto lg:h-screen lg:translate-x-0',
        collapsed && 'lg:w-[76px]',
        mobileOpen ? 'translate-x-0' : '-translate-x-full lg:translate-x-0',
      )}>
        <div className="flex h-[76px] shrink-0 items-center gap-3 border-b border-line px-5">
          <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-2xl bg-gradient-to-br from-indigo-500 to-violet-600 text-white shadow-glow">
            <Shield className="h-5 w-5" />
          </div>
          <div className={cn('min-w-0 flex-1', collapsed && 'lg:hidden')}>
            <p className="text-[15px] font-bold tracking-[0.16em] text-text-primary">SENTINEL</p>
            <p className="mt-0.5 text-[10px] font-medium uppercase tracking-[0.18em] text-text-muted">Infrastructure</p>
          </div>
          <button onClick={() => setMobileOpen(false)} className="rounded-lg p-2 text-text-muted hover:bg-elevated lg:hidden" aria-label="Close navigation"><X className="h-4 w-4" /></button>
        </div>

        <div className={cn('px-5 pb-2 pt-7 text-[10px] font-semibold uppercase tracking-[0.16em] text-text-muted', collapsed && 'lg:hidden')}>Workspace</div>
        <nav aria-label="Main navigation" className="flex-1 space-y-1 overflow-y-auto px-3 pb-4">
          {navItems.map((item) => {
            const Icon = item.icon;
            return <NavLink key={item.path} to={item.path} onClick={() => setMobileOpen(false)} className={({ isActive }) => cn(
              'group relative flex items-center gap-3 rounded-xl px-3 py-2.5 text-[13px] font-medium transition-colors',
              collapsed && 'lg:justify-center lg:px-2',
              isActive ? 'bg-accent/10 text-accent-bright' : 'text-text-secondary hover:bg-elevated hover:text-text-primary',
            )} title={collapsed ? item.label : undefined}>
              {({ isActive }) => <>
                {isActive && <span className="absolute bottom-2 left-0 top-2 w-[3px] rounded-r-full bg-accent" />}
                <Icon className="h-[18px] w-[18px] shrink-0" />
                <span className={cn(collapsed && 'lg:hidden')}>{item.label}</span>
              </>}
            </NavLink>;
          })}
        </nav>

        <div className="border-t border-line p-3">
          <NavLink to="/settings" onClick={() => setMobileOpen(false)} className={({ isActive }) => cn('flex items-center gap-3 rounded-xl px-3 py-2.5 text-[13px] font-medium', collapsed && 'lg:justify-center lg:px-2', isActive ? 'bg-accent/10 text-accent-bright' : 'text-text-secondary hover:bg-elevated hover:text-text-primary')} title={collapsed ? 'Settings' : undefined}>
            <Settings className="h-[18px] w-[18px] shrink-0" /><span className={cn(collapsed && 'lg:hidden')}>Settings</span>
          </NavLink>
          <button onClick={() => setCollapsed((value) => !value)} className="mt-2 hidden h-10 w-full items-center gap-3 rounded-xl px-3 text-xs font-medium text-text-muted transition-colors hover:bg-elevated hover:text-text-primary lg:flex" aria-label={collapsed ? 'Expand sidebar' : 'Collapse sidebar'}>
            {collapsed ? <PanelLeft className="h-4 w-4" /> : <><PanelLeftClose className="h-4 w-4" /><span>Collapse sidebar</span></>}
          </button>
        </div>
      </aside>
    </>
  );
}
