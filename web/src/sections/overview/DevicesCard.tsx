import React from 'react';

import { useTroubledDevices } from 'src/hooks/dashboard/useDashboard.ts';

import { fToNow } from 'src/utils/format-time.ts';

import CardList from './CardList.tsx';
import DashboardCard from './DashboardCard.tsx';

const LISTED = 3;

/** Devices that the last playbook couldn't reach or failed on, by device list. */
const DevicesCard: React.FC = () => {
  const { data = [], isPending, error } = useTroubledDevices();
  const total = data.reduce((sum, list) => sum + list.count, 0);
  return (
    <DashboardCard
      title="Devices"
      more={{ to: '/inventories', label: 'Inventories' }}
      isPending={isPending}
      error={error}
      isEmpty={data.length === 0}
      empty="The last playbooks reached every device and failed on none."
    >
      <CardList
        items={data.map((list) => ({
          key: list.id,
          label: `${list.name}: ${list.count} ${list.count === 1 ? 'device' : 'devices'}`,
          to: `/devices/${list.id}`,
          detail: (
            <>
              {list.devices.slice(0, LISTED).map((device) => (
                <div key={device.host}>
                  {device.host}:{' '}
                  {device.unreachable
                    ? 'unreachable'
                    : `${device.failures} failed ${device.failures === 1 ? 'task' : 'tasks'}`}{' '}
                  in {device.run_name}, {fToNow(device.updated_at)}
                </div>
              ))}
              {list.count > LISTED && <div>and {list.count - LISTED} more</div>}
            </>
          ),
          tone: 'error' as const,
        }))}
        more={
          data.length > 1 &&
          `${total} devices in ${data.length} lists, as the last playbook on each found them.`
        }
      />
    </DashboardCard>
  );
};

export default DevicesCard;
