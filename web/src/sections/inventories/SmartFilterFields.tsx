import React, { useState } from 'react';

import Chip from '@mui/material/Chip';
import Alert from '@mui/material/Alert';
import Paper from '@mui/material/Paper';
import Stack from '@mui/material/Stack';
import Table from '@mui/material/Table';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import Autocomplete from '@mui/material/Autocomplete';
import TableContainer from '@mui/material/TableContainer';
import LinearProgress from '@mui/material/LinearProgress';

import {
  useInventories,
  useSmartPreview,
  type SmartFilter,
  type DeviceStatus,
} from 'src/hooks/inventories/useInventories.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import HelpLink from 'src/components/HelpLink.tsx';

import LastPlaybook from './LastPlaybook.tsx';
import { splitList, readConditions, conditionsText } from './smart.ts';

const SHOWN = 200;

interface SmartFilterFieldsProps {
  filter: SmartFilter;
  disabled: boolean;
  onChange: (filter: SmartFilter, valid: boolean) => void;
  statusOf: Map<string, DeviceStatus>;
  onOpen: (status: DeviceStatus) => void;
}

/** Chooses devices from other device lists, and shows which ones the filter finds now. */
const SmartFilterFields: React.FC<SmartFilterFieldsProps> = ({
  filter,
  disabled,
  onChange,
  statusOf,
  onOpen,
}) => {
  const { data: inventories = [] } = useInventories();
  const lists = inventories.filter(
    (inventory) => inventory.tgtType === 'devices' && !inventory.smart
  );
  const [names, setNames] = useState(filter.names.join(', '));
  const [groups, setGroups] = useState(filter.groups.join(', '));
  const [variables, setVariables] = useState(conditionsText(filter.variables));
  const [facts, setFacts] = useState(conditionsText(filter.facts));
  const readVariables = readConditions(variables);
  const readFacts = readConditions(facts);
  const valid = readVariables.bad.length === 0 && readFacts.bad.length === 0;
  const preview = useSmartPreview(filter, valid);
  const nameOf = new Map(lists.map((list) => [list.id, list.name]));

  const update = (change: Partial<Record<'names' | 'groups' | 'variables' | 'facts', string>>) => {
    const next = { names, groups, variables, facts, ...change };
    setNames(next.names);
    setGroups(next.groups);
    setVariables(next.variables);
    setFacts(next.facts);
    const nextVariables = readConditions(next.variables);
    const nextFacts = readConditions(next.facts);
    onChange(
      {
        ...filter,
        names: splitList(next.names),
        groups: splitList(next.groups),
        variables: nextVariables.conditions,
        facts: nextFacts.conditions,
      },
      nextVariables.bad.length === 0 && nextFacts.bad.length === 0
    );
  };
  const found = preview.data;
  const devices = found?.devices.devices ?? [];

  return (
    <Stack spacing={2}>
      <Typography variant="h6">Filter</Typography>
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        Chooses devices from other device lists each time the list is used, among the lists that
        whoever uses it may use. A device has to match every part that is filled in. Patterns take *
        and ?. <HelpLink to="devices#choose-devices-with-a-filter">How filters work</HelpLink>
      </Typography>
      <Stack spacing={2} component={Paper} sx={{ p: 2 }}>
        <Autocomplete
          multiple
          disabled={disabled}
          options={lists.map((list) => list.id)}
          getOptionLabel={(id) => nameOf.get(id) ?? `List ${id}`}
          value={filter.sources}
          onChange={(_event, sources) => onChange({ ...filter, sources }, valid)}
          renderInput={(params) => (
            <TextField {...params} label="Look in" placeholder="All device lists" />
          )}
        />
        <TextField
          label="Names"
          placeholder="pi-*, lobby-*"
          helperText="Any of these patterns, separated by commas"
          value={names}
          disabled={disabled}
          onChange={(event) => update({ names: event.target.value })}
        />
        <TextField
          label="Groups"
          placeholder="displays, kiosks"
          helperText="In any of these groups, directly or through a child group"
          value={groups}
          disabled={disabled}
          onChange={(event) => update({ groups: event.target.value })}
        />
        <TextField
          multiline
          minRows={2}
          label="Variables"
          placeholder={'site = lobby\nmodel = pi4*'}
          helperText={
            readVariables.bad.length > 0
              ? `Write these as name = pattern: ${readVariables.bad.join(', ')}`
              : 'One per line, all must match: as the device gets them from its list, groups and itself'
          }
          error={readVariables.bad.length > 0}
          value={variables}
          disabled={disabled}
          onChange={(event) => update({ variables: event.target.value })}
          slotProps={{ htmlInput: { spellCheck: false, style: { fontFamily: 'monospace' } } }}
        />
        <TextField
          multiline
          minRows={2}
          label="Facts"
          placeholder={'ansible_architecture = aarch64\ndefault_ipv4.address = 10.1.*'}
          helperText={
            readFacts.bad.length > 0
              ? `Write these as name = pattern: ${readFacts.bad.join(', ')}`
              : 'One per line, all must match: from the last playbook that gathered facts there'
          }
          error={readFacts.bad.length > 0}
          value={facts}
          disabled={disabled}
          onChange={(event) => update({ facts: event.target.value })}
          slotProps={{ htmlInput: { spellCheck: false, style: { fontFamily: 'monospace' } } }}
        />
      </Stack>
      <Typography variant="h6">Devices it finds now ({devices.length})</Typography>
      {preview.isFetching && <LinearProgress aria-label="Finding the devices" />}
      {preview.error && <Alert severity="error">{errorMessage(preview.error)}</Alert>}
      {found?.warnings.map((warning) => (
        <Alert key={warning} severity="warning">
          {warning}
        </Alert>
      ))}
      {devices.length > 0 && (
        <TableContainer component={Paper}>
          <Table size="small" aria-label="Devices it finds">
            <TableHead>
              <TableRow>
                <TableCell>Name</TableCell>
                <TableCell>Address</TableCell>
                <TableCell>From</TableCell>
                <TableCell>Groups</TableCell>
                <TableCell>Last playbook</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {devices.slice(0, SHOWN).map((device) => (
                <TableRow key={device.name}>
                  <TableCell>{device.name}</TableCell>
                  <TableCell>{device.address}</TableCell>
                  <TableCell>{nameOf.get(found?.sources[device.name] ?? 0) ?? ''}</TableCell>
                  <TableCell>
                    {device.groups?.map((group) => (
                      <Chip key={group} size="small" label={group} sx={{ mr: 0.5 }} />
                    ))}
                  </TableCell>
                  <TableCell>
                    <LastPlaybook status={statusOf.get(device.name)} onOpen={onOpen} />
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
          {devices.length > SHOWN && (
            <Typography variant="body2" sx={{ p: 1 }}>
              And {devices.length - SHOWN} more.
            </Typography>
          )}
        </TableContainer>
      )}
    </Stack>
  );
};

export default SmartFilterFields;
