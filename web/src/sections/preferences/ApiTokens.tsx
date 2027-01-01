import React, { useState } from 'react';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';

import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Table from '@mui/material/Table';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import Switch from '@mui/material/Switch';
import Checkbox from '@mui/material/Checkbox';
import MenuItem from '@mui/material/MenuItem';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import DialogTitle from '@mui/material/DialogTitle';
import Autocomplete from '@mui/material/Autocomplete';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import FormControlLabel from '@mui/material/FormControlLabel';

import { useAdminUsers } from 'src/hooks/admin/useAdmin.ts';
import { useSavedJobs } from 'src/hooks/savedJobs/useSavedJobs.ts';
import {
  TOKENS_URL,
  useApiTokens,
  type ApiToken,
  TOKEN_ACTIONS,
  useServiceJobs,
  type TokenAction,
} from 'src/hooks/tokens/useApiTokens.ts';

import formatTime from 'src/utils/formatTime.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import { apiClient } from 'src/api/client.ts';
import { useSession } from 'src/api/session.ts';
import { queryKeys } from 'src/api/queryKeys.ts';

import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

interface Limits {
  /** 0 if tokens may last without end. */
  max_days: number;
  default_days: number;
}

const URL = TOKENS_URL;
const PRESETS: [number, string][] = [
  [7, 'A week'],
  [30, '30 days'],
  [90, '90 days'],
  [180, 'Half a year'],
  [365, 'A year'],
];
const CUSTOM = -1;

/** The lifetimes to offer: the presets within the limit, the limit and the default themselves. */
function lifetimes({ max_days: max, default_days: suggested }: Limits): [number, string][] {
  const days = new Set(PRESETS.map(([value]) => value).filter((value) => !max || value <= max));
  if (max) days.add(max);
  if (suggested) days.add(suggested);
  const named = new Map(PRESETS);
  const offered: [number, string][] = [...days]
    .sort((a, b) => a - b)
    .map((value) => [value, named.get(value) ?? `${value} days`]);
  if (!max) offered.push([0, 'No end']);
  return offered;
}

type Use = 'run' | 'jobs' | 'read' | 'actions';

const ACTIONS = Object.keys(TOKEN_ACTIONS) as TokenAction[];

const USES: [Use, string][] = [
  ['run', 'Run and follow jobs'],
  ['jobs', 'Run and follow chosen jobs'],
  ['read', 'Only read'],
  ['actions', 'Only do chosen actions'],
];

/** What a new token lets anyone do who has it. */
const powerOf = ({ access, pillar, saved_job_ids: jobs, owner }: ApiToken) => {
  if (access === 'actions') return `do the chosen actions as ${owner}`;
  if (access === 'run' && jobs.length > 0)
    return `run the chosen saved jobs with the Salt permissions of ${owner}`;
  return access === 'read'
    ? `read what you can, such as grains, ${pillar ? 'pillar and ' : ''}returns and jobs`
    : 'run your saved jobs with your Salt permissions';
};

/** An example of each action. */
const EXAMPLES: Record<TokenAction, [string, string]> = {
  'key.list': ['GET', 'salt_keys/minion_keys'],
  'key.accept': ['POST', 'salt_keys/minion_keys/accept'],
  'key.reject': ['POST', 'salt_keys/minion_keys/reject'],
  'key.delete': ['POST', 'salt_keys/minion_keys/delete'],
  'cache.read': ['GET', 'salt_cache/grains/web1'],
  'cache.delete': ['DELETE', 'salt_cache/grains/web1'],
};

const exampleOf = (action: TokenAction, origin: string) => {
  const [method, path] = EXAMPLES[action];
  const start = `curl -X ${method} ${origin}/api/v1/${path} -H "Authorization: Bearer $AGARTHA_TOKEN"`;
  return method === 'POST'
    ? `${start} \\
  -H "Content-Type: application/json" -d '{"match": {"minions": ["web1"]}}'`
    : start;
};

