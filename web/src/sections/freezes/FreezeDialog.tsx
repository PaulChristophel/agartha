import React, { useState } from 'react';
import { format, addDays } from 'date-fns';
import { toZonedTime, fromZonedTime } from 'date-fns-tz';

import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import Switch from '@mui/material/Switch';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';
import DialogTitle from '@mui/material/DialogTitle';
import Autocomplete from '@mui/material/Autocomplete';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import FormControlLabel from '@mui/material/FormControlLabel';

import { useAllJobs, type Freeze, useSaveFreeze } from 'src/hooks/freezes/useFreezes.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import {
  WEEKDAYS,
  newTiming,
  readTiming,
  writeTiming,
  type Timing,
  browserTimeZone,
} from '../schedules/timing.ts';

type Repeat = 'once' | 'weekly' | 'cron';

const LOCAL = "yyyy-MM-dd'T'HH:mm";

const toLocal = (time: string | null, zone: string) =>
  time ? format(toZonedTime(time, zone), LOCAL) : '';

const fromLocal = (time: string, zone: string) => {
  const date = time ? fromZonedTime(time, zone) : new Date(NaN);
  return Number.isNaN(date.getTime()) ? null : date.toISOString();
};

/** Shows how a stored freeze comes back. Daily ones are those on all days of the week. */
function readRepeat(freeze: Freeze | undefined, zone: string): { repeat: Repeat; timing: Timing } {
  const fresh: Timing = {
    ...newTiming,
    repeat: 'weekly',
    time: '06:00',
    weekdays: [1, 2, 3, 4, 5],
  };
  if (!freeze?.cron) return { repeat: 'once', timing: { ...fresh, cron: '0 6 * * 1-5' } };
  const timing = readTiming(freeze.cron, null, zone);
  if (timing.repeat === 'daily') {
    return {
      repeat: 'weekly',
      timing: { ...timing, repeat: 'weekly', weekdays: [0, 1, 2, 3, 4, 5, 6] },
    };
  }
  return timing.repeat === 'weekly'
    ? { repeat: 'weekly', timing }
    : { repeat: 'cron', timing: { ...timing, repeat: 'cron', cron: freeze.cron } };
}

