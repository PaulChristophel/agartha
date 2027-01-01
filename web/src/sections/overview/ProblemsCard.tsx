import React from 'react';
import { useQuery } from '@tanstack/react-query';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

import CardList from './CardList.tsx';
import DashboardCard from './DashboardCard.tsx';

type Kind = 'quiet' | 'conformity' | 'key' | 'failures';

interface Alerts {
  /** Kinds that the user may not see are missing. */
  counts: Partial<Record<Kind, number>>;
  quiet_days: number;
  alerts: { kind: Kind; subject: string; since: string | null }[];
}

const NAMED = 3;

const describe = (kind: Kind, count: number, days: number): { label: string; to: string } => {
  const one = count === 1;
  const minions = one ? '1 minion' : `${count.toLocaleString()} minions`;
  switch (kind) {
    case 'conformity':
      return {
        label: `${minions} ${one ? 'doesn’t' : 'don’t'} conform with the highstate`,
        to: '/conformity',
      };
    case 'key':
      return {
        label: one
          ? '1 key waits to be accepted'
          : `${count.toLocaleString()} keys wait to be accepted`,
        to: '/keys',
      };
    case 'failures':
      return {
        label: `${one ? '1 function fails' : `${count.toLocaleString()} functions fail`} far more often than usual`,
        to: '/functions',
      };
    default:
      return {
        label: `${minions} returned nothing for ${days === 1 ? 'a day' : `${days} days`}`,
        to: '/minions',
      };
  }
};

const KINDS: Kind[] = ['failures', 'conformity', 'quiet', 'key'];

/** What is wrong now, in one line for each kind of problem. */
const ProblemsCard: React.FC = () => {
  const { data, isPending, error } = useQuery({
    queryKey: queryKeys.dashboard.alerts(),
    queryFn: async ({ signal }) => (await apiClient.get<Alerts>('/api/v1/alerts', { signal })).data,
    staleTime: 5 * 60_000,
  });
  const found = KINDS.filter((kind) => data?.counts[kind]);
  return (
    <DashboardCard
      title="Open problems"
      isPending={isPending}
      error={error}
      isEmpty={found.length === 0}
      empty="Nothing is wrong right now, as far as you may see."
    >
      {data && (
        <CardList
          items={found.map((kind) => {
            const count = data.counts[kind] ?? 0;
            const names = data.alerts
              .filter((alert) => alert.kind === kind)
              .slice(0, NAMED)
              .map((alert) => alert.subject);
            return {
              key: kind,
              ...describe(kind, count, data.quiet_days),
              detail: names.join(', ') + (count > names.length ? ', …' : ''),
              tone: 'warning' as const,
            };
          })}
        />
      )}
    </DashboardCard>
  );
};

export default ProblemsCard;
