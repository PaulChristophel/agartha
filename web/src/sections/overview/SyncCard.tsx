import React from 'react';

import { useSyncProblems } from 'src/hooks/dashboard/useDashboard.ts';

import { fToNow } from 'src/utils/format-time.ts';

import CardList from './CardList.tsx';
import DashboardCard from './DashboardCard.tsx';

/** Playbooks and device lists that couldn't get the latest from their Git repository or plugin. */
const SyncCard: React.FC = () => {
  const { data = [], isPending, error } = useSyncProblems();
  return (
    <DashboardCard
      title="Sync problems"
      isPending={isPending}
      error={error}
      isEmpty={data.length === 0}
      empty="Every playbook and device list got the latest from its source."
    >
      <CardList
        items={data.map((problem) => ({
          key: `${problem.kind}-${problem.id}`,
          label: `${problem.kind === 'playbook' ? 'Playbook' : 'Device list'} ${problem.name}`,
          to: problem.kind === 'playbook' ? `/playbook/${problem.id}` : `/devices/${problem.id}`,
          detail: `${problem.error} · ${fToNow(problem.checked_at)}`,
          tone: 'error' as const,
        }))}
      />
    </DashboardCard>
  );
};

export default SyncCard;
