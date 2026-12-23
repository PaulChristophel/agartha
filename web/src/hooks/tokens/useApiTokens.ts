import { useQuery } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

export interface ApiToken {
  id: number;
  name: string;
  prefix: string;
  owner: string;
  created_at: string;
  last_used_at: string | null;
  expires_at: string | null;
  /** Whether it runs jobs or only reads. */
  access: 'run' | 'read';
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
