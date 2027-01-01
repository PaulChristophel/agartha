import React, { useState } from 'react';

import Alert from '@mui/material/Alert';
import Paper from '@mui/material/Paper';
import Stack from '@mui/material/Stack';
import Table from '@mui/material/Table';
import Button from '@mui/material/Button';
import Switch from '@mui/material/Switch';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import TableContainer from '@mui/material/TableContainer';
import FormControlLabel from '@mui/material/FormControlLabel';
import CircularProgress from '@mui/material/CircularProgress';

import { useTeams, type Team, useDeleteTeam } from 'src/hooks/teams/useTeams.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { useSession } from 'src/api/session.ts';

import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import TeamDialog from './TeamDialog.tsx';
import SourceChip from './SourceChip.tsx';
import MembersDialog from './MembersDialog.tsx';
import SaltGroupsDialog from './SaltGroupsDialog.tsx';
import SaltPermissionsDialog from './SaltPermissionsDialog.tsx';

const TeamsView: React.FC = () => {
  const superuser = useSession().authUser?.is_superuser === true;
  const [everyone, setEveryone] = useState(true);
  const { data: teams = [], error, isPending } = useTeams(superuser && everyone);
  const remove = useDeleteTeam();
  const [search, setSearch] = useState('');
  const [editing, setEditing] = useState<Team | 'new' | null>(null);
  const [adding, setAdding] = useState(false);
  const [inspecting, setInspecting] = useState<Team | null>(null);
  const [members, setMembers] = useState<number | null>(null);
  const [deleting, setDeleting] = useState<Team | null>(null);
  // The list changes while the dialog is open.
  const open = teams.find(({ id }) => id === members);
  const wanted = search.trim().toLowerCase();
  const rows = teams.filter((team) =>
    [
      team.name,
      team.description,
      ...team.groups,
      ...team.salt_groups,
      ...team.members.flatMap(({ username, name }) => [username, name]),
    ].some((text) => text?.toLowerCase().includes(wanted))
  );

  return (
    <Stack spacing={2}>
      <Stack direction="row" sx={{ justifyContent: 'space-between', alignItems: 'center' }}>
        <Typography variant="h4">Teams</Typography>
        {superuser && (
          <Stack direction="row" spacing={1}>
            <Button onClick={() => setAdding(true)}>Add from Salt</Button>
            <Button variant="contained" onClick={() => setEditing('new')}>
              New team
            </Button>
          </Stack>
        )}
      </Stack>
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        Saved jobs, playbooks, inventories and credentials can be shared with a team instead of
        everyone. Salt decides what can run where. Teams only give access to minions through the
        Salt groups that superusers choose for them.
      </Typography>
      {superuser && (
        <FormControlLabel
          control={
            <Switch checked={everyone} onChange={(event) => setEveryone(event.target.checked)} />
          }
          label="Show teams that you aren’t in"
        />
      )}
      <TextField
        size="small"
        label="Search"
        value={search}
        onChange={(event) => setSearch(event.target.value)}
      />
      {error && <Alert severity="error">{errorMessage(error)}</Alert>}
      {isPending && <CircularProgress color="success" />}
      {!isPending && !error && rows.length === 0 && (
        <Typography sx={{ color: 'text.secondary' }}>
          {teams.length > 0
            ? 'No teams match.'
            : superuser
              ? 'No teams yet.'
              : 'You aren’t in a team. Superusers create them.'}
        </Typography>
      )}
      {rows.length > 0 && (
        <TableContainer component={Paper}>
          <Table size="small" aria-label="Teams">
            <TableHead>
              <TableRow>
                <TableCell>Name</TableCell>
                <TableCell>Members</TableCell>
                <TableCell>LDAP groups</TableCell>
                <TableCell>Salt groups</TableCell>
                <TableCell>Actions</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {rows.map((team) => (
                <TableRow key={team.id}>
                  <TableCell sx={{ overflowWrap: 'anywhere' }}>
                    {team.name}
                    {team.description && (
                      <Typography
                        variant="body2"
                        sx={{ color: 'text.secondary', whiteSpace: 'pre-line' }}
                      >
                        {team.description}
                      </Typography>
                    )}
                  </TableCell>
                  <TableCell sx={{ overflowWrap: 'anywhere' }}>
                    {team.members
                      .map(({ username, admin }) => (admin ? `${username} (admin)` : username))
                      .join(', ') || 'Nobody'}
                  </TableCell>
                  <TableCell sx={{ overflowWrap: 'anywhere' }}>{team.groups.join('; ')}</TableCell>
                  <TableCell>
                    <Stack direction="row" sx={{ flexWrap: 'wrap', gap: 0.5 }}>
                      {team.salt_groups.map((name) => (
                        <SourceChip key={name} group={name} label={name} />
                      ))}
                    </Stack>
                  </TableCell>
                  <TableCell>
                    {team.editable && (
                      <>
                        <Button size="small" onClick={() => setMembers(team.id)}>
                          Members
                        </Button>
                        <Button size="small" onClick={() => setEditing(team)}>
                          Edit
                        </Button>
                      </>
                    )}
                    {superuser && (
                      <Button size="small" onClick={() => setInspecting(team)}>
                        Salt permissions
                      </Button>
                    )}
                    {superuser && (
                      <Button size="small" color="error" onClick={() => setDeleting(team)}>
                        Delete
                      </Button>
                    )}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableContainer>
      )}
      {editing && (
        <TeamDialog
          team={editing === 'new' ? undefined : editing}
          onClose={() => setEditing(null)}
        />
      )}
      {adding && <SaltGroupsDialog onClose={() => setAdding(false)} />}
      {inspecting && (
        <SaltPermissionsDialog team={inspecting} onClose={() => setInspecting(null)} />
      )}
      {open && <MembersDialog team={open} onClose={() => setMembers(null)} />}
      {deleting && (
        <ConfirmDialog
          title={`Delete ${deleting.name}?`}
          action="Delete"
          color="error"
          disabled={remove.isPending}
          onClose={() => {
            remove.reset();
            setDeleting(null);
          }}
          onConfirm={() => remove.mutate(deleting.id, { onSuccess: () => setDeleting(null) })}
        >
          <Typography>
            Its members lose what is shared with the team. Everything stays with its owners. This
            can’t be undone.
          </Typography>
          {remove.error && <Alert severity="error">{errorMessage(remove.error)}</Alert>}
        </ConfirmDialog>
      )}
    </Stack>
  );
};

export default TeamsView;
