import React, { useState } from 'react';

import Tab from '@mui/material/Tab';
import Tabs from '@mui/material/Tabs';
import Chip from '@mui/material/Chip';
import Alert from '@mui/material/Alert';
import Paper from '@mui/material/Paper';
import Stack from '@mui/material/Stack';
import Table from '@mui/material/Table';
import Button from '@mui/material/Button';
import Switch from '@mui/material/Switch';
import Tooltip from '@mui/material/Tooltip';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import TextField from '@mui/material/TextField';
import EditIcon from '@mui/icons-material/Edit';
import LockIcon from '@mui/icons-material/Lock';
import IconButton from '@mui/material/IconButton';
import Typography from '@mui/material/Typography';
import TableContainer from '@mui/material/TableContainer';
import CircularProgress from '@mui/material/CircularProgress';

import {
  useSettings,
  type Setting,
  useChangeUser,
  useAdminUsers,
  type AdminUser,
  useAdminStatus,
  useResetTwoFactor,
} from 'src/hooks/admin/useAdmin.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { useSession } from 'src/api/session.ts';

import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import Storage from './Storage.tsx';
import Freezes from '../freezes/Freezes.tsx';
import SettingDialog from './SettingDialog.tsx';
import CredentialTypes from './CredentialTypes.tsx';

type Change = {
  user: AdminUser;
  is_superuser?: boolean;
  is_active?: boolean;
  two_factor_exempt?: boolean;
  tokens_only?: boolean;
  reset?: boolean;
};

const describe = ({
  user,
  is_superuser,
  is_active,
  two_factor_exempt,
  tokens_only,
  reset,
}: Change) => {
  if (reset)
    return `This removes the authenticator app and the recovery codes of ${user.username} and signs them out everywhere. Until they set up a new one, their password alone signs them in, so make sure that it is really them who asks.`;
  if (two_factor_exempt === true)
    return `${user.username} will never need a second factor, even if auth.require_two_factor asks everyone else for one. Only do this for scripts and other services, with a long random password. A second factor that is already on still counts.`;
  if (two_factor_exempt === false)
    return `${user.username} will need a second factor if auth.require_two_factor is “all”. A service can’t sign in any more then.`;
  if (tokens_only === true)
    return `${user.username} won’t be able to sign in any more, and its open sessions end. Its API tokens go on working; you create and revoke them under Preferences → API tokens. Make sure first that the service uses a token. Salt tokens that Salt already issued keep working until they expire.`;
  if (tokens_only === false)
    return `${user.username} will be able to sign in with its password again.`;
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
  const reset = useResetTwoFactor();
  const busy = change.isPending || reset.isPending;
  const failure = change.error ?? reset.error;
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
        active superuser stays one. Service accounts sign in with their password alone, even if
        everyone else needs a second factor. Those with “API tokens only” can’t sign in at all.
      </Typography>
      {failure && <Alert severity="error">{errorMessage(failure)}</Alert>}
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
              <TableCell>Service account</TableCell>
              <TableCell>API tokens only</TableCell>
              <TableCell>Second factor</TableCell>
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
                      disabled={mine || busy}
                      slotProps={{ input: { 'aria-label': `${user.username} is a superuser` } }}
                      onChange={(event) => setAsking({ user, is_superuser: event.target.checked })}
                    />
                  </TableCell>
                  <TableCell>
                    <Switch
                      checked={user.is_active}
                      disabled={mine || busy}
                      slotProps={{ input: { 'aria-label': `${user.username} may sign in` } }}
                      onChange={(event) => setAsking({ user, is_active: event.target.checked })}
                    />
                  </TableCell>
                  <TableCell>
                    <Switch
                      checked={user.two_factor_exempt}
                      disabled={
                        mine ||
                        busy ||
                        user.tokens_only ||
                        (user.is_superuser && !user.two_factor_exempt)
                      }
                      slotProps={{
                        input: { 'aria-label': `${user.username} is a service account` },
                      }}
                      onChange={(event) =>
                        setAsking({ user, two_factor_exempt: event.target.checked })
                      }
                    />
                  </TableCell>
                  <TableCell>
                    <Switch
                      checked={user.tokens_only}
                      disabled={mine || busy || (!user.two_factor_exempt && !user.tokens_only)}
                      slotProps={{
                        input: { 'aria-label': `${user.username} can only use API tokens` },
                      }}
                      onChange={(event) => setAsking({ user, tokens_only: event.target.checked })}
                    />
                  </TableCell>
                  <TableCell sx={{ whiteSpace: 'nowrap' }}>
                    {user.two_factor ? 'On' : 'Off'}
                    {user.two_factor && !mine && (
                      <Button
                        size="small"
                        color="error"
                        disabled={busy}
                        aria-label={`Reset the second factor of ${user.username}`}
                        onClick={() => setAsking({ user, reset: true })}
                        sx={{ ml: 1 }}
                      >
                        Reset
                      </Button>
                    )}
                  </TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
      </TableContainer>
      {asking && (
        <ConfirmDialog
          title={
            asking.reset
              ? `Reset the second factor of ${asking.user.username}?`
              : `Change ${asking.user.username}?`
          }
          action={asking.reset ? 'Reset' : 'Change'}
          color={
            asking.is_superuser === true ||
            asking.is_active === false ||
            asking.two_factor_exempt === true ||
            asking.tokens_only === true ||
            asking.reset
              ? 'error'
              : 'primary'
          }
          onClose={() => setAsking(null)}
          onConfirm={() => {
            const { user, reset: resetting, ...rest } = asking;
            change.reset();
            reset.reset();
            if (resetting) reset.mutate(user.id);
            else change.mutate({ id: user.id, ...rest });
            setAsking(null);
          }}
        >
          {describe(asking)}
        </ConfirmDialog>
      )}
    </Stack>
  );
};

