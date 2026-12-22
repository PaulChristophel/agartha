import React, { useState } from 'react';

import Tab from '@mui/material/Tab';
import Tabs from '@mui/material/Tabs';
import Chip from '@mui/material/Chip';
import Alert from '@mui/material/Alert';
import Paper from '@mui/material/Paper';
import Stack from '@mui/material/Stack';
import Table from '@mui/material/Table';
import Switch from '@mui/material/Switch';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import TableContainer from '@mui/material/TableContainer';
import CircularProgress from '@mui/material/CircularProgress';

import {
  useSettings,
  useChangeUser,
  useAdminUsers,
  type AdminUser,
  useAdminStatus,
} from 'src/hooks/admin/useAdmin.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { useSession } from 'src/api/session.ts';

import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import CredentialTypes from './CredentialTypes.tsx';

type Change = { user: AdminUser; is_superuser?: boolean; is_active?: boolean };

const describe = ({ user, is_superuser, is_active }: Change) => {
  if (is_superuser === true)
    return `${user.username} will be able to see and change everything in Agartha, including other users. Salt still decides which commands they may run.`;
  if (is_superuser === false) return `${user.username} will no longer be a superuser.`;
  if (is_active === false)
    return `${user.username} won’t be able to sign in, or use their API tokens and webhooks. Salt tokens that Salt already issued keep working until they expire.`;
  return `${user.username} will be able to sign in again.`;
};

