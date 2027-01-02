import { useSearchParams } from 'react-router-dom';
import React, { useState, useEffect } from 'react';

import Alert from '@mui/material/Alert';
import Paper from '@mui/material/Paper';
import Stack from '@mui/material/Stack';
import Table from '@mui/material/Table';
import Button from '@mui/material/Button';
import Checkbox from '@mui/material/Checkbox';
import MenuItem from '@mui/material/MenuItem';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import TableContainer from '@mui/material/TableContainer';
import TablePagination from '@mui/material/TablePagination';
import FormControlLabel from '@mui/material/FormControlLabel';
import CircularProgress from '@mui/material/CircularProgress';

import useDebounce from 'src/hooks/useDebounce.ts';
import { useAuditLog } from 'src/hooks/auditLog/useAuditLog.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { useSession } from 'src/api/session.ts';
import { usePreferences } from 'src/api/preferences.ts';

import AuditRow from './AuditRow.tsx';

const CATEGORIES: [string, string][] = [
  ['', 'Everything'],
  ['auth', 'Sign-ins'],
  ['salt', 'Salt commands'],
  ['key', 'Minion keys'],
  ['playbook', 'Playbooks'],
  ['salt_tree', 'States and pillar'],
  ['saved_job', 'Saved jobs'],
  ['saved_filter', 'Saved filters'],
  ['inventory', 'Inventories'],
  ['rollout', 'Rollouts'],
  ['schedule', 'Schedules'],
  ['notification', 'Notifications'],
  ['token', 'API tokens'],
  ['credential', 'Credentials'],
  ['team', 'Teams'],
  ['cache', 'Salt cache'],
  ['audit', 'Audit log'],
  ['other', 'Other'],
];

/** Turns the local time from an input into UTC. */
const toTime = (local: string | null) => {
  const time = new Date(local ?? '');
  return Number.isNaN(time.getTime()) ? undefined : time.toISOString();
};

const AuditLogView: React.FC = () => {
  const allowed = useSession().authUser?.is_superuser ?? false;
  const { rows_per_page: preferredRows } = usePreferences();
  const [params, setParams] = useSearchParams();
  const [search, setSearch] = useState(params.get('search') ?? '');
  const wanted = useDebounce(search.trim(), 300);

  const set = (name: string, value: string) =>
    setParams(
      (current) => {
        const next = new URLSearchParams(current);
        if (value) next.set(name, value);
        else next.delete(name);
        if (name !== 'page') next.delete('page');
        return next;
      },
      { replace: true }
    );
  useEffect(() => {
    if (wanted !== (params.get('search') ?? '')) set('search', wanted);
    // Only typing changes the address.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [wanted]);

  const page = Math.max(1, Number(params.get('page')) || 1);
  const perPage =
    [25, 50, 100].find((size) => size === Number(params.get('per_page'))) ?? (preferredRows || 50);
  const { data, error, isPending, isFetching, refetch } = useAuditLog(
    {
      search: params.get('search') || undefined,
      category: params.get('category') || undefined,
      failed: params.get('failed') ? true : undefined,
      since: toTime(params.get('since')),
      until: toTime(params.get('until')),
      page,
      per_page: perPage,
    },
    allowed
  );

  if (!allowed) return <Alert severity="info">Only superusers can see the audit log.</Alert>;

  return (
    <Stack spacing={2}>
      <Stack direction="row" sx={{ justifyContent: 'space-between', alignItems: 'center' }}>
        <Typography variant="h4">Audit log</Typography>
        <Button disabled={isFetching} onClick={() => void refetch()}>
          Refresh
        </Button>
      </Stack>
      <Stack direction="row" useFlexGap sx={{ flexWrap: 'wrap', alignItems: 'center', gap: 2 }}>
        <TextField
          size="small"
          label="User, action details or address"
          value={search}
          onChange={(event) => setSearch(event.target.value)}
          sx={{ flex: '1 1 260px' }}
        />
        <TextField
          select
          size="small"
          label="Show"
          value={params.get('category') ?? ''}
          onChange={(event) => set('category', event.target.value)}
          slotProps={{ select: { displayEmpty: true }, inputLabel: { shrink: true } }}
          sx={{ minWidth: 160 }}
        >
          {CATEGORIES.map(([value, label]) => (
            <MenuItem key={value} value={value}>
              {label}
            </MenuItem>
          ))}
        </TextField>
        {(['since', 'until'] as const).map((name) => (
          <TextField
            key={name}
            size="small"
            type="datetime-local"
            label={name === 'since' ? 'From' : 'To'}
            value={params.get(name) ?? ''}
            onChange={(event) => set(name, event.target.value)}
            slotProps={{ inputLabel: { shrink: true } }}
          />
        ))}
        <FormControlLabel
          control={
            <Checkbox
              checked={Boolean(params.get('failed'))}
              onChange={(event) => set('failed', event.target.checked ? 'true' : '')}
            />
          }
          label="Only failed"
        />
      </Stack>
      {isPending && <CircularProgress color="success" />}
      {error && <Alert severity="error">{errorMessage(error)}</Alert>}
      {data && (
        <Paper>
          <TableContainer>
            <Table size="small" aria-label="Audit log">
              <TableHead>
                <TableRow>
                  <TableCell>Time</TableCell>
                  <TableCell>User</TableCell>
                  <TableCell>Action</TableCell>
                  <TableCell>What</TableCell>
                  <TableCell>Result</TableCell>
                  <TableCell>Address</TableCell>
                  <TableCell />
                </TableRow>
              </TableHead>
              <TableBody>
                {data.results.map((entry) => (
                  <AuditRow key={entry.id} entry={entry} />
                ))}
                {data.results.length === 0 && (
                  <TableRow>
                    <TableCell colSpan={7}>No entries match.</TableCell>
                  </TableRow>
                )}
              </TableBody>
            </Table>
          </TableContainer>
          <TablePagination
            component="div"
            count={data.count}
            page={Math.min(page - 1, Math.max(0, Math.ceil(data.count / perPage) - 1))}
            rowsPerPage={perPage}
            rowsPerPageOptions={[25, 50, 100]}
            onPageChange={(_event, next) => set('page', String(next + 1))}
            onRowsPerPageChange={(event) => set('per_page', event.target.value)}
          />
        </Paper>
      )}
    </Stack>
  );
};

export default AuditLogView;
