import React, { useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';

import Chip from '@mui/material/Chip';
import Alert from '@mui/material/Alert';
import Paper from '@mui/material/Paper';
import Stack from '@mui/material/Stack';
import Table from '@mui/material/Table';
import Button from '@mui/material/Button';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableHead from '@mui/material/TableHead';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import TableContainer from '@mui/material/TableContainer';
import CircularProgress from '@mui/material/CircularProgress';

import { useScheduleRuns } from 'src/hooks/runs/useRuns.ts';
import {
  useSchedules,
  type Schedule,
  useRunSchedule,
  useDeleteSchedule,
  useEnableSchedule,
} from 'src/hooks/schedules/useSchedules.ts';

import formatTime from 'src/utils/formatTime.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import HelpLink from 'src/components/HelpLink.tsx';
import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import RunState from './RunState.tsx';
import HistoryDialog from './HistoryDialog.tsx';
import ScheduleDialog from './ScheduleDialog.tsx';
import FreezeNotice from '../freezes/FreezeNotice.tsx';
import { describeTiming, describeWebhook } from './timing.ts';

const ScheduleHistory: React.FC<{ schedule: Schedule; onClose: () => void }> = ({
  schedule,
  onClose,
}) => {
  const history = useScheduleRuns(schedule.id);
  return <HistoryDialog name={schedule.job_name} history={history} onClose={onClose} />;
};

const SchedulesView: React.FC = () => {
  const { data: schedules = [], error, isPending } = useSchedules();
  const [params, setParams] = useSearchParams();
  const [search, setSearch] = useState('');
  const [editing, setEditing] = useState<Schedule | 'new' | null>(null);
  const [running, setRunning] = useState<Schedule | null>(null);
  const [deleting, setDeleting] = useState<Schedule | null>(null);
  const run = useRunSchedule();
  const enable = useEnableSchedule();
  const remove = useDeleteSchedule();
  const failure = error ?? run.error ?? enable.error;
  // Notifications link to the runs of a schedule.
  const shown = schedules.find(({ id }) => String(id) === params.get('schedule'));
  const wanted = search.trim().toLowerCase();
  const rows = schedules.filter(({ job_name, owner }) =>
    [job_name, owner].some((text) => text.toLowerCase().includes(wanted))
  );

  return (
    <Stack spacing={2}>
      <Stack direction="row" sx={{ justifyContent: 'space-between', alignItems: 'center' }}>
        <Typography variant="h4">Schedules</Typography>
        <Button variant="contained" onClick={() => setEditing('new')}>
          New schedule
        </Button>
      </Stack>
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        Agartha runs these saved jobs through the Salt master. Schedules that were added to minions
        on the Run page aren’t listed here.{' '}
        <HelpLink to="scheduling">How scheduling works</HelpLink>
      </Typography>
      <FreezeNotice />
      <TextField
        size="small"
        label="Search"
        value={search}
        onChange={(event) => setSearch(event.target.value)}
      />
      {isPending && <CircularProgress color="success" />}
      {failure && <Alert severity="error">{errorMessage(failure)}</Alert>}
      {!isPending && !error && rows.length === 0 && (
        <Typography sx={{ color: 'text.secondary' }}>
          {schedules.length > 0 ? 'No schedules match.' : 'Nothing is scheduled yet.'}
        </Typography>
      )}
      {rows.length > 0 && (
        <TableContainer component={Paper}>
          <Table size="small" aria-label="Schedules">
            <TableHead>
              <TableRow>
                <TableCell>Saved job</TableCell>
                <TableCell>When</TableCell>
                <TableCell>Next run</TableCell>
                <TableCell>Last run</TableCell>
                <TableCell>Owner</TableCell>
                <TableCell>Actions</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {rows.map((schedule) => {
                const last = schedule.last_run;
                return (
                  <TableRow key={schedule.id}>
                    <TableCell sx={{ overflowWrap: 'anywhere' }}>{schedule.job_name}</TableCell>
                    <TableCell>
                      {schedule.webhook
                        ? describeWebhook(schedule.webhook)
                        : describeTiming(schedule.cron, schedule.run_at, schedule.time_zone)}
                      <Typography variant="caption" component="div" color="textSecondary">
                        {schedule.webhook ? 'Webhook' : schedule.time_zone}
                      </Typography>
                    </TableCell>
                    <TableCell>
                      {schedule.next_run && formatTime(schedule.next_run)}
                      {schedule.webhook && schedule.enabled && 'With the next webhook'}
                      {!schedule.next_run &&
                        !(schedule.webhook && schedule.enabled) &&
                        (schedule.cron || schedule.webhook || !last ? (
                          <Chip size="small" label="Paused" />
                        ) : (
                          'Done'
                        ))}
                    </TableCell>
                    <TableCell>
                      {last ? (
                        <>
                          <RunState state={last.state} />{' '}
                          {last.jid || last.steps?.length ? (
                            <Link to={last.jid ? `/job/${last.jid}` : `/rollout/${last.id}`}>
                              {formatTime(last.created_at)}
                            </Link>
                          ) : (
                            formatTime(last.created_at)
                          )}
                        </>
                      ) : (
                        'Never'
                      )}
                    </TableCell>
                    <TableCell>{schedule.owner}</TableCell>
                    <TableCell>
                      <Button
                        size="small"
                        onClick={() => setParams({ schedule: `${schedule.id}` })}
                      >
                        History
                      </Button>
                      {schedule.own && (
                        <>
                          <Button size="small" onClick={() => setRunning(schedule)}>
                            Run now
                          </Button>
                          <Button size="small" onClick={() => setEditing(schedule)}>
                            Edit
                          </Button>
                        </>
                      )}
                      {schedule.enabled && (
                        <Button
                          size="small"
                          disabled={enable.isPending}
                          onClick={() => enable.mutate({ id: schedule.id, enabled: false })}
                        >
                          Pause
                        </Button>
                      )}
                      {!schedule.enabled && schedule.own && (schedule.cron || schedule.webhook) && (
                        <Button
                          size="small"
                          disabled={enable.isPending}
                          onClick={() => enable.mutate({ id: schedule.id, enabled: true })}
                        >
                          Resume
                        </Button>
                      )}
                      <Button size="small" color="error" onClick={() => setDeleting(schedule)}>
                        Delete
                      </Button>
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        </TableContainer>
      )}

      {shown && <ScheduleHistory schedule={shown} onClose={() => setParams({})} />}
      {editing && (
        <ScheduleDialog
          schedule={editing === 'new' ? undefined : editing}
          onClose={() => setEditing(null)}
        />
      )}
      {running && (
        <ConfirmDialog
          title={`Run ${running.job_name} now?`}
          action="Run"
          onClose={() => setRunning(null)}
          onConfirm={() => {
            run.mutate(running.id);
            setRunning(null);
          }}
        >
          <Typography>
            The job starts right away and notifies the same people. The schedule stays as it is.
            {running.webhook &&
              ' Without a webhook, answers such as {{ commit }} are empty; to use real ones, let the Git server send the last webhook again.'}
          </Typography>
        </ConfirmDialog>
      )}
      {deleting && (
        <ConfirmDialog
          title={`Delete the schedule of ${deleting.job_name}?`}
          action="Delete"
          color="error"
          disabled={remove.isPending}
          onClose={() => {
            remove.reset();
            setDeleting(null);
          }}
          onConfirm={() => remove.mutate(deleting.id, { onSuccess: () => setDeleting(null) })}
        >
          <Typography>The saved job stays. The list of past runs goes away.</Typography>
          {remove.error && <Alert severity="error">{errorMessage(remove.error)}</Alert>}
        </ConfirmDialog>
      )}
    </Stack>
  );
};

export default SchedulesView;