/** Shows a new token once, with how to use it. */
const NewToken: React.FC<{ token: ApiToken & { token: string }; onClose: () => void }> = ({
  token: created,
  onClose,
}) => {
  const { token, access, actions, saved_job_ids: jobs } = created;
  const [copied, setCopied] = useState(false);
  const { origin } = window.location;
  return (
    <Dialog open fullWidth maxWidth="md" onClose={onClose}>
      <DialogTitle>Your new API token</DialogTitle>
      <DialogContent>
        <Stack spacing={2}>
          <Alert severity="warning">
            Copy it now: it can’t be shown again. Anyone with it can {powerOf(created)}, so keep it
            like a password.
          </Alert>
          <TextField
            label="Token"
            value={token}
            slotProps={{ htmlInput: { readOnly: true, style: { fontFamily: 'monospace' } } }}
            onFocus={(event) => event.target.select()}
          />
          <Button
            sx={{ alignSelf: 'flex-start' }}
            onClick={() => void navigator.clipboard.writeText(token).then(() => setCopied(true))}
          >
            {copied ? 'Copied' : 'Copy'}
          </Button>
          <Typography variant="body2">
            {access === 'actions' && 'For example:'}
            {access === 'read' && 'For example, to list minions:'}
            {access === 'run' && `For example, to run saved job ${jobs[0] ?? 12} and follow it:`}
          </Typography>
          <Typography
            component="pre"
            sx={{ fontFamily: 'monospace', fontSize: 13, whiteSpace: 'pre-wrap', m: 0 }}
          >
            {access === 'actions' &&
              actions.map((action) => exampleOf(action, origin)).join('\n\n')}
            {access === 'read' &&
              `curl ${origin}/api/v1/salt_minion -H "Authorization: Bearer $AGARTHA_TOKEN"`}
            {access === 'run' &&
              `curl -X POST ${origin}/api/v1/runs \\
  -H "Authorization: Bearer $AGARTHA_TOKEN" \\
  -H "Content-Type: application/json" \\
  -d '{"saved_job_id": ${jobs[0] ?? 12}, "answers": {}}'

curl ${origin}/api/v1/runs/<id> -H "Authorization: Bearer $AGARTHA_TOKEN"`}
          </Typography>
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button variant="contained" onClick={onClose}>
          Done
        </Button>
      </DialogActions>
    </Dialog>
  );
};

