import React, { lazy, useState, Suspense, useEffect } from 'react';

import Box from '@mui/material/Box';
import Grid from '@mui/material/Grid';
import Alert from '@mui/material/Alert';
import Button from '@mui/material/Button';
import Switch from '@mui/material/Switch';
import Tooltip from '@mui/material/Tooltip';
import Checkbox from '@mui/material/Checkbox';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import FormControlLabel from '@mui/material/FormControlLabel';

import FunctionField from './FunctionField.tsx';
import ScheduleFields from './ScheduleFields.tsx';
import {
  hasTarget,
  parsePillar,
  TARGET_TYPES,
  CLIENT_TYPES,
  type Schedule,
  supportsAsync,
  supportsBatch,
  BATCH_TIMEOUT,
  BATCH_PATTERN,
  parseFormArgs,
  type ClientType,
  type RunCommand,
  scheduleCommand,
  parseFormKwargs,
  isBackgroundBatch,
} from './command.ts';

const PillarEditor = lazy(() => import('./PillarEditor.tsx'));

const CLIENT_LABELS: Record<ClientType, string> = {
  local: 'Local (salt)',
  runner: 'Runner (salt-run)',
  ssh: 'SSH (salt-ssh)',
  wheel: 'Wheel (salt-key)',
};

interface FormState {
  client: ClientType;
  async: boolean;
  batch: string;
  timeout: string;
  tgt: string;
  tgtType: string;
  fun: string;
  args: string;
  kwargs: string;
  pillar: string;
  pillarVisible: boolean;
}

const readForm = (): FormState => {
  const params = new URLSearchParams(window.location.search);
  const client = params.get('client') as ClientType;
  const tgtType = params.get('tgt_type') ?? '';
  const batch = params.get('batch') ?? '';
  return {
    client: CLIENT_TYPES.includes(client) ? client : 'local',
    async: params.get('async') === 'true',
    batch: BATCH_PATTERN.test(batch) ? batch : '',
    timeout: params.get('timeout') ?? '',
    tgt: params.get('tgt') ?? '',
    tgtType: TARGET_TYPES.includes(tgtType) ? tgtType : 'glob',
    fun: params.get('fun') ?? '',
    args: params.get('args') ?? '',
    kwargs: params.get('kwargs') ?? '',
    pillar: params.get('pillar') ?? '',
    pillarVisible: params.has('pillar'),
  };
};

const writeForm = (form: FormState) => {
  const params = new URLSearchParams(window.location.search);
  const values: Record<string, string> = {
    client: form.client === 'local' ? '' : form.client,
    async: form.async ? 'true' : '',
    batch: form.batch,
    timeout: form.timeout,
    tgt: form.tgt,
    tgt_type: form.tgtType === 'glob' ? '' : form.tgtType,
    fun: form.fun,
    args: form.args,
    kwargs: form.kwargs,
    pillar: form.pillarVisible ? form.pillar : '',
  };
  Object.entries(values).forEach(([key, value]) => {
    if (value) params.set(key, value);
    else params.delete(key);
  });
  const search = params.toString();
  window.history.replaceState(
    window.history.state,
    '',
    `${window.location.pathname}${search ? `?${search}` : ''}`
  );
};

const previewPillar = (value: string): { text: string; error: boolean } => {
  try {
    return { text: JSON.stringify(parsePillar(value) ?? {}), error: false };
  } catch (error) {
    return { text: error instanceof Error ? error.message : 'Invalid pillar.', error: true };
  }
};

