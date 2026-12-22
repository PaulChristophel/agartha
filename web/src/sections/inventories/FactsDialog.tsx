import React from 'react';

import Table from '@mui/material/Table';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import Typography from '@mui/material/Typography';
import DialogTitle from '@mui/material/DialogTitle';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';

import type { DeviceStatus } from 'src/hooks/inventories/useInventories.ts';

import formatTime from 'src/utils/formatTime.ts';
import { formatNested } from 'src/utils/saltOutput.ts';

import SaltOutput from 'src/components/SaltOutput.tsx';
import HostRecaps from 'src/components/HostRecaps.tsx';

import { highlights } from './facts.ts';

const FactsDialog: React.FC<{ status: DeviceStatus; onClose: () => void }> = ({
  status,
  onClose,
}) => {
  const shown = status.facts ? highlights(status.facts) : [];
  return (
    <Dialog open fullWidth maxWidth="md" onClose={onClose}>
      <DialogTitle>{status.host}</DialogTitle>
      <DialogContent>
        <Typography variant="subtitle2">
          Last playbook: {status.run_name}, {formatTime(status.updated_at)}
        </Typography>
        <HostRecaps hosts={[status.recap]} />
        {status.facts ? (
          <>
            <Typography variant="subtitle2" sx={{ mt: 3 }}>
              Facts from {formatTime(status.facts_at ?? undefined)}
            </Typography>
            {shown.length > 0 && (
              <Table size="small" aria-label="Facts">
                <TableBody>
                  {shown.map(([label, value]) => (
                    <TableRow key={label}>
                      <TableCell component="th" sx={{ width: 160 }}>
                        {label}
                      </TableCell>
                      <TableCell sx={{ overflowWrap: 'anywhere' }}>{value}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
            <details>
              <summary>All facts</summary>
              <SaltOutput output={formatNested(status.facts)} data={status.facts} maxHeight={480} />
            </details>
          </>
        ) : (
          <Typography variant="body2" sx={{ mt: 2, color: 'text.secondary' }}>
            No playbook has gathered facts here yet. Playbooks with gather_facts, which is on by
            default, or the setup module do.
          </Typography>
        )}
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Close</Button>
      </DialogActions>
    </Dialog>
  );
};

export default FactsDialog;
