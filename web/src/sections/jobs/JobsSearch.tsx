import React from 'react';

import Box from '@mui/material/Box';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';

import { FunctionFilter, ArgumentsFilter } from 'src/components/RanFields.tsx';

import type { DataFilterState } from '../events/dataFilter.ts';
import DataFilterBuilder from '../events/DataFilterBuilder.tsx';

interface JobsSearchProps {
  filterName: string;
  setFilterName: (value: string) => void;
  fun: string;
  setFun: (value: string) => void;
  args: string;
  setArgs: (value: string) => void;
  client: string;
  setClient: (value: string) => void;
  since: string;
  setSince: (value: string) => void;
  until: string;
  setUntil: (value: string) => void;
  loadFilter: DataFilterState;
  setLoadFilter: (value: DataFilterState) => void;
}

const JobsSearch: React.FC<JobsSearchProps> = ({
  filterName,
  setFilterName,
  fun,
  setFun,
  args,
  setArgs,
  client,
  setClient,
  since,
  setSince,
  until,
  setUntil,
  loadFilter,
  setLoadFilter,
}) => (
  <Box
    sx={{
      display: 'flex',
      flexWrap: 'wrap',
      alignItems: 'center',
      padding: 2,
      bgcolor: 'background.paper',
      borderRadius: 1,
      boxShadow: 1,
      mb: 2,
      columnGap: 2,
      rowGap: 2,
    }}
  >
    <TextField
      label="JID Search"
      value={filterName}
      onChange={(e) => {
        const re = /^[0-9\b]+$/;
        if (re.test(e.target.value) || e.target.value === '') {
          setFilterName(e.target.value);
        }
      }}
      sx={{ flex: '1 1 180px' }}
    />
    <FunctionFilter value={fun} onChange={setFun} />
    <ArgumentsFilter value={args} onChange={setArgs} />
    <TextField
      select
      label="Ran through"
      value={client === 'ssh' ? client : 'any'}
      onChange={(e) => setClient(e.target.value === 'ssh' ? 'ssh' : '')}
      sx={{ flex: '0 1 150px' }}
    >
      <MenuItem value="any">Anything</MenuItem>
      <MenuItem value="ssh">salt-ssh</MenuItem>
    </TextField>
    <TextField
      label="From"
      type="datetime-local"
      value={since}
      onChange={(e) => setSince(e.target.value)}
      sx={{ flex: '1 1 220px' }}
      slotProps={{
        inputLabel: {
          shrink: true,
        },
      }}
    />
    <TextField
      label="To"
      type="datetime-local"
      value={until}
      onChange={(e) => setUntil(e.target.value)}
      sx={{ flex: '1 1 220px' }}
      slotProps={{
        inputLabel: {
          shrink: true,
        },
      }}
    />
    <DataFilterBuilder
      dataFilter={loadFilter}
      setDataFilter={setLoadFilter}
      fieldLabel="Job load"
    />
  </Box>
);

export default JobsSearch;