const FormattedView: React.FC<{ onRun: (command: RunCommand) => void }> = ({ onRun }) => {
  const [form, setForm] = useState(readForm);
  const [scheduled, setScheduled] = useState(false);
  const [schedule, setSchedule] = useState<Schedule>({
    name: '',
    type: 'once',
    once: '',
    cron: '0 * * * *',
  });
  const [error, setError] = useState<string | null>(null);

  // Browsers limit how often the history may be rewritten, so wait for a pause in typing.
  useEffect(() => {
    const timer = window.setTimeout(() => writeForm(form), 400);
    return () => window.clearTimeout(timer);
  }, [form]);

  const update = (change: Partial<FormState>) => {
    setError(null);
    setForm((current) => ({ ...current, ...change }));
  };

  const targeted = hasTarget(form.client);
  const scheduling = scheduled && form.client === 'local';
  const pillar = form.pillarVisible && targeted ? previewPillar(form.pillar) : null;
  const scheduleReady =
    schedule.name.trim() !== '' &&
    (schedule.type === 'once' ? schedule.once !== '' : schedule.cron.trim() !== '');
  const ready =
    form.fun.trim() !== '' &&
    (!targeted || form.tgt.trim() !== '') &&
    (!scheduling || scheduleReady);

  const submit = (test: boolean) => {
    try {
      const kwargs = parseFormKwargs(form.kwargs);
      if (pillar && form.pillar.trim()) kwargs.pillar = parsePillar(form.pillar);

      let command: RunCommand = {
        client: form.client,
        async: form.async && supportsAsync(form.client),
        batch: supportsBatch(form.client) ? form.batch : '',
        timeout: targeted ? form.timeout : '',
        tgt: targeted ? form.tgt.trim() : '',
        tgtType: form.tgtType,
        fun: form.fun.trim(),
        args: parseFormArgs(form.args),
        kwargs,
      };
      if (scheduling) command = scheduleCommand(command, schedule);
      if (test) command.kwargs.test = true;
      setError(null);
      onRun(command);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'The command is not valid.');
    }
  };

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 3 }}>
      <Grid container spacing={2} sx={{ alignItems: 'center' }}>
        <Grid size={{ xs: 12, sm: 6, md: 3 }}>
          <TextField
            select
            fullWidth
            label="Client Type"
            value={form.client}
            onChange={(event) => update({ client: event.target.value as ClientType })}
          >
            {CLIENT_TYPES.map((client) => (
              <MenuItem key={client} value={client}>
                {CLIENT_LABELS[client]}
              </MenuItem>
            ))}
          </TextField>
        </Grid>
        {supportsAsync(form.client) && !scheduling && (
          <Grid size={{ xs: 12, sm: 6, md: 2 }}>
            <Tooltip describeChild title="Run the command without waiting for a reply.">
              <FormControlLabel
                control={
                  <Checkbox
                    checked={form.async}
                    onChange={(event) => update({ async: event.target.checked })}
                  />
                }
                label="Async"
              />
            </Tooltip>
          </Grid>
        )}
        {supportsBatch(form.client) && !scheduling && (
          <Grid size={{ xs: 6, sm: 6, md: 3 }}>
            <Tooltip describeChild title="Number or percentage of minions to run on at a time.">
              <TextField
                fullWidth
                label="Batch"
                placeholder="10 or 25%"
                value={form.batch}
                onChange={(event) => {
                  const { value } = event.target;
                  if (value === '' || BATCH_PATTERN.test(value)) update({ batch: value });
                }}
              />
            </Tooltip>
          </Grid>
        )}
        {targeted && !scheduling && (
          <Grid size={{ xs: 6, sm: 6, md: 3 }}>
            <Tooltip describeChild title="Timeout for the command, in seconds.">
              <TextField
                fullWidth
                label="Timeout"
                helperText={
                  form.batch && supportsBatch(form.client)
                    ? `Defaults to ${BATCH_TIMEOUT} seconds for a batch.`
                    : undefined
                }
                value={form.timeout}
                onChange={(event) => {
                  const { value } = event.target;
                  if (/^\d*$/.test(value)) update({ timeout: value });
                }}
              />
            </Tooltip>
          </Grid>
        )}
        {isBackgroundBatch(form) && !scheduling && (
          <Grid size={12}>
            <Alert severity="info">
              This runs as a background batch. Keep this page open to see the results: salt-api
              returns them only when the whole batch has finished.
            </Alert>
          </Grid>
        )}
      </Grid>

      <Grid container spacing={2} sx={{ alignItems: 'flex-start' }}>
        {targeted && (
          <>
            <Grid size={{ xs: 12, sm: 4, md: 2 }}>
              <TextField
                select
                fullWidth
                label="Target Type"
                value={form.tgtType}
                onChange={(event) => update({ tgtType: event.target.value })}
              >
                {TARGET_TYPES.map((type) => (
                  <MenuItem key={type} value={type}>
                    {type}
                  </MenuItem>
                ))}
              </TextField>
            </Grid>
            <Grid size={{ xs: 12, sm: 8, md: 4 }}>
              <TextField
                fullWidth
                label="Target"
                placeholder={form.tgtType === 'list' ? 'minion1,minion2' : undefined}
                value={form.tgt}
                onChange={(event) => update({ tgt: event.target.value })}
              />
            </Grid>
          </>
        )}
        <Grid size={{ xs: 12, md: 6 }}>
          <FunctionField
            client={form.client}
            tgt={form.tgt}
            tgtType={form.tgtType}
            value={form.fun}
            onChange={(fun) => update({ fun })}
          />
        </Grid>
        <Grid size={{ xs: 12, md: 6 }}>
          <TextField
            fullWidth
            label="Arguments"
            helperText="Separate with commas."
            value={form.args}
            onChange={(event) => update({ args: event.target.value })}
          />
        </Grid>
        <Grid size={{ xs: 12, md: 6 }}>
          <TextField
            fullWidth
            label="Keyword Arguments"
            helperText="key=value, separated by commas."
            value={form.kwargs}
            onChange={(event) => update({ kwargs: event.target.value })}
          />
        </Grid>
      </Grid>

      {targeted && (
        <Grid container spacing={2}>
          {form.client === 'local' && (
            <Grid size={{ xs: 12, md: 4 }}>
              <FormControlLabel
                control={
                  <Switch
                    checked={scheduled}
                    onChange={(event) => setScheduled(event.target.checked)}
                  />
                }
                label="Schedule"
              />
              {scheduled && <ScheduleFields value={schedule} onChange={setSchedule} />}
            </Grid>
          )}
          <Grid size={{ xs: 12, md: 8 }}>
            <Tooltip
              describeChild
              title="YAML or JSON pillar data that overrides the targets' pillar."
            >
              <FormControlLabel
                control={
                  <Switch
                    checked={form.pillarVisible}
                    onChange={(event) => update({ pillarVisible: event.target.checked })}
                  />
                }
                label="Pillar"
              />
            </Tooltip>
            {pillar && (
              <>
                <Suspense fallback={<div>Loading editor…</div>}>
                  <PillarEditor
                    value={form.pillar}
                    onChange={(value) => update({ pillar: value })}
                  />
                </Suspense>
                <Typography
                  variant="caption"
                  color={pillar.error ? 'error' : 'textSecondary'}
                  sx={{ wordBreak: 'break-word' }}
                >
                  {pillar.text}
                </Typography>
              </>
            )}
          </Grid>
        </Grid>
      )}

      {error && <Alert severity="error">{error}</Alert>}

      <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: 1 }}>
        <Button
          variant="contained"
          color="warning"
          disabled={!ready || pillar?.error}
          onClick={() => submit(true)}
        >
          Test
        </Button>
        <Button
          variant="contained"
          disabled={!ready || pillar?.error}
          onClick={() => submit(false)}
        >
          {scheduling ? 'Schedule' : 'Run'}
        </Button>
      </Box>
    </Box>
  );
};

export default FormattedView;
