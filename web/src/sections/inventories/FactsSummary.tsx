import React from 'react';

import Table from '@mui/material/Table';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';

import { formatNested } from 'src/utils/saltOutput.ts';

import SaltOutput from 'src/components/SaltOutput.tsx';

import { highlights } from './facts.ts';

/** The facts that Ansible gathered on a host: the ones most people look for, then all of them. */
const FactsSummary: React.FC<{ facts: Record<string, unknown> }> = ({ facts }) => {
  const shown = highlights(facts);
  return (
    <>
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
        <SaltOutput output={formatNested(facts)} data={facts} maxHeight={480} />
      </details>
    </>
  );
};

export default FactsSummary;
