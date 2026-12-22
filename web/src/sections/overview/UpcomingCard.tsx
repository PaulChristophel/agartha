import React from 'react';

import { useSchedules } from 'src/hooks/schedules/useSchedules.ts';

import formatTime from 'src/utils/formatTime.ts';
import { fToNow } from 'src/utils/format-time.ts';

import CardList from './CardList.tsx';
import DashboardCard from './DashboardCard.tsx';

const LISTED = 5;

/** The next scheduled runs that the user can see. */
const UpcomingCard: React.FC = () => {
  const { data = [], isPending, error } = useSchedules();
  const next = data
    .filter((schedule) => schedule.enabled && schedule.next_run)
    .sort((a, b) => Date.parse(a.next_run!) - Date.parse(b.next_run!))
    .slice(0, LISTED);
  return (
    <DashboardCard
      title="Coming up"
      more={{ to: '/schedules', label: 'Schedules' }}
      isPending={isPending}
      error={error}
      isEmpty={next.length === 0}
      empty="Nothing is scheduled."
    >
      <CardList
        items={next.map((schedule) => ({
          key: schedule.id,
          label: schedule.job_name,
          to: '/schedules',
          detail: (
            <span title={formatTime(schedule.next_run!)}>
              {fToNow(schedule.next_run)}
              {schedule.own ? '' : ` · ${schedule.owner}`}
            </span>
          ),
        }))}
      />
    </DashboardCard>
  );
};

export default UpcomingCard;
