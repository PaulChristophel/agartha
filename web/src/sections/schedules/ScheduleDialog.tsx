import { Link } from 'react-router-dom';
import React, { useState } from 'react';

import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import Checkbox from '@mui/material/Checkbox';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import DialogTitle from '@mui/material/DialogTitle';
import Autocomplete from '@mui/material/Autocomplete';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import FormControlLabel from '@mui/material/FormControlLabel';

import { useSavedJobs } from 'src/hooks/savedJobs/useSavedJobs.ts';
import {
  useChannels,
  type Channel,
  type Schedule,
  useTestChannel,
  useSaveSchedule,
  type WebhookInput,
  type ScheduleInput,
} from 'src/hooks/schedules/useSchedules.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { useSession } from 'src/api/session.ts';

import { totalMinutes } from '../rollouts/steps.ts';
import SurveyFields from '../survey/SurveyFields.tsx';
import WebhookDetails, { CopyField } from './WebhookDetails.tsx';
import { answered, type Answers, missingAnswer, initialAnswers } from '../survey/survey.ts';
import {
  WEEKDAYS,
  newTiming,
  readTiming,
  writeTiming,
  type Repeat,
  type Timing,
  webhookAddress,
  browserTimeZone,
} from './timing.ts';

const REPEATS: [Repeat, string][] = [
  ['once', 'Once'],
  ['hourly', 'Every hour'],
  ['daily', 'Every day'],
  ['weekly', 'On days of the week'],
  ['monthly', 'Every month'],
  ['cron', 'Cron expression'],
];

const NOTIFY: [ScheduleInput['notify'], string][] = [
  ['never', 'Nobody'],
  ['failure', 'If it fails or doesn’t run'],
  ['always', 'After every run'],
];

const labelOf = ({ name, type }: Channel) =>
  name === '@me' ? 'My email address' : `${name} (${type})`;

interface ScheduleDialogProps {
  /** An existing schedule to change. */
  schedule?: Schedule;
  /** The saved job that is chosen at first. */
  jobId?: number;
  onClose: () => void;
}

