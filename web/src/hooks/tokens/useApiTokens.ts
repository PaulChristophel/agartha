import { useQuery } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

/** What a token for chosen actions can be allowed to do, with the Salt permission that its owner needs. */
export const TOKEN_ACTIONS = {
  'key.list': { label: 'List minion keys', permission: '@wheel key.list_all' },
  'key.accept': { label: 'Accept minion keys', permission: '@wheel key.accept' },
  'key.reject': { label: 'Reject minion keys', permission: '@wheel key.reject' },
  'key.delete': { label: 'Delete minion keys', permission: '@wheel key.delete' },
  'cache.read': {
    label: 'Read Salt’s cache, with all grains and pillar',
    permission: '@runner cache.fetch',
  },
  'cache.delete': {
    label: 'Delete minions from Salt’s cache',
    permission: '@runner cache.flush',
  },
} as const;

export type TokenAction = keyof typeof TOKEN_ACTIONS;

export interface ApiToken {
  id: number;
  name: string;
  prefix: string;
  owner: string;
  created_at: string;
  last_used_at: string | null;
  expires_at: string | null;
  /** Whether it runs jobs, only reads or can only do the chosen actions. */
  access: 'run' | 'read' | 'actions';
  actions: TokenAction[];
  /** The only saved jobs that it can run, if there are any. */
  saved_job_ids: number[];
  /** Whether a token that reads can also read pillar. */
  pillar: boolean;
  /** Set when the list arrives, since pages must not read the clock while they render. */
  expired?: boolean;
  /** Also set then: whether it expires within a week. */
  expiresSoon?: boolean;
}

export const TOKENS_URL = '/api/v1/tokens';

const WEEK = 7 * 24 * 60 * 60_000;

/** The saved jobs that a service account can use, for superusers. */
export const useServiceJobs = (account: number) =>
  useQuery({
    queryKey: queryKeys.tokens.jobs(account),
    queryFn: async ({ signal }) =>
      (
        await apiClient.get<{ id: number; name: string }[]>(`${TOKENS_URL}/jobs`, {
          params: { user_id: account },
          signal,
        })
      ).data,
    enabled: account !== 0,
  });

/** The user's API tokens, or with everyone set, those of all users. */
export const useApiTokens = (everyone = false) =>
  useQuery({
    queryKey: queryKeys.tokens.list(everyone),
    queryFn: async ({ signal }) => {
      const tokens = (
        await apiClient.get<ApiToken[]>(TOKENS_URL, {
          params: everyone ? { all: true } : {},
          signal,
        })
      ).data;
      const now = Date.now();
      return tokens.map((token) => {
        const left = token.expires_at === null ? Infinity : Date.parse(token.expires_at) - now;
        return { ...token, expired: left < 0, expiresSoon: left >= 0 && left < WEEK };
      });
    },
  });
