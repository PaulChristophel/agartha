import React from 'react';

import { useWaitingRuns } from 'src/hooks/runs/useRuns.ts';

import { fToNow } from 'src/utils/format-time.ts';

import CardList from './CardList.tsx';
import { waitingSteps } from './cards.ts';
import DashboardCard from './DashboardCard.tsx';

/** Rollout steps that wait for an approval the user can give. */
const WaitingCard: React.FC = () => {
  const { data = [], isPending, error } = useWaitingRuns();
  const items = data.flatMap((run) =>
    waitingSteps(run).map(({ step, name, failsAt }) => ({
      key: `${run.id}-${step}`,
      label: `${run.name}: step ${step}, ${name}`,
      to: `/rollout/${run.id}`,
      detail: `Started by ${run.started_by ?? 'someone'}. Fails ${fToNow(failsAt)} without an approval.`,
      tone: failsAt.getTime() - Date.now() < 60 * 60_000 ? ('warning' as const) : undefined,
    }))
  );
  return (
    <DashboardCard
      title="Waiting for you"
      more={{ to: '/saved-jobs', label: 'Saved jobs' }}
      isPending={isPending}
      error={error}
      isEmpty={items.length === 0}
      empty="No rollout waits for your approval."
    >
      <CardList items={items} />
    </DashboardCard>
  );
};

export default WaitingCard;
