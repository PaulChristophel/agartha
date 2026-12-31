import React, { useState } from 'react';

import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import TextField from '@mui/material/TextField';
import DialogTitle from '@mui/material/DialogTitle';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';

import { type Team, useSaveTeam } from 'src/hooks/teams/useTeams.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import AccessWarning from './AccessWarning.tsx';

/** Creates or changes a team. */
const TeamDialog: React.FC<{ team?: Team; onClose: () => void }> = ({ team, onClose }) => {
  const [name, setName] = useState(team?.name ?? '');
  const [description, setDescription] = useState(team?.description ?? '');
  const [groups, setGroups] = useState(team?.groups.join('\n') ?? '');
  const save = useSaveTeam();

  const submit = (event: React.SyntheticEvent) => {
    event.preventDefault();
    const names = groups.split('\n').map((group) => group.trim());
    save.mutate(
      { id: team?.id, input: { name, description, groups: names.filter(Boolean) } },
      { onSuccess: onClose }
    );
  };

  return (
    <Dialog open fullWidth maxWidth="sm" onClose={onClose}>
      <form onSubmit={submit}>
        <DialogTitle>{team ? 'Edit team' : 'New team'}</DialogTitle>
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
            <TextField
              multiline
              label="Description"
              value={description}
              onChange={(event) => setDescription(event.target.value)}
              slotProps={{ htmlInput: { maxLength: 1000 } }}
            />
            <TextField
              multiline
              minRows={2}
              label="LDAP groups"
              value={groups}
              helperText="One per line, by name or distinguished name. Their users are members as of their next sign-in, and leave the same way."
              onChange={(event) => setGroups(event.target.value)}
            />
            <AccessWarning team={team} />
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

export default TeamDialog;
