import { useQuery, keepPreviousData } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

export interface AuditCommand {
  client: string;
  function: string;
  target?: string;
  target_type?: string;
  /** JSON, shortened and with likely secrets hidden. */
  arguments?: string;
}

export interface AuditEntry {
  id: number;
  time: string;
  username: string;
  /** False if a failed sign-in didn't name a user for certain. */
  known: boolean;
  action: string;
  summary: string;
  /** The HTTP status, or 0 until the request finishes. */
  status: number;
  client_ip: string;
  user_agent: string;
  details: {
    request?: string;
    method?: string;
    reason?: string;
    forwarded_for?: string;
    commands?: AuditCommand[];
    jids?: string[];
  };
}

export interface AuditQuery {
  search?: string;
  category?: string;
  failed?: true;
  since?: string;
  until?: string;
  page: number;
  per_page: number;
}

export const useAuditLog = (params: AuditQuery, enabled: boolean) =>
  useQuery({
    queryKey: queryKeys.auditLog.list(params),
    enabled,
    placeholderData: keepPreviousData,
    queryFn: async ({ signal }) =>
      (
        await apiClient.get<{ count: number; results: AuditEntry[] }>('/api/v1/audit_log', {
          params,
          signal,
        })
      ).data,
  });
