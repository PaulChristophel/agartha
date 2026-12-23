import type { ConformityStatus } from 'src/hooks/conformity/useConformities.ts';

interface StatusInfo {
  label: string;
  color: 'success' | 'error' | 'default';
}

export const STATUSES: Record<ConformityStatus, StatusInfo> = {
  conforming: { label: 'Conforming', color: 'success' },
  non_conforming: { label: 'Non-conforming', color: 'error' },
  /** The highstate returned errors instead of states. */
  failed_to_run: { label: 'Failed to run', color: 'error' },
  no_highstate: { label: 'No highstate', color: 'default' },
};

export const STATUS_NAMES = Object.keys(STATUSES) as ConformityStatus[];