const ScheduleDialog: React.FC<ScheduleDialogProps> = ({ schedule, jobId, onClose }) => {
  const username = useSession().authUser?.username;
  const { data: jobs = [], isPending } = useSavedJobs();
  const { data: channels = [] } = useChannels();
  const save = useSaveSchedule();
  const test = useTestChannel();
  const own = jobs.filter(({ owner }) => owner === username);
  const [job, setJob] = useState(schedule?.job_id ?? jobId ?? 0);
  const [timeZone, setTimeZone] = useState(schedule?.time_zone ?? browserTimeZone());
  const [timing, setTiming] = useState<Timing>(() =>
    schedule ? readTiming(schedule.cron, schedule.run_at, schedule.time_zone) : newTiming
  );
  const [webhook, setWebhook] = useState<WebhookInput | null>(
    schedule?.webhook ? { event: schedule.webhook.event, pattern: schedule.webhook.pattern } : null
  );
  const [newSecret, setNewSecret] = useState(false);
  const [chosenLimit, setTimeLimit] = useState(schedule ? String(schedule.time_limit) : null);
  const [notify, setNotify] = useState<ScheduleInput['notify']>(schedule?.notify ?? 'never');
  const [chosen, setChosen] = useState(schedule?.channels ?? []);
  const [answers, setAnswers] = useState<Answers>(schedule?.answers ?? {});
  const selected = own.find(({ id }) => id === job);
  const isRollout = Boolean(selected?.steps?.length);
  // A rollout needs the time of all its steps.
  const timeLimit =
    chosenLimit ?? String(isRollout ? Math.min(totalMinutes(selected?.steps ?? []), 10_080) : 60);
  const questions = selected?.survey ?? [];
  const shownAnswers = { ...initialAnswers(questions), ...answers };
  const missing = missingAnswer(questions, shownAnswers);

  const change = (value: Partial<Timing>) => setTiming((current) => ({ ...current, ...value }));
  const { error, ...times } = webhook
    ? { cron: '', run_at: null, error: '' }
    : writeTiming(timing, timeZone);
  const created = save.data?.webhook;
  const minutes = Number(timeLimit);
  const limitValid = Number.isInteger(minutes) && minutes >= 1 && minutes <= 10_080;
  // Channels that the administrator removed still show, so that they can be taken out.
  const names = [...new Set([...channels.map(({ name }) => name), ...chosen])];
  const channelLabel = (name: string) => {
    const channel = channels.find((item) => item.name === name);
    return channel ? labelOf(channel) : `${name} (no longer available)`;
  };
  const ready =
    own.some(({ id }) => id === job) &&
    !error &&
    limitValid &&
    (notify === 'never' || chosen.length > 0) &&
    missing === null;

  const submit = (event: React.SyntheticEvent) => {
    event.preventDefault();
    save.mutate(
      {
        id: schedule?.id,
        input: {
          ...times,
          job_id: job,
          time_zone: timeZone,
          // A job that ran once is over, so a new time turns it on again.
          enabled:
            (webhook ? !schedule?.webhook : timing.repeat === 'once') ||
            (schedule?.enabled ?? true),
          webhook,
          new_secret: newSecret,
          time_limit: minutes,
          notify,
          channels: chosen,
          // Unanswered questions get the defaults that they have when the job runs.
          answers: Object.fromEntries(
            Object.entries(answered(answers)).filter(([name]) =>
              questions.some(({ variable }) => variable === name)
            )
          ),
        },
      },
      {
        onSuccess: (saved) => {
          // A new secret has to be shown first.
          if (!saved.webhook?.secret) onClose();
        },
      }
    );
  };

  if (created?.secret) {
    return <WebhookDetails path={created.path} secret={created.secret} onClose={onClose} />;
  }

  return (
    <Dialog open fullWidth maxWidth="sm" onClose={onClose}>
      <form onSubmit={submit}>
        <DialogTitle>{schedule ? 'Edit schedule' : 'New schedule'}</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            {!isPending && own.length === 0 ? (
              <Alert severity="info">
                Only your own saved jobs can be scheduled. Save a command or a playbook run first,
                or copy a shared one, on the <Link to="/saved-jobs">saved jobs</Link> page.
              </Alert>
            ) : (
              <TextField
                select
                required
                label="Saved job"
                value={own.some(({ id }) => id === job) ? job : ''}
                onChange={(event) => setJob(Number(event.target.value))}
              >
                {own.map(({ id, name }) => (
                  <MenuItem key={id} value={id}>
                    {name}
                  </MenuItem>
                ))}
              </TextField>
            )}
            {questions.length > 0 && (
              <>
                <Typography variant="subtitle2">Answers for the survey</Typography>
                <SurveyFields questions={questions} answers={shownAnswers} onChange={setAnswers} />
              </>
            )}
            <TextField
              select
              label="Repeat"
              value={webhook ? 'webhook' : timing.repeat}
              onChange={(event) => {
                if (event.target.value === 'webhook') {
                  setWebhook({ event: 'push', pattern: '' });
                } else {
                  setWebhook(null);
                  change({ repeat: event.target.value as Repeat });
                }
              }}
            >
              <MenuItem value="webhook">After a push or tag in Git</MenuItem>
              {REPEATS.map(([value, label]) => (
                <MenuItem key={value} value={value}>
                  {label}
                </MenuItem>
              ))}
            </TextField>
            {webhook && (
              <>
                <TextField
                  select
                  label="Run after"
                  value={webhook.event}
                  onChange={(event) =>
                    setWebhook({ ...webhook, event: event.target.value as WebhookInput['event'] })
                  }
                >
                  <MenuItem value="push">A push to a branch</MenuItem>
                  <MenuItem value="tag">A new tag</MenuItem>
                </TextField>
                <TextField
                  label={webhook.event === 'tag' ? 'Tags (optional)' : 'Branches (optional)'}
                  placeholder={webhook.event === 'tag' ? 'v*' : 'main'}
                  value={webhook.pattern}
                  helperText="Empty means all. A * stands for anything except a slash, as in release/*."
                  onChange={(event) => setWebhook({ ...webhook, pattern: event.target.value })}
                  slotProps={{
                    inputLabel: { shrink: true },
                    htmlInput: { maxLength: 255, style: { fontFamily: 'monospace' } },
                  }}
                />
                <Typography variant="body2" sx={{ color: 'text.secondary' }}>
                  {questions.length > 0
                    ? 'The answers above can use {{ commit }}, {{ branch }}, {{ tag }} and {{ repository }} of the webhook.'
                    : 'To use the commit or branch, let the saved job ask for a value, and answer it here with {{ commit }} or {{ branch }}.'}
                </Typography>
                {schedule?.webhook ? (
                  <>
                    <CopyField label="Address" value={webhookAddress(schedule.webhook.path)} />
                    <FormControlLabel
                      control={
                        <Checkbox
                          checked={newSecret}
                          onChange={(event) => setNewSecret(event.target.checked)}
                        />
                      }
                      label="Make a new address and secret; the old ones stop working"
                    />
                  </>
                ) : (
                  <Alert severity="info">
                    After saving, you get an address and a secret for your Git server.
                  </Alert>
                )}
              </>
            )}
            {!webhook && timing.repeat === 'once' && (
              <TextField
                required
                label="Run at"
                type="datetime-local"
                value={timing.once}
                onChange={(event) => change({ once: event.target.value })}
                slotProps={{ inputLabel: { shrink: true } }}
              />
            )}
            {!webhook && timing.repeat === 'hourly' && (
              <TextField
                required
                label="Minute"
                type="number"
                value={timing.minute}
                error={error !== ''}
                helperText={error}
                onChange={(event) => change({ minute: parseInt(event.target.value, 10) })}
                slotProps={{ htmlInput: { min: 0, max: 59 } }}
              />
            )}
            {!webhook && timing.repeat === 'weekly' && (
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
                {/* Most people start the week on Monday. */}
                {[1, 2, 3, 4, 5, 6, 0].map((day) => (
                  <MenuItem key={day} value={day}>
                    {WEEKDAYS[day]}
                  </MenuItem>
                ))}
              </TextField>
            )}
            {!webhook && timing.repeat === 'monthly' && (
              <TextField
                required
                label="Day of the month"
                type="number"
                value={timing.day}
                helperText={timing.day > 28 ? 'Shorter months are skipped.' : undefined}
                onChange={(event) => change({ day: parseInt(event.target.value, 10) })}
                slotProps={{ htmlInput: { min: 1, max: 31 } }}
              />
            )}
            {!webhook && ['daily', 'weekly', 'monthly'].includes(timing.repeat) && (
              <TextField
                required
                label="Time"
                type="time"
                value={timing.time}
                onChange={(event) => change({ time: event.target.value })}
                slotProps={{ inputLabel: { shrink: true } }}
              />
            )}
            {!webhook && timing.repeat === 'cron' && (
              <TextField
                required
                label="Cron expression"
                value={timing.cron}
                error={error !== ''}
                helperText={error || 'Minute, hour, day of the month, month and weekday.'}
                onChange={(event) => change({ cron: event.target.value })}
                slotProps={{ htmlInput: { style: { fontFamily: 'monospace' } } }}
              />
            )}
            {!webhook && (
              <Autocomplete
                disableClearable
                options={[...new Set(['UTC', timeZone, ...Intl.supportedValuesOf('timeZone')])]}
                value={timeZone}
                onChange={(_event, value) => setTimeZone(value)}
                renderInput={(params) => <TextField {...params} label="Time zone" />}
              />
            )}
            <TextField
              required
              label="Time limit in minutes"
              type="number"
              value={timeLimit}
              error={!limitValid}
              helperText={
                isRollout
                  ? 'For all steps together, with the waits between them. No step starts after it.'
                  : 'A run without all results by then counts as failed, for example because a minion is down. The job isn’t stopped.'
              }
              onChange={(event) => setTimeLimit(event.target.value)}
              slotProps={{ htmlInput: { min: 1, max: 10_080 } }}
            />
            <TextField
              select
              label="Notify"
              value={notify}
              onChange={(event) => setNotify(event.target.value as ScheduleInput['notify'])}
            >
              {NOTIFY.map(([value, label]) => (
                <MenuItem key={value} value={value}>
                  {label}
                </MenuItem>
              ))}
            </TextField>
            {notify !== 'never' && names.length === 0 && (
              <Alert severity="info">
                No way to send notifications is set up. An administrator can add email, Teams, Slack
                and other webhooks in the configuration of Agartha.
              </Alert>
            )}
            {notify !== 'never' && names.length > 0 && (
              <TextField
                select
                label="Send to"
                value={chosen}
                error={chosen.length === 0}
                helperText="Messages name the job, the result and the minions, but no output."
                onChange={(event) => setChosen(event.target.value as unknown as string[])}
                slotProps={{ select: { multiple: true } }}
              >
                {names.map((name) => (
                  <MenuItem key={name} value={name}>
                    {channelLabel(name)}
                  </MenuItem>
                ))}
              </TextField>
            )}
            {notify !== 'never' &&
              chosen.map((name) => (
                <Button
                  key={name}
                  size="small"
                  disabled={test.isPending}
                  onClick={() => test.mutate(name)}
                  sx={{ alignSelf: 'flex-start' }}
                >
                  Send a test to {channelLabel(name)}
                </Button>
              ))}
            {test.data && (
              <Alert severity="success">A test was sent to {channelLabel(test.data)}.</Alert>
            )}
            {test.error && <Alert severity="error">{errorMessage(test.error)}</Alert>}
            <Alert severity="info">
              The job runs with the Salt permissions that you have at that time.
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

export default ScheduleDialog;
