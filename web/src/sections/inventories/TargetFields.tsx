import React from 'react';

import Stack from '@mui/material/Stack';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';

import { INVENTORY, listsDevices, useInventories } from 'src/hooks/inventories/useInventories.ts';

import { TARGET_TYPES } from '../run/command.ts';

interface Target {
  tgt: string;
  tgtType: string;
}

interface TargetFieldsProps extends Target {
  onChange: (target: Target) => void;
  label?: string;
  typeLabel?: string;
  placeholder?: string;
  helperText?: React.ReactNode;
  /** Whether a saved inventory can be chosen. */
  inventories?: boolean;
  /** Whether it is about devices without a minion, which only inventories list. */
  devices?: boolean;
}

/** Asks where something runs: a Salt target or a saved inventory. */
const TargetFields: React.FC<TargetFieldsProps> = ({
  tgt,
  tgtType,
  onChange,
  label = 'Target',
  typeLabel = 'Target Type',
  placeholder,
  helperText,
  inventories: allowed = true,
  devices = false,
}) => {
  const { data = [], isPending } = useInventories(allowed);
  const inventories = data.filter((inventory) => listsDevices(inventory) === devices);
  const usesInventory = allowed && (devices || tgtType === INVENTORY);
  const chosen = inventories.find(({ id }) => String(id) === tgt);
  return (
    <Stack direction={{ xs: 'column', sm: 'row' }} spacing={2}>
      {!devices && (
        <TextField
          select
          label={typeLabel}
          value={tgtType}
          // The ID of an inventory is no target for Salt, nor the other way round.
          onChange={({ target: { value } }) =>
            onChange({
              tgt: value === INVENTORY || tgtType === INVENTORY ? '' : tgt,
              tgtType: value,
            })
          }
          sx={{ minWidth: 150 }}
        >
          {allowed && <MenuItem value={INVENTORY}>inventory</MenuItem>}
          {TARGET_TYPES.map((type) => (
            <MenuItem key={type} value={type}>
              {type}
            </MenuItem>
          ))}
        </TextField>
      )}
      {usesInventory ? (
        <TextField
          select
          fullWidth
          label={label}
          value={chosen ? tgt : ''}
          error={tgt !== '' && !isPending && !chosen}
          helperText={
            (tgt !== '' &&
              !isPending &&
              !chosen &&
              'The inventory was deleted or isn’t shared any more.') ||
            (chosen &&
              (devices && chosen.smart
                ? `Smart list, reached from ${chosen.tgt}`
                : devices
                  ? `${chosen.device_count ?? 0} devices, reached from ${chosen.tgt}`
                  : `${chosen.tgtType}: ${chosen.tgt}`)) ||
            (inventories.length === 0 && 'Create one on the Inventories page first.') ||
            helperText
          }
          onChange={(event) => onChange({ tgt: event.target.value, tgtType: INVENTORY })}
        >
          {inventories.map(({ id, name }) => (
            <MenuItem key={id} value={String(id)}>
              {name}
            </MenuItem>
          ))}
        </TextField>
      ) : (
        <TextField
          fullWidth
          label={label}
          placeholder={placeholder ?? (tgtType === 'list' ? 'minion1,minion2' : undefined)}
          value={tgt}
          helperText={helperText}
          onChange={(event) => onChange({ tgt: event.target.value, tgtType })}
          slotProps={placeholder ? { inputLabel: { shrink: true } } : undefined}
        />
      )}
    </Stack>
  );
};

export default TargetFields;
