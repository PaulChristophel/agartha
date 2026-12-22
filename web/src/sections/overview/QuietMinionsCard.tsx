import React from 'react';
import { useQuery } from '@tanstack/react-query';

import useKeys from 'src/hooks/netapi/wheel/useKeys.ts';

import { fToNow } from 'src/utils/format-time.ts';

import { apiClient } from 'src/api/client.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

import CardList from './CardList.tsx';
import DashboardCard from './DashboardCard.tsx';

const DAYS = 3;
const LISTED = 5;

interface QuietMinions {
  days: number;
  accepted: number;
  count: number;
  minions: { id: string; last_return: string | null }[];
}

/** Accepted minions that returned nothing for some days: often a broken or dead minion. */
const QuietMinionsCard: React.FC = () => {
  // The Keys card has the accepted keys already, from the database or else from Salt.
  const keys = useKeys();
  const { data, isPending, error } = useQuery({
    queryKey: queryKeys.dashboard.quietMinions(DAYS, keys.minions),
    queryFn: async ({ signal }) =>
      (
        await apiClient.post<QuietMinions>(
          '/api/v1/dashboard/quiet_minions',
          { minions: keys.minions, days: DAYS },
          { signal }
        )
      ).data,
    enabled: !keys.isLoading && !keys.error,
    staleTime: 5 * 60_000,
  });
  return (
    <DashboardCard
      title="Quiet minions"
      more={{ to: '/minions', label: 'Minions' }}
      isPending={keys.isLoading || (isPending && !keys.error)}
      error={keys.error ?? error}
      isEmpty={data?.count === 0}
      empty={`All ${data?.accepted ?? 0} accepted minions returned something in the last ${DAYS} days.`}
    >
      {data && (
        <CardList
          items={data.minions.slice(0, LISTED).map(({ id, last_return }) => ({
            key: id,
            label: id,
            to: `/minion/${encodeURIComponent(id)}`,
            detail: last_return ? `Last return ${fToNow(last_return)}` : 'No stored returns',
            tone: 'warning' as const,
          }))}
          more={`${data.count} of ${data.accepted} accepted minions returned nothing in the last ${data.days} days.`}
        />
      )}
    </DashboardCard>
  );
};

export default QuietMinionsCard;
