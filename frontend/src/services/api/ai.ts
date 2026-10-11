import { useMutation } from '@tanstack/react-query';
import { apiPost } from '@/services/http';
import type { Analysis, IncidentRequest } from '@/types/api';

async function analyzeIncident(req: IncidentRequest): Promise<Analysis> {
  return apiPost<Analysis>('/api/v1/ai/incidents/analyze', req);
}

export function useAnalyzeIncident() {
  return useMutation({ mutationFn: analyzeIncident });
}