const Users: React.FC = () => {
  const me = useSession().authUser?.username;
  const { data: users = [], error, isPending } = useAdminUsers();
  const change = useChangeUser();
  const [search, setSearch] = useState('');
  const [asking, setAsking] = useState<Change | null>(null);
  const wanted = search.trim().toLowerCase();
  const shown = users.filter((user) =>
    [user.username, user.name, user.email].some((value) => value.toLowerCase().includes(wanted))
  );

  if (isPending) return <CircularProgress />;
  if (error) return <Alert severity="error">{errorMessage(error)}</Alert>;
  return (
    <Stack spacing={2}>
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        Everyone who has signed in to Agartha. Superusers see and change everything in Agartha; Salt
        still decides which commands they may run. You can’t change your own account, and the last
        active superuser stays one.
      </Typography>
      {change.error && <Alert severity="error">{errorMessage(change.error)}</Alert>}
      <TextField
        size="small"
        label="Search"
        value={search}
        onChange={(event) => setSearch(event.target.value)}
      />
      <TableContainer component={Paper}>
        <Table size="small" aria-label="Users">
          <TableHead>
            <TableRow>
              <TableCell>User</TableCell>
              <TableCell>Email</TableCell>
              <TableCell>Last sign-in</TableCell>
              <TableCell>Teams</TableCell>
              <TableCell>Superuser</TableCell>
              <TableCell>May sign in</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {shown.map((user) => {
              const mine = user.username === me;
              return (
                <TableRow key={user.id}>
                  <TableCell>
                    {user.username}
                    {user.name && (
                      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
                        {user.name}
                      </Typography>
                    )}
                  </TableCell>
                  <TableCell>{user.email}</TableCell>
                  <TableCell>
                    {user.last_login ? new Date(user.last_login).toLocaleString() : 'Never'}
                  </TableCell>
                  <TableCell>{user.teams || ''}</TableCell>
                  <TableCell>
                    <Switch
                      checked={user.is_superuser}
                      disabled={mine || change.isPending}
                      slotProps={{ input: { 'aria-label': `${user.username} is a superuser` } }}
                      onChange={(event) => setAsking({ user, is_superuser: event.target.checked })}
                    />
                  </TableCell>
                  <TableCell>
                    <Switch
                      checked={user.is_active}
                      disabled={mine || change.isPending}
                      slotProps={{ input: { 'aria-label': `${user.username} may sign in` } }}
                      onChange={(event) => setAsking({ user, is_active: event.target.checked })}
                    />
                  </TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
      </TableContainer>
      {asking && (
        <ConfirmDialog
          title={`Change ${asking.user.username}?`}
          action="Change"
          color={asking.is_superuser === true || asking.is_active === false ? 'error' : 'primary'}
          onClose={() => setAsking(null)}
          onConfirm={() => {
            const { user, ...rest } = asking;
            change.mutate({ id: user.id, ...rest });
            setAsking(null);
          }}
        >
          {describe(asking)}
        </ConfirmDialog>
      )}
    </Stack>
  );
};

const SOURCES = { environment: 'Environment', file: 'File', default: 'Default' } as const;

const Settings: React.FC = () => {
  const { data: settings = [], error, isPending } = useSettings();
  const [search, setSearch] = useState('');
  const wanted = search.trim().toLowerCase();
  const shown = settings.filter(({ key, value, env }) =>
    [key, value, env].some((text) => text.toLowerCase().includes(wanted))
  );

  if (isPending) return <CircularProgress />;
  if (error) return <Alert severity="error">{errorMessage(error)}</Alert>;
  return (
    <Stack spacing={2}>
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        What Agartha runs with, as it read it at startup. Change these in the configuration file or
        the environment variables, such as the values of your deployment, and restart Agartha.
        Secrets only show whether they are set.
      </Typography>
      <TextField
        size="small"
        label="Search"
        value={search}
        onChange={(event) => setSearch(event.target.value)}
      />
      <TableContainer component={Paper}>
        <Table size="small" aria-label="Settings">
          <TableHead>
            <TableRow>
              <TableCell>Setting</TableCell>
              <TableCell>Value</TableCell>
              <TableCell>From</TableCell>
              <TableCell>Environment variable</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {shown.map((setting) => (
              <TableRow key={setting.key}>
                <TableCell sx={{ fontFamily: 'monospace' }}>{setting.key}</TableCell>
                <TableCell sx={{ fontFamily: 'monospace', wordBreak: 'break-all' }}>
                  {setting.secret ? (
                    <Chip size="small" label={setting.set ? 'Set' : 'Not set'} />
                  ) : (
                    setting.value
                  )}
                </TableCell>
                <TableCell>{SOURCES[setting.source]}</TableCell>
                <TableCell sx={{ fontFamily: 'monospace' }}>{setting.env}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </TableContainer>
    </Stack>
  );
};

const Status: React.FC = () => {
  const { data: status, error, isPending } = useAdminStatus();
  if (isPending) return <CircularProgress />;
  if (error || !status) return <Alert severity="error">{errorMessage(error)}</Alert>;
  return (
    <Stack spacing={2}>
      {status.salt ? (
        <Alert severity="error">{status.salt}</Alert>
      ) : (
        <Alert severity="success">salt-api answers at {status.salt_url}.</Alert>
      )}
      {status.dirty && (
        <Alert severity="error">
          Database migration {status.migration} stopped halfway. Fix the database, then run “agartha
          migrate” again.
        </Alert>
      )}
      <Paper sx={{ p: 2 }}>
        <Typography>Database migration: {status.migration}</Typography>
        <Typography>
          Users: {status.users}, of whom {status.active} may sign in and {status.superusers} are
          active superusers
        </Typography>
      </Paper>
    </Stack>
  );
};

/** Lets superusers manage users and see the settings and state of Agartha. */
const AdminView: React.FC = () => {
  const [tab, setTab] = useState(0);
  return (
    <Stack spacing={3}>
      <Typography variant="h4">Administration</Typography>
      <Tabs value={tab} onChange={(_, value: number) => setTab(value)}>
        <Tab label="Users" />
        <Tab label="Settings" />
        <Tab label="Status" />
        <Tab label="Credential types" />
      </Tabs>
      {tab === 0 && <Users />}
      {tab === 1 && <Settings />}
      {tab === 2 && <Status />}
      {tab === 3 && <CredentialTypes />}
    </Stack>
  );
};

export default AdminView;