const SOURCES = {
  environment: 'Environment',
  file: 'File',
  database: 'This page',
  default: 'Default',
} as const;

const LOCKS = {
  environment: 'An environment variable sets this, so it can only be changed there.',
  file: 'The configuration file sets this, so it can only be changed there.',
} as const;

const shownValue = (setting: Setting) => {
  if (setting.channels) {
    return setting.channels.length
      ? setting.channels.map(({ name, type }) => `${name} (${type})`).join(', ')
      : 'None';
  }
  if (setting.secret) return <Chip size="small" label={setting.set ? 'Set' : 'Not set'} />;
  return setting.value;
};

const Settings: React.FC = () => {
  const { data: settings = [], error, isPending } = useSettings();
  const [search, setSearch] = useState('');
  const [editing, setEditing] = useState<Setting | null>(null);
  const [onlyEditable, setOnlyEditable] = useState(false);
  const wanted = search.trim().toLowerCase();
  const shown = settings.filter(
    ({ key, value, env, editable }) =>
      (!onlyEditable || editable) &&
      [key, value, env].some((text) => text.toLowerCase().includes(wanted))
  );

  if (isPending) return <CircularProgress />;
  if (error) return <Alert severity="error">{errorMessage(error)}</Alert>;
  return (
    <Stack spacing={2}>
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        What Agartha runs with. Settings with a pencil can be changed here and take effect at once.
        The configuration file and environment variables, such as the values of your deployment, win
        over this page, so settings that they fix show a lock. Everything else changes there and
        needs a restart. Secrets only show whether they are set.
      </Typography>
      <Stack direction="row" spacing={2} sx={{ alignItems: 'center' }}>
        <TextField
          size="small"
          label="Search"
          value={search}
          onChange={(event) => setSearch(event.target.value)}
          sx={{ flex: 1 }}
        />
        <Stack direction="row" sx={{ alignItems: 'center' }}>
          <Switch
            checked={onlyEditable}
            onChange={(event) => setOnlyEditable(event.target.checked)}
            slotProps={{ input: { 'aria-label': 'Only settings that can be changed here' } }}
          />
          <Typography variant="body2">Only editable</Typography>
        </Stack>
      </Stack>
      <TableContainer component={Paper}>
        <Table size="small" aria-label="Settings">
          <TableHead>
            <TableRow>
              <TableCell>Setting</TableCell>
              <TableCell>Value</TableCell>
              <TableCell>From</TableCell>
              <TableCell>Environment variable</TableCell>
              <TableCell />
            </TableRow>
          </TableHead>
          <TableBody>
            {shown.map((setting) => (
              <TableRow key={setting.key}>
                <TableCell sx={{ fontFamily: 'monospace' }}>{setting.key}</TableCell>
                <TableCell sx={{ fontFamily: 'monospace', wordBreak: 'break-all' }}>
                  {shownValue(setting)}
                  {setting.ignored && (
                    <Typography
                      variant="body2"
                      sx={{ color: 'warning.main', fontFamily: 'inherit', wordBreak: 'normal' }}
                    >
                      A stored value isn’t used: {setting.ignored}.
                    </Typography>
                  )}
                </TableCell>
                <TableCell>{SOURCES[setting.source]}</TableCell>
                <TableCell sx={{ fontFamily: 'monospace' }}>{setting.env}</TableCell>
                <TableCell padding="checkbox">
                  {setting.editable && setting.locked && (
                    <Tooltip title={LOCKS[setting.locked]}>
                      <LockIcon
                        fontSize="small"
                        aria-label={`${setting.key} is locked`}
                        sx={{ color: 'text.disabled', m: 1 }}
                      />
                    </Tooltip>
                  )}
                  {setting.editable && !setting.locked && (
                    <IconButton
                      size="small"
                      aria-label={`Change ${setting.key}`}
                      onClick={() => setEditing(setting)}
                    >
                      <EditIcon fontSize="small" />
                    </IconButton>
                  )}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </TableContainer>
      {editing && <SettingDialog setting={editing} onClose={() => setEditing(null)} />}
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
      <Storage />
    </Stack>
  );
};

/** On every tab, because parts of Agartha fail until someone does this. */
const Outdated: React.FC = () => {
  const { data: status } = useAdminStatus();
  if (!status?.outdated) return null;
  return (
    <Alert severity="error">
      The database is too old for this version of Agartha, so parts of it fail. Run “agartha
      migrate” with this version.
      {status.missing.length > 0 && ` Missing: ${status.missing.join(', ')}.`}
    </Alert>
  );
};

/** Lets superusers manage users, see and change the settings, and see the state of Agartha. */
const AdminView: React.FC = () => {
  const [tab, setTab] = useState(0);
  return (
    <Stack spacing={3}>
      <Typography variant="h4">Administration</Typography>
      <Outdated />
      <Tabs value={tab} onChange={(_, value: number) => setTab(value)}>
        <Tab label="Users" />
        <Tab label="Settings" />
        <Tab label="Status" />
        <Tab label="Credential types" />
        <Tab label="Change freezes" />
      </Tabs>
      {tab === 0 && <Users />}
      {tab === 1 && <Settings />}
      {tab === 2 && <Status />}
      {tab === 3 && <CredentialTypes />}
      {tab === 4 && <Freezes />}
    </Stack>
  );
};

export default AdminView;
