import { useQuery } from '@tanstack/react-query';
import { useQueries } from '@tanstack/react-query';
import { apiGet, USE_MOCK_DATA } from '@/services/http';
import { withMockFallback } from '@/services/mock';
import { mockOverview, mockHostsPage } from '@/services/mock/dashboard';
import type { Overview, HostsPage, History } from '@/types/api';
import { getRefreshInterval } from './refresh';

async function fetchOverview(): Promise<Overview> {
  return apiGet<Overview>('/api/v1/dashboard/overview');
}

async function fetchHosts(limit = 100): Promise<HostsPage> {
  return apiGet<HostsPage>('/api/v1/dashboard/hosts', { limit });
}

async function fetchHistory(hostname: string, limit = 300): Promise<History> {
  return apiGet<History>(`/api/v1/dashboard/hosts/${encodeURIComponent(hostname)}/metrics`, { limit });
}

async function fetchHistoryRange(hostname: string, from: string, to: string, limit: number): Promise<History> {
  return apiGet<History>(`/api/v1/dashboard/hosts/${encodeURIComponent(hostname)}/metrics`, { from, to, limit });
}

function isEmptyOverview(data: Overview): boolean {
  return data.total_hosts === 0;
}

function isEmptyHosts(data: HostsPage): boolean {
  return data.hosts.length === 0;
}

export function useOverview() {
  return useQuery({
    queryKey: ['dashboard', 'overview'],
    queryFn: () =>
      withMockFallback(['dashboard', 'overview'], fetchOverview, mockOverview, {
        enabled: USE_MOCK_DATA,
        isEmpty: isEmptyOverview,
      }),
    refetchInterval: () => getRefreshInterval(),
  });
}

export function useHosts(limit = 100) {
  return useQuery({
    queryKey: ['dashboard', 'hosts', limit],
    queryFn: () =>
      withMockFallback(['dashboard', 'hosts'], () => fetchHosts(limit), mockHostsPage, {
        enabled: USE_MOCK_DATA,
        isEmpty: isEmptyHosts,
      }),
    refetchInterval: () => getRefreshInterval(),
  });
}

export function useHistory(hostname: string, limit = 300, refetchInterval: number | false = false) {
  return useQuery({
    queryKey: ['dashboard', 'hosts', hostname, 'history', limit],
    queryFn: () => fetchHistory(hostname, limit),
    enabled: !!hostname,
    refetchInterval,
  });
}

/** Historical snapshots for one host and an explicit bounded time range. */
export function useHistoryRange(hostname: string, from: string, to: string, limit = 1000) {
  return useQuery({
    queryKey: ['dashboard', 'hosts', hostname, 'history-range', from, to, limit],
    queryFn: () => fetchHistoryRange(hostname, from, to, limit),
    enabled: !!hostname && !!from && !!to,
    staleTime: 30_000,
    placeholderData: (previousData) => previousData?.hostname === hostname ? previousData : undefined,
  });
}

export function useHistories(hostnames: string[], limit = 300, refetchInterval: number | false = false) {
  return useQueries({
    queries: hostnames.map((hostname) => ({
      queryKey: ['dashboard', 'hosts', hostname, 'history', limit],
      queryFn: () => fetchHistory(hostname, limit),
      enabled: !!hostname,
      refetchInterval,
    })),
  });
}
