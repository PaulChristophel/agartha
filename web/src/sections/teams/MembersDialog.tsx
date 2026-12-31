import React, { useState } from 'react';

import Chip from '@mui/material/Chip';
import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import Checkbox from '@mui/material/Checkbox';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import DialogTitle from '@mui/material/DialogTitle';
import Autocomplete from '@mui/material/Autocomplete';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import FormControlLabel from '@mui/material/FormControlLabel';

import {
  type Team,
  useAddMember,
  useKnownUsers,
  useRemoveMember,
} from 'src/hooks/teams/useTeams.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import AccessWarning from './AccessWarning.tsx';

/** Adds and removes the members of a team. */
const MembersDialog: React.FC<{ team: Team; onClose: () => void }> = ({ team, onClose }) => {
  const { data: users = [], error: usersError } = useKnownUsers();
  const [username, setUsername] = useState<string | null>(null);
  const add = useAddMember();
  const remove = useRemoveMember();
  const busy = add.isPending || remove.isPending;
  const error = usersError ?? add.error ?? remove.error;
  const candidates = users.filter(
    (user) => !team.members.some((member) => member.added && member.username === user.username)
  );
  const fullName = (name: string) => candidates.find((user) => user.username === name)?.name;

  return (
    <Dialog open fullWidth maxWidth="sm" onClose={onClose}>
      <DialogTitle>Members of {team.name}</DialogTitle>
      <DialogContent>
        <Stack spacing={2} sx={{ pt: 1 }}>
          <Typography variant="body2" sx={{ color: 'text.secondary' }}>
            Admins can change the team and its members. People can be added once they signed in to
            Agartha.
          </Typography>
          <AccessWarning team={team} />
          {team.members.length === 0 && <Typography>Nobody is in this team yet.</Typography>}
          {team.members.map((member) => (
            <Stack
              key={member.user_id}
              direction="row"
              spacing={1}
              sx={{ alignItems: 'center', flexWrap: 'wrap' }}
            >
              <Typography sx={{ flex: 1, overflowWrap: 'anywhere' }}>
                {member.username}
                {member.name && ` (${member.name})`}
                {member.directory && <Chip size="small" label="LDAP group" sx={{ ml: 1 }} />}
              </Typography>
              <FormControlLabel
                control={
                  <Checkbox
                    size="small"
                    checked={member.admin}
                    disabled={busy}
                    onChange={(event) =>
                      add.mutate({
                        team: team.id,
                        username: member.username,
                        admin: event.target.checked,
                      })
                    }
                    slotProps={{ input: { 'aria-label': `${member.username} is an admin` } }}
                  />
                }
                label="Admin"
              />
              <Button
                size="small"
                color="error"
                disabled={busy || !member.added}
                title={
                  member.added ? undefined : 'Members from an LDAP group leave with the group.'
                }
                aria-label={`Remove ${member.username}`}
                onClick={() => remove.mutate({ team: team.id, user: member.user_id })}
              >
                Remove
              </Button>
            </Stack>
          ))}
          <Stack direction="row" spacing={1}>
            <Autocomplete
              fullWidth
              size="small"
              value={username}
              options={candidates.map((user) => user.username)}
              getOptionLabel={(name) => (fullName(name) ? `${name} (${fullName(name)})` : name)}
              onChange={(_event, value) => setUsername(value)}
              renderInput={(params) => <TextField {...params} label="Add someone" />}
            />
            <Button
              variant="contained"
              disabled={!username || busy}
              onClick={() =>
                username &&
                add.mutate(
                  { team: team.id, username, admin: false },
                  { onSuccess: () => setUsername(null) }
                )
              }
            >
              Add
            </Button>
          </Stack>
          {error && <Alert severity="error">{errorMessage(error)}</Alert>}
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Close</Button>
      </DialogActions>
    </Dialog>
  );
};

export default MembersDialog;
