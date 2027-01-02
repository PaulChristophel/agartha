import { useQuery } from '@tanstack/react-query';

import { apiClient } from './client.ts';
import { queryKeys } from './queryKeys.ts';

export interface Release {
  version: string;
  date: string;
  /** The release's sections in Markdown. */
  notes: string;
}

export interface Update {
  version: string;
  url: string;
  /** The releases after the running one, newest first. */
  releases: Release[] | null;
}

export interface Changelog {
  /** The running version, or empty for a development build. */
  running: string;
  releases: Release[];
  update_check: boolean;
  update?: Update;
  checked_at?: string;
}

/** The server asks GitHub once a day, so the page needn't ask more than hourly. */
export const useChangelog = () =>
  useQuery({
    queryKey: queryKeys.versions.changelog(),
    queryFn: async ({ signal }) =>
      (await apiClient.get<Changelog>('/api/v1/changelog', { signal })).data,
    staleTime: 60 * 60 * 1000,
  });
