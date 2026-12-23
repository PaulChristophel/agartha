import React, { useState } from 'react';

import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import Checkbox from '@mui/material/Checkbox';
import TextField from '@mui/material/TextField';
import DialogTitle from '@mui/material/DialogTitle';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import FormControlLabel from '@mui/material/FormControlLabel';

import type { Sharing } from 'src/hooks/teams/useTeams.ts';
import {
  useSaveFilter,
  type FilterPage,
  type SavedFilter,
} from 'src/hooks/savedFilters/useSavedFilters.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import SharingFields from 'src/sections/teams/SharingFields.tsx';

import { hasTimes, hasFilters, filterQuery } from './filterQuery.ts';

interface SaveFilterDialogProps {
  page: FilterPage;
  /** What the address of the page holds now. */
  params: URLSearchParams;
  /** A saved filter to change. */
  filter?: SavedFilter;
  onClose: () => void;
}

const SaveFilterDialog: React.FC<SaveFilterDialogProps> = ({ page, params, filter, onClose }) => {
  const [name, setName] = useState(filter?.name ?? '');
  const [sharing, setSharing] = useState<Sharing>({
    shared: filter?.shared ?? false,
    teams: filter?.teams ?? [],
  });
  const [replaces, setReplaces] = useState(!filter);
  const [withTimes, setWithTimes] = useState(false);
  const save = useSaveFilter();
  const onlyTimes = !hasFilters(filterQuery(params, false));
  const query = replaces ? filterQuery(params, withTimes || onlyTimes) : (filter?.query ?? '');
  const canReplace =
    filter && hasFilters(filterQuery(params)) && filterQuery(params) !== filter.query;

  const submit = (event: React.SyntheticEvent) => {
    event.preventDefault();
    save.mutate(
      { id: filter?.id, input: { page, name: name.trim(), query, ...sharing } },
      { onSuccess: onClose }
    );
  };

  return (
    <Dialog open fullWidth maxWidth="sm" onClose={onClose}>
      <form onSubmit={submit}>
        <DialogTitle>{filter ? 'Edit saved filter' : 'Save filters'}</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            <TextField
              autoFocus
              required
              label="Name"
              value={name}
              onChange={(event) => setName(event.target.value)}
              slotProps={{ htmlInput: { maxLength: 100 } }}
            />
            {canReplace && (
              <FormControlLabel
                control={
                  <Checkbox
                    checked={replaces}
                    onChange={(event) => setReplaces(event.target.checked)}
                  />
                }
                label="Replace its filters with the current ones"
              />
            )}
            {replaces && hasTimes(params) && (
              <FormControlLabel
                control={
                  <Checkbox
                    checked={withTimes || onlyTimes}
                    disabled={onlyTimes}
                    onChange={(event) => setWithTimes(event.target.checked)}
                  />
                }
                label="Save “From” and “To” too. They stay at these dates."
              />
            )}
            <SharingFields
              value={sharing}
              disabled={filter?.manageable === false}
              onChange={setSharing}
            />
            {save.error && <Alert severity="error">{errorMessage(save.error)}</Alert>}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" variant="contained" disabled={!name.trim() || save.isPending}>
            Save
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
};

export default SaveFilterDialog;
