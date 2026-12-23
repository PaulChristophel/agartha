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

import { useSavedJobs } from 'src/hooks/savedJobs/useSavedJobs.ts';
import { TOKENS_URL, useApiTokens, type ApiToken } from 'src/hooks/tokens/useApiTokens.ts';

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

type Use = 'run' | 'jobs' | 'read';

const USES: [Use, string][] = [
  ['run', 'Run and follow jobs'],
  ['jobs', 'Run and follow chosen jobs'],
  ['read', 'Only read'],
];

/** Shows a new token once, with how to use it. */
const NewToken: React.FC<{ token: ApiToken & { token: string }; onClose: () => void }> = ({
  token: { token, access, pillar, saved_job_ids: jobs },
  onClose,
}) => {
  const [copied, setCopied] = useState(false);
  const { origin } = window.location;
  return (
    <Dialog open fullWidth maxWidth="md" onClose={onClose}>
      <DialogTitle>Your new API token</DialogTitle>
      <DialogContent>
        <Stack spacing={2}>
          <Alert severity="warning">
            Copy it now: it can’t be shown again. Anyone with it can{' '}
            {access === 'read'
              ? `read what you can, such as grains, ${pillar ? 'pillar and ' : ''}returns and jobs`
              : `run ${jobs.length > 0 ? 'the chosen' : 'your'} saved jobs with your Salt permissions`}
            , so keep it like a password.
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
            {access === 'read'
              ? 'For example, to list minions:'
              : `For example, to run saved job ${jobs[0] ?? 12} and follow it:`}
          </Typography>
          <Typography
            component="pre"
            sx={{ fontFamily: 'monospace', fontSize: 13, whiteSpace: 'pre-wrap', m: 0 }}
          >
            {access === 'read'
              ? `curl ${origin}/api/v1/salt_minion -H "Authorization: Bearer $AGARTHA_TOKEN"`
              : `curl -X POST ${origin}/api/v1/runs \\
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
  const { data: savedJobs = [] } = useSavedJobs();
  const jobName = (id: number) => savedJobs.find((job) => job.id === id)?.name ?? `Job ${id}`;
  const describeUse = (token: ApiToken) => {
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
          access: use === 'read' ? 'read' : 'run',
          saved_job_ids: use === 'jobs' ? jobs : [],
          pillar: use === 'read' && pillar,
        })
      ).data,
    onSuccess: (token) => {
      setCreated(token);
      setName('');
      setJobs([]);
      setPillar(false);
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
        secrets too. They have your Salt permissions at that time. Tokens can do nothing else.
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
        {use === 'jobs' && (
          <Autocomplete
            multiple
            size="small"
            sx={{ minWidth: 260 }}
            value={jobs}
            options={savedJobs.map((job) => job.id)}
            getOptionLabel={jobName}
            onChange={(_, value) => setJobs(value)}
            renderOption={({ key: _, ...props }, id) => (
              <li {...props} key={id}>
                {jobName(id)}
              </li>
            )}
            renderInput={(input) => <TextField {...input} label="Saved jobs" />}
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
        <Button
          type="submit"
          variant="outlined"
          disabled={
            !name.trim() ||
            (custom && !customValid) ||
            (use === 'jobs' && jobs.length === 0) ||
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