/** Lets users create and revoke the tokens that scripts use to start jobs. */
const ApiTokens: React.FC = () => {
  const queryClient = useQueryClient();
  const superuser = useSession().authUser?.is_superuser ?? false;
  const [everyone, setEveryone] = useState(false);
  const [name, setName] = useState('');
  const { data: limits = { max_days: 365, default_days: 90 } } = useQuery({
    queryKey: queryKeys.tokens.limits(),
    queryFn: async ({ signal }) => (await apiClient.get<Limits>(`${URL}/limits`, { signal })).data,
    staleTime: Infinity,
  });
  // Until the user picks a lifetime, the server's suggestion applies.
  const [picked, setPicked] = useState<number | null>(null);
  const [customDays, setCustomDays] = useState('');
  const days = picked ?? limits.default_days;
  const custom = days === CUSTOM;
  const customValue = Number(customDays);
  const customValid =
    Number.isInteger(customValue) && customValue >= 1 && customValue <= (limits.max_days || 3650);
  const [use, setUse] = useState<Use>('run');
  const [jobs, setJobs] = useState<number[]>([]);
  const [pillar, setPillar] = useState(false);
  const [actions, setActions] = useState<TokenAction[]>([]);
  // 0 is the user's own account.
  const [owner, setOwner] = useState(0);
  const forOthers = superuser && (use === 'actions' || use === 'jobs');
  const { data: users = [] } = useAdminUsers(forOthers);
  const services = users.filter((user) => user.two_factor_exempt && user.is_active);
  const { data: savedJobs = [] } = useSavedJobs();
  const serviceJobs = useServiceJobs(forOthers && use === 'jobs' ? owner : 0);
  const offeredJobs = owner === 0 ? savedJobs : (serviceJobs.data ?? []);
  const jobName = (id: number) =>
    [...offeredJobs, ...savedJobs].find((job) => job.id === id)?.name ?? `Job ${id}`;
  const describeUse = (token: ApiToken) => {
    if (token.access === 'actions')
      return token.actions.map((action) => TOKEN_ACTIONS[action].label).join('; ');
    if (token.access === 'read') return token.pillar ? 'Only read, with pillar' : 'Only read';
    return token.saved_job_ids.length > 0
      ? `Run ${token.saved_job_ids.map(jobName).join(', ')}`
      : 'Run and follow jobs';
  };
  const [created, setCreated] = useState<(ApiToken & { token: string }) | null>(null);
  const [revoking, setRevoking] = useState<ApiToken | null>(null);
  const all = superuser && everyone;
  const { data: tokens = [], error } = useApiTokens(all);
  const refresh = () => queryClient.invalidateQueries({ queryKey: queryKeys.tokens.all() });
  const create = useMutation({
    mutationFn: async () =>
      (
        await apiClient.post<ApiToken & { token: string }>(URL, {
          name: name.trim(),
          days: custom ? customValue : days,
          access: use === 'jobs' ? 'run' : use,
          saved_job_ids: use === 'jobs' ? jobs : [],
          pillar: use === 'read' && pillar,
          ...(use === 'actions' && { actions }),
          ...(forOthers && { user_id: owner }),
        })
      ).data,
    onSuccess: (token) => {
      setCreated(token);
      setName('');
      setJobs([]);
      setPillar(false);
      setActions([]);
      void refresh();
    },
  });
  const revoke = useMutation({
    mutationFn: (id: number) => apiClient.delete(`${URL}/${id}`),
    onSuccess: () => {
      setRevoking(null);
      void refresh();
    },
  });

  return (
    <Stack spacing={2}>
      <Typography variant="h6">API tokens</Typography>
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        Scripts, such as deployment pipelines, can use a token to run saved jobs and schedules and
        follow the results, or only to read minions, returns, conformity and jobs. Returns can hold
        secrets too. For services, a token can also be limited to actions such as deleting minion
        keys. Tokens have the Salt permissions of their owner at that time, and can do nothing else.
      </Typography>
      <Stack
        direction="row"
        spacing={1}
        useFlexGap
        sx={{ alignItems: 'flex-start', flexWrap: 'wrap' }}
        component="form"
        onSubmit={(event: React.SyntheticEvent) => {
          event.preventDefault();
          create.mutate();
        }}
      >
        <TextField
          size="small"
          label="Name"
          placeholder="Deployment pipeline"
          value={name}
          onChange={(event) => setName(event.target.value)}
          slotProps={{ htmlInput: { maxLength: 100 } }}
        />
        <TextField
          select
          size="small"
          label="Expires after"
          value={days}
          onChange={(event) => setPicked(Number(event.target.value))}
        >
          {lifetimes(limits).map(([value, label]) => (
            <MenuItem key={value} value={value}>
              {label}
            </MenuItem>
          ))}
          <MenuItem value={CUSTOM}>Other…</MenuItem>
        </TextField>
        {custom && (
          <TextField
            size="small"
            type="number"
            label="Days"
            value={customDays}
            error={customDays !== '' && !customValid}
            helperText={limits.max_days ? `At most ${limits.max_days}` : undefined}
            onChange={(event) => setCustomDays(event.target.value)}
            slotProps={{ htmlInput: { min: 1, max: limits.max_days || 3650, step: 1 } }}
            sx={{ width: 110 }}
          />
        )}
        <TextField
          select
          size="small"
          label="Can"
          value={use}
          onChange={(event) => setUse(event.target.value as Use)}
        >
          {USES.map(([value, label]) => (
            <MenuItem key={value} value={value}>
              {label}
            </MenuItem>
          ))}
        </TextField>
        {forOthers && services.length > 0 && (
          <TextField
            select
            size="small"
            label="For"
            value={owner}
            onChange={(event) => {
              setOwner(Number(event.target.value));
              // Another account can use other jobs.
              setJobs([]);
            }}
          >
            <MenuItem value={0}>Myself</MenuItem>
            {services.map((user) => (
              <MenuItem key={user.id} value={user.id}>
                {user.username}
              </MenuItem>
            ))}
          </TextField>
        )}
        {use === 'jobs' && (
          <Autocomplete
            multiple
            size="small"
            sx={{ minWidth: 260 }}
            value={jobs}
            options={offeredJobs.map((job) => job.id)}
            getOptionLabel={jobName}
            onChange={(_, value) => setJobs(value)}
            renderOption={({ key: _, ...props }, id) => (
              <li {...props} key={id}>
                {jobName(id)}
              </li>
            )}
            noOptionsText={owner === 0 ? 'No saved jobs' : 'This account can’t use any saved jobs'}
            renderInput={(input) => (
              <TextField
                {...input}
                label="Saved jobs"
                error={serviceJobs.isError}
                helperText={serviceJobs.isError ? errorMessage(serviceJobs.error) : undefined}
              />
            )}
          />
        )}
        {use === 'read' && (
          <FormControlLabel
            control={
              <Checkbox checked={pillar} onChange={(event) => setPillar(event.target.checked)} />
            }
            label="Include pillar, which often holds secrets"
          />
        )}
        {use === 'actions' && (
          <Stack sx={{ width: 1 }}>
            {ACTIONS.map((action) => (
              <FormControlLabel
                key={action}
                control={
                  <Checkbox
                    size="small"
                    checked={actions.includes(action)}
                    onChange={(event) =>
                      setActions(
                        ACTIONS.filter((other) =>
                          other === action ? event.target.checked : actions.includes(other)
                        )
                      )
                    }
                  />
                }
                label={`${TOKEN_ACTIONS[action].label} (needs ${TOKEN_ACTIONS[action].permission})`}
              />
            ))}
            {actions.includes('cache.read') && (
              <Alert severity="warning">
                Salt’s cache holds the pillar of all minions, which often has secrets.
              </Alert>
            )}
          </Stack>
        )}
        <Button
          type="submit"
          variant="outlined"
          disabled={
            !name.trim() ||
            (custom && !customValid) ||
            (use === 'jobs' && jobs.length === 0) ||
            (use === 'actions' && actions.length === 0) ||
            create.isPending
          }
        >
          Create token
        </Button>
      </Stack>
      {superuser && (
        <FormControlLabel
          control={
            <Switch checked={everyone} onChange={(event) => setEveryone(event.target.checked)} />
          }
          label="Show the tokens of all users"
        />
      )}
      {(error ?? create.error) && (
        <Alert severity="error">{errorMessage(error ?? create.error)}</Alert>
      )}
      {tokens.length > 0 && (
        <Table size="small" aria-label="API tokens">
          <TableHead>
            <TableRow>
              <TableCell>Name</TableCell>
              <TableCell>Starts with</TableCell>
              {all && <TableCell>Owner</TableCell>}
              <TableCell>Can</TableCell>
              <TableCell sx={{ whiteSpace: 'nowrap' }}>Last used</TableCell>
              <TableCell>Expires</TableCell>
              <TableCell />
            </TableRow>
          </TableHead>
          <TableBody>
            {tokens.map((token) => (
              <TableRow key={token.id}>
                <TableCell sx={{ minWidth: 120 }}>{token.name}</TableCell>
                <TableCell sx={{ fontFamily: 'monospace', whiteSpace: 'nowrap' }}>
                  {token.prefix}…
                </TableCell>
                {all && <TableCell>{token.owner}</TableCell>}
                <TableCell>{describeUse(token)}</TableCell>
                <TableCell>
                  {token.last_used_at ? formatTime(token.last_used_at) : 'Never'}
                </TableCell>
                <TableCell sx={{ color: token.expired ? 'error.main' : undefined }}>
                  {token.expires_at ? formatTime(token.expires_at) : 'Never'}
                  {token.expired && ' (expired)'}
                </TableCell>
                <TableCell>
                  <Button size="small" color="error" onClick={() => setRevoking(token)}>
                    Revoke
                  </Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      {created && <NewToken token={created} onClose={() => setCreated(null)} />}
      {revoking && (
        <ConfirmDialog
          title={`Revoke ${revoking.name}?`}
          action="Revoke"
          color="error"
          disabled={revoke.isPending}
          onClose={() => {
            revoke.reset();
            setRevoking(null);
          }}
          onConfirm={() => revoke.mutate(revoking.id)}
        >
          <Typography>
            Scripts that use it stop working right away. This can’t be undone.
          </Typography>
          {revoke.error && <Alert severity="error">{errorMessage(revoke.error)}</Alert>}
        </ConfirmDialog>
      )}
    </Stack>
  );
};

export default ApiTokens;
