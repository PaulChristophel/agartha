import React from 'react';

import Box from '@mui/material/Box';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';

import type { StepAfter } from 'src/hooks/savedJobs/useSavedJobs.ts';

import type { StepDraft, DraftAfter } from './steps.ts';

interface ConditionFieldsProps {
  step: StepDraft;
  /** The steps that come before, with their names. */
  earlier: { key: number; name: string }[];
  onChange: (change: Partial<StepDraft>) => void;
}

const WHEN: { value: StepAfter['when']; label: string }[] = [
  { value: 'success', label: 'succeeds' },
  { value: 'failure', label: 'fails' },
  { value: 'always', label: 'ends, with any result' },
];

/** Chooses which results of earlier steps a step waits for. */
const ConditionFields: React.FC<ConditionFieldsProps> = ({ step, earlier, onChange }) => {
  const { after } = step;
  const before = earlier[earlier.length - 1];
  const free = earlier.filter(({ key }) => !after?.some((condition) => condition.key === key));
  const mode = after === null ? 'before' : after.length === 0 ? 'start' : 'chosen';
  const change = (index: number, value: Partial<DraftAfter>) =>
    onChange({
      after: (after ?? []).map((item, at) => (at === index ? { ...item, ...value } : item)),
    });
  return (
    <Stack spacing={2}>
      <TextField
        select
        label="Starts"
        value={mode}
        onChange={({ target: { value } }) => {
          if (value === 'before') onChange({ after: null, any: false });
          else if (value === 'start') onChange({ after: [], any: false });
          else onChange({ after: [{ key: before.key, when: 'failure' }] });
        }}
      >
        <MenuItem value="before">After step {earlier.length} succeeds</MenuItem>
        <MenuItem value="start">Together with the rollout</MenuItem>
        <MenuItem value="chosen">Depending on earlier steps…</MenuItem>
      </TextField>
      {after?.map((condition, index) => (
        <Stack key={condition.key} direction={{ xs: 'column', sm: 'row' }} spacing={2}>
          <TextField
            select
            fullWidth
            label="Step"
            value={condition.key}
            onChange={(event) => change(index, { key: Number(event.target.value) })}
          >
            {earlier.map(({ key, name }, at) => (
              <MenuItem
                key={key}
                value={key}
                disabled={key !== condition.key && !free.some((item) => item.key === key)}
              >
                {at + 1}. {name}
              </MenuItem>
            ))}
          </TextField>
          <TextField
            select
            fullWidth
            label="Result"
            value={condition.when}
            onChange={(event) => change(index, { when: event.target.value as StepAfter['when'] })}
          >
            {WHEN.map(({ value, label }) => (
              <MenuItem key={value} value={value}>
                {label}
              </MenuItem>
            ))}
          </TextField>
          <Button
            color="error"
            disabled={after.length === 1}
            aria-label={`Remove condition ${index + 1}`}
            onClick={() => onChange({ after: after.filter((_, at) => at !== index) })}
          >
            Remove
          </Button>
        </Stack>
      ))}
      {after && after.length > 1 && (
        <TextField
          select
          label="Needs"
          value={step.any ? 'any' : 'all'}
          onChange={(event) => onChange({ any: event.target.value === 'any' })}
        >
          <MenuItem value="all">All of these results</MenuItem>
          <MenuItem value="any">One of these results</MenuItem>
        </TextField>
      )}
      {after && after.length > 0 && free.length > 0 && (
        <Box>
          <Button
            size="small"
            onClick={() =>
              onChange({ after: [...after, { key: free[free.length - 1].key, when: 'success' }] })
            }
          >
            Add condition
          </Button>
        </Box>
      )}
    </Stack>
  );
};

export default ConditionFields;
