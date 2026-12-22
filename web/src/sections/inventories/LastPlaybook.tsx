import React from 'react';

import Button from '@mui/material/Button';

import type { DeviceStatus } from 'src/hooks/inventories/useInventories.ts';

/** How the last playbook went on a device, with a button for its facts. */
const LastPlaybook: React.FC<{
  status?: DeviceStatus;
  onOpen: (status: DeviceStatus) => void;
}> = ({ status, onOpen }) => {
  if (!status) return null;
  const { recap } = status;
  const failed = recap.failures + recap.unreachable > 0;
  return (
    <Button
      size="small"
      color={failed ? 'error' : recap.changed > 0 ? 'warning' : 'success'}
      onClick={() => onOpen(status)}
      aria-label={`Status of ${status.host}`}
    >
      {recap.unreachable > 0
        ? 'Unreachable'
        : recap.failures > 0
          ? 'Failed'
          : recap.changed > 0
            ? 'Changed'
            : 'Ok'}
      {status.facts ? ', facts' : ''}
    </Button>
  );
};

export default LastPlaybook;
