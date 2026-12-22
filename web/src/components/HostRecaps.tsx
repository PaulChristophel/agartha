import React from 'react';

import Box from '@mui/material/Box';
import Table from '@mui/material/Table';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';

import type { HostRecap } from 'src/hooks/runs/useRuns.ts';

import { recapFailed } from 'src/utils/hostRecaps.ts';

const COUNTS = [
  ['ok', 'Ok'],
  ['changed', 'Changed'],
  ['failures', 'Failed'],
  ['unreachable', 'Unreachable'],
  ['skipped', 'Skipped'],
  ['rescued', 'Rescued'],
  ['ignored', 'Ignored'],
] as const;

/** Sums up a playbook host by host, like the recap at the end of ansible-playbook. */
const HostRecaps: React.FC<{ hosts: HostRecap[] }> = ({ hosts }) => {
  const showMinion = hosts.some(({ minion, host }) => minion && minion !== host);
  return (
    // Narrow places, such as a column of details, scroll rather than break words.
    <Box sx={{ overflowX: 'auto' }}>
      <Table
        size="small"
        aria-label="Hosts"
        sx={{ '& td, & th': { whiteSpace: 'nowrap', overflowWrap: 'normal', px: 1 } }}
      >
        <TableHead>
          <TableRow>
            <TableCell>Host</TableCell>
            {showMinion && <TableCell>From</TableCell>}
            {COUNTS.map(([key, label]) => (
              <TableCell key={key} align="right">
                {label}
              </TableCell>
            ))}
          </TableRow>
        </TableHead>
        <TableBody>
          {hosts.map((recap) => (
            <TableRow key={`${recap.minion ?? ''} ${recap.host}`}>
              <TableCell sx={{ color: recapFailed(recap) ? 'error.main' : undefined }}>
                {recap.host}
              </TableCell>
              {showMinion && <TableCell>{recap.minion}</TableCell>}
              {COUNTS.map(([key]) => (
                <TableCell
                  key={key}
                  align="right"
                  sx={{
                    color:
                      recap[key] === 0
                        ? 'text.disabled'
                        : key === 'failures' || key === 'unreachable'
                          ? 'error.main'
                          : key === 'changed'
                            ? 'warning.main'
                            : undefined,
                  }}
                >
                  {recap[key]}
                </TableCell>
              ))}
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </Box>
  );
};

export default HostRecaps;
