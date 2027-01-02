import React, { useState } from 'react';

import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';
import Autocomplete from '@mui/material/Autocomplete';

import type { TreeKind, TreeInventory } from 'src/hooks/saltTrees/useSaltTrees.ts';
import { listsDevices, useInventories } from 'src/hooks/inventories/useInventories.ts';

import { TARGETS, toTarget, type TargetKind } from './targets.ts';

interface TargetsFieldProps {
  kind: TreeKind;
  minions: string[];
  /** The IDs of inventories. */
  inventories: number[];
  /** What the stored states or pillar use, also if the user can’t see the inventories. */
  stored: TreeInventory[];
  disabled: boolean;
  onChange: (change: { minions?: string[]; inventories?: number[] }) => void;
}

/** Asks which minions get states or pillar: by any matcher of Salt, and by inventories. */
const TargetsField: React.FC<TargetsFieldProps> = ({
  kind,
  minions,
  inventories,
  stored,
  disabled,
  onChange,
}) => {
  const [by, setBy] = useState<TargetKind>('glob');
  const { data = [] } = useInventories();
  const usable = data.filter((inventory) => !listsDevices(inventory));
  const nameOf = (id: number) =>
    usable.find((inventory) => inventory.id === id)?.name ??
    stored.find((inventory) => inventory.id === id)?.name ??
    `Inventory ${id}`;
  const old = stored.filter(({ id, state }) => state !== 'current' && inventories.includes(id));
  return (
    <Stack spacing={2}>
      <Stack direction={{ xs: 'column', sm: 'row' }} spacing={2}>
        <TextField
          select
          label="Match by"
          value={by}
          disabled={disabled}
          onChange={(event) => setBy(event.target.value as TargetKind)}
          sx={{ minWidth: 220 }}
        >
          {Object.entries(TARGETS).map(([value, { label }]) => (
            <MenuItem key={value} value={value}>
              {label}
            </MenuItem>
          ))}
        </TextField>
        <Autocomplete
          multiple
          freeSolo
          fullWidth
          // Leaving the field keeps what was typed.
          autoSelect
          options={[]}
          value={minions}
          disabled={disabled}
          onChange={(_event, chosen) =>
            onChange({
              minions: [
                ...new Set(
                  chosen
                    // Those that are there already have their prefix.
                    .map((text) => (minions.includes(text) ? text : toTarget(by, text)))
                    .filter(Boolean)
                ),
              ],
            })
          }
          renderInput={(params) => (
            <TextField
              {...params}
              label={kind === 'states' ? 'Part of the highstate of' : 'Minions'}
              placeholder={TARGETS[by].example}
              helperText={`Press Enter after each. Minions that match any of them get ${
                kind === 'states'
                  ? 'the states. Leave this and the inventories empty to only apply the states by hand or from a top file.'
                  : 'the pillar.'
              }`}
            />
          )}
        />
      </Stack>
      <Autocomplete
        multiple
        options={[...new Set([...usable.map(({ id }) => id), ...inventories])]}
        getOptionLabel={nameOf}
        getOptionKey={(id) => id}
        value={inventories}
        disabled={disabled}
        onChange={(_event, chosen) => onChange({ inventories: chosen })}
        renderInput={(params) => (
          <TextField
            {...params}
            label="Inventories"
            helperText="The minions of these inventories get it too, and follow their changes."
          />
        )}
      />
      {old.map(({ id, name, tgt, tgtType, state }) => (
        <Alert key={id} severity="warning">
          {state === 'deleted'
            ? `The inventory ${name} was deleted. `
            : `The inventory ${name} changed, but whoever changed it has no Salt permission for its new target here. `}
          Salt still uses <code>{tgt}</code> ({tgtType})
          {state === 'deleted'
            ? '. Remove it here to stop that.'
            : ' until someone with that permission saves this again.'}
        </Alert>
      ))}
    </Stack>
  );
};

export default TargetsField;