/** Plans or changes a change freeze. */
const FreezeDialog: React.FC<{ freeze?: Freeze; onClose: () => void }> = ({ freeze, onClose }) => {
  const [name, setName] = useState(freeze?.name ?? '');
  const [reason, setReason] = useState(freeze?.reason ?? '');
  const [enabled, setEnabled] = useState(freeze?.enabled ?? true);
  const [zone, setZone] = useState(freeze?.time_zone ?? browserTimeZone());
  const [starts, setStarts] = useState(() =>
    freeze ? toLocal(freeze.starts_at, zone) : format(new Date(), LOCAL)
  );
  const [ends, setEnds] = useState(() =>
    freeze ? toLocal(freeze.ends_at, zone) : format(addDays(new Date(), 1), LOCAL)
  );
  const [first] = useState(() => readRepeat(freeze, zone));
  const [repeat, setRepeat] = useState<Repeat>(first.repeat);
  const [timing, setTiming] = useState(first.timing);
  const [hours, setHours] = useState(`${(freeze?.duration || 960) / 60}`);
  const [skip, setSkip] = useState(freeze?.skip ?? false);
  const [exempt, setExempt] = useState(freeze?.exempt_jobs ?? []);
  const { data: jobs = [] } = useAllJobs();
  const save = useSaveFreeze();

  const change = (part: Partial<Timing>) => setTiming({ ...timing, ...part });
  const jobName = (id: number) => {
    const job = jobs.find((other) => other.id === id);
    return job ? `${job.name} (${job.owner})` : `Job ${id}`;
  };
  const single = repeat === 'once';
  const written = writeTiming({ ...timing, repeat }, zone);
  const from = fromLocal(starts, zone);
  const until = fromLocal(ends, zone);
  const minutes = Math.round(Number(hours) * 60);
  const hoursValid = minutes >= 1 && minutes <= 7 * 24 * 60;
  const backwards = from !== null && until !== null && until <= from;
  const ready =
    name.trim() !== '' &&
    (single ? from !== null && until !== null && !backwards : written.error === '' && hoursValid);

  return (
    <Dialog open fullWidth maxWidth="sm" onClose={onClose}>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          save.mutate(
            {
              id: freeze?.id,
              input: {
                name: name.trim(),
                reason: reason.trim(),
                enabled,
                starts_at: single ? from : null,
                ends_at: single ? until : null,
                cron: single ? '' : written.cron,
                duration: single ? 0 : minutes,
                time_zone: zone,
                skip,
                exempt_jobs: exempt,
              },
            },
            { onSuccess: onClose }
          );
        }}
      >
        <DialogTitle>{freeze ? `Change ${freeze.name}` : 'New change freeze'}</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            <TextField
              required
              label="Name"
              value={name}
              onChange={(event) => setName(event.target.value)}
              slotProps={{ htmlInput: { maxLength: 100 } }}
            />
            <TextField
              multiline
              label="Reason"
              helperText="Everyone sees it while the freeze is on."
              value={reason}
              onChange={(event) => setReason(event.target.value)}
              slotProps={{ htmlInput: { maxLength: 1000 } }}
            />
            <TextField
              select
              label="When"
              value={repeat}
              onChange={(event) => setRepeat(event.target.value as Repeat)}
            >
              <MenuItem value="once">Once, from one time to another</MenuItem>
              <MenuItem value="weekly">On days of the week</MenuItem>
              <MenuItem value="cron">Cron expression</MenuItem>
            </TextField>
            {single && (
              <>
                <TextField
                  required
                  label="From"
                  type="datetime-local"
                  value={starts}
                  onChange={(event) => setStarts(event.target.value)}
                  slotProps={{ inputLabel: { shrink: true } }}
                />
                <TextField
                  required
                  label="Until"
                  type="datetime-local"
                  value={ends}
                  error={backwards}
                  helperText={backwards ? 'It has to end after it starts.' : undefined}
                  onChange={(event) => setEnds(event.target.value)}
                  slotProps={{ inputLabel: { shrink: true } }}
                />
              </>
            )}
            {repeat === 'weekly' && (
              <>
                <TextField
                  select
                  label="Days"
                  value={timing.weekdays}
                  error={timing.weekdays.length === 0}
                  onChange={(event) =>
                    change({ weekdays: event.target.value as unknown as number[] })
                  }
                  slotProps={{ select: { multiple: true } }}
                >
                  {[1, 2, 3, 4, 5, 6, 0].map((day) => (
                    <MenuItem key={day} value={day}>
                      {WEEKDAYS[day]}
                    </MenuItem>
                  ))}
                </TextField>
                <TextField
                  required
                  label="Starts at"
                  type="time"
                  value={timing.time}
                  onChange={(event) => change({ time: event.target.value })}
                  slotProps={{ inputLabel: { shrink: true } }}
                />
              </>
            )}
            {repeat === 'cron' && (
              <TextField
                required
                label="Cron expression"
                value={timing.cron}
                error={written.error !== ''}
                helperText={
                  written.error || 'When it starts: minute, hour, day, month and weekday.'
                }
                onChange={(event) => change({ cron: event.target.value })}
                slotProps={{ htmlInput: { style: { fontFamily: 'monospace' } } }}
              />
            )}
            {!single && (
              <TextField
                required
                label="Hours"
                type="number"
                value={hours}
                error={!hoursValid}
                helperText="How long it lasts each time. To only allow changes at night, freeze the day."
                onChange={(event) => setHours(event.target.value)}
                slotProps={{ htmlInput: { min: 0, max: 168, step: 'any' } }}
              />
            )}
            <Autocomplete
              disableClearable
              options={[...new Set(['UTC', zone, ...Intl.supportedValuesOf('timeZone')])]}
              value={zone}
              onChange={(_, value) => setZone(value)}
              renderInput={(params) => <TextField {...params} label="Time zone" />}
            />
            <TextField
              select
              label="Schedules, webhooks and API tokens"
              value={skip ? 'skip' : 'wait'}
              helperText={
                skip
                  ? 'Runs during the freeze are listed as missed. Requests with API tokens are refused.'
                  : 'Runs are queued and start as soon as the freeze ends, whatever time that is. Each schedule queues one run at most.'
              }
              onChange={(event) => setSkip(event.target.value === 'skip')}
            >
              <MenuItem value="wait">Wait for the end</MenuItem>
              <MenuItem value="skip">Don’t start</MenuItem>
            </TextField>
            <Autocomplete
              multiple
              options={jobs.map((job) => job.id)}
              value={exempt}
              getOptionLabel={jobName}
              onChange={(_, value) => setExempt(value)}
              renderOption={({ key: _, ...props }, id) => (
                <li {...props} key={id}>
                  {jobName(id)}
                </li>
              )}
              renderInput={(input) => (
                <TextField
                  {...input}
                  label="Jobs that run anyway"
                  helperText="Whoever can edit such a job decides what it does during the freeze."
                />
              )}
            />
            <FormControlLabel
              control={
                <Switch checked={enabled} onChange={(event) => setEnabled(event.target.checked)} />
              }
              label="On"
            />
            <Alert severity="info">
              Rollouts pause before their next step. What people start by hand still runs, and so
              does what is already running.
            </Alert>
            {save.error && <Alert severity="error">{errorMessage(save.error)}</Alert>}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" variant="contained" disabled={!ready || save.isPending}>
            Save
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
};

export default FreezeDialog;
