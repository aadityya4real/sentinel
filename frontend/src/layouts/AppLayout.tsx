import { Outlet } from 'react-router-dom';
import { Sidebar } from './Sidebar';
import { TopBar } from './TopBar';
import { USE_MOCK_DATA } from '@/config/env';

export function AppLayout() {
  return (
    <div className="flex min-h-screen overflow-hidden bg-base lg:h-screen">
      <Sidebar />
      <div className="flex flex-1 flex-col overflow-hidden">
        <TopBar />
        {USE_MOCK_DATA && <div role="status" className="border-b border-violet-500/30 bg-violet-500/10 px-4 py-2 text-center text-xs font-medium text-violet-500 sm:px-6">
          Demo data is enabled. Dashboard, event, replay, or live-stream views may show generated sample data.
        </div>}
        <main className="min-w-0 flex-1 overflow-y-auto p-4 sm:p-6 xl:px-8 xl:py-7">
          <Outlet />
        </main>
      </div>
    </div>
  );
}
