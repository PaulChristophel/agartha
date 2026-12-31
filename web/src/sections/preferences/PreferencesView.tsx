import React, { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';

import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import ToggleButton from '@mui/material/ToggleButton';
import ToggleButtonGroup from '@mui/material/ToggleButtonGroup';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { queryKeys } from 'src/api/queryKeys.ts';
import {
  usePreferences,
  savePreferences,
  type Preferences,
  type ThemeChoice,
} from 'src/api/preferences.ts';

import ApiTokens from './ApiTokens.tsx';
import TwoFactor from './TwoFactor.tsx';
import { TARGET_TYPES } from '../run/command.ts';
import SaltPermissions from './SaltPermissions.tsx';

const THEMES: [ThemeChoice, string][] = [
  ['light', 'Light'],
  ['dark', 'Dark'],
  ['system', 'Same as this device'],
];

const DEFAULTS = ['target', 'target_type', 'timeout', 'rows_per_page'] as const;

const PreferencesView: React.FC = () => {
  const queryClient = useQueryClient();
  const saved = usePreferences();
  const [draft, setDraft] = useState(saved);
  const save = useMutation({
    mutationFn: async (preferences: Preferences) => {
      // An older answer must not replace what is being saved.
      await queryClient.cancelQueries({ queryKey: queryKeys.preferences.all() });
      return savePreferences(preferences);
    },
    onSuccess: (data) => queryClient.setQueryData(queryKeys.preferences.all(), data),
  });

  const changed = DEFAULTS.some((name) => draft[name] !== saved[name]);
  const update = (change: Partial<Preferences>) => {
    save.reset();
    setDraft((current) => ({ ...current, ...change }));
  };

  return (
    <Stack spacing={3} sx={{ maxWidth: 640 }}>
      <Typography variant="h4">Preferences</Typography>
      <Stack spacing={1}>
        <Typography variant="h6" id="theme-label">
          Theme
        </Typography>
        <ToggleButtonGroup
          exclusive
          color="primary"
          aria-labelledby="theme-label"
          value={saved.theme}
          disabled={save.isPending}
          onChange={(_event, theme: ThemeChoice | null) => {
            // The theme applies right away and leaves unsaved changes below alone.
            if (theme) save.mutate({ ...saved, theme });
          }}
        >
          {THEMES.map(([value, label]) => (
            <ToggleButton key={value} value={value}>
              {label}
            </ToggleButton>
          ))}
        </ToggleButtonGroup>
      </Stack>
      <Stack
        component="form"
        spacing={2}
        onSubmit={(event: React.SyntheticEvent) => {
          event.preventDefault();
          save.mutate(
            { ...draft, theme: saved.theme, dashboard: saved.dashboard },
            { onSuccess: (preferences) => setDraft(preferences) }
          );
        }}
      >
        <Typography variant="h6">Defaults</Typography>
        <Typography variant="body2" sx={{ color: 'text.secondary' }}>
          These fill in new commands on the Run page. The target also fills in playbook runs. Saved
          jobs and past jobs keep their own values.
        </Typography>
        <TextField
          select
          label="Target type"
          value={draft.target_type}
          onChange={(event) => update({ target_type: event.target.value })}
        >
          {TARGET_TYPES.map((type) => (
            <MenuItem key={type} value={type}>
              {type}
            </MenuItem>
          ))}
        </TextField>
        <TextField
          label="Target"
          value={draft.target}
          onChange={(event) => update({ target: event.target.value })}
          slotProps={{ htmlInput: { maxLength: 1000 } }}
        />
        <TextField
          label="Timeout in seconds"
          helperText="Leave empty to use Salt’s own timeout."
          value={draft.timeout || ''}
          onChange={(event) => {
            const { value } = event.target;
            if (/^\d{0,5}$/.test(value)) update({ timeout: Number(value) });
          }}
        />
        <TextField
          select
          label="Rows per page in tables"
          value={draft.rows_per_page}
          onChange={(event) => update({ rows_per_page: Number(event.target.value) })}
        >
          <MenuItem value={0}>Let each page decide</MenuItem>
          {[25, 50, 100].map((rows) => (
            <MenuItem key={rows} value={rows}>
              {rows}
            </MenuItem>
          ))}
        </TextField>
        {save.error && <Alert severity="error">{errorMessage(save.error)}</Alert>}
        {save.isSuccess && !changed && <Alert severity="success">Saved.</Alert>}
        <Button
          type="submit"
          variant="contained"
          disabled={!changed || save.isPending}
          sx={{ alignSelf: 'flex-start' }}
        >
          Save defaults
        </Button>
      </Stack>
      <TwoFactor />
      <SaltPermissions />
      <ApiTokens />
    </Stack>
  );
};

export default PreferencesView;
