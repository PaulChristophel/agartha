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

import { useInventories, withInventoryName } from 'src/hooks/inventories/useInventories.ts';

import { usePreferences } from 'src/api/preferences.ts';

import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import { isTargetLost } from './longTarget.ts';
import FunctionField from './FunctionField.tsx';
import ScheduleFields from './ScheduleFields.tsx';
import TargetFields from '../inventories/TargetFields.tsx';
import { formPath, readForm, writeForm, type FormState } from './form.ts';
import { shorten, findReach, type Reach, describeReach, reachToConfirm } from './reach.ts';
import {
  hasTarget,
  parsePillar,
  isTestValue,
  supportsTest,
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

const previewPillar = (value: string): { text: string; error: boolean } => {
  try {
    return { text: JSON.stringify(parsePillar(value) ?? {}), error: false };
  } catch (error) {
    return { text: error instanceof Error ? error.message : 'Invalid pillar.', error: true };
  }
};

interface Confirmation {
  verb: string;
  fun: string;
  target: string;
  /** Missing for orchestrations, which run on the master. */
  reach?: Reach;
  /** Whether it applies states. */
  changes: boolean;
  run: () => void;
}

const FormattedView: React.FC<{
  /** The path fills in the form with the command again. It is left out if it can't, as for schedules. */
  onRun: (command: RunCommand, path?: string) => void;
  onSave: (command: RunCommand) => void;
}> = ({ onRun, onSave }) => {
  const preferences = usePreferences();
  const [form, setForm] = useState(() => readForm(preferences));
  const [targetLost] = useState(isTargetLost);
  const [scheduled, setScheduled] = useState(false);
  const [schedule, setSchedule] = useState<Schedule>({
    name: '',
    type: 'once',
    once: '',
    cron: '0 * * * *',
  });
  const [error, setError] = useState<string | null>(null);
  // Holds the command itself, so that exactly what was asked about runs.
  const [confirming, setConfirming] = useState<Confirmation | null>(null);
  const [counting, setCounting] = useState(false);
  const { data: inventories = [] } = useInventories();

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

  const testable = supportsTest(form);
  // Someone may still write test=… themselves, which then counts.
  const written = /(?:^|,)\s*test\s*=([^,]*)/.exec(form.kwargs);
  const testing = testable && (written ? isTestValue(written[1]) : form.test);

  const readCommand = (): RunCommand => {
    const kwargs = parseFormKwargs(form.kwargs);
    if (pillar && form.pillar.trim()) kwargs.pillar = parsePillar(form.pillar);
    if (testing) kwargs.test = true;
    else if (testable && written) kwargs.test = false;
    return {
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
  };

  const verb = scheduling ? 'Schedule' : 'Run';

  const attempt = async (action: () => void | Promise<void>) => {
    setError(null);
    try {
      await action();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'The command is not valid.');
    }
  };

  const submit = () =>
    attempt(async () => {
      const command = readCommand();
      const sent = scheduling ? scheduleCommand(command, schedule) : command;
      const path = scheduling ? undefined : formPath(form);
      const start = () => {
        setConfirming(null);
        onRun(sent, path);
      };
      const changes = testable && !testing;
      setCounting(true);
      try {
        const reach =
          changes && targeted ? await findReach(command) : await reachToConfirm(command);
        if (!changes && !reach) {
          start();
          return;
        }
        setConfirming({
          verb,
          fun: command.fun,
          target: `${form.tgtType} “${shorten(withInventoryName(form, inventories).tgt.trim())}”`,
          reach: reach ?? undefined,
          changes,
          run: start,
        });
      } finally {
        setCounting(false);
      }
    });

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 3 }}>
      {targetLost && !form.tgt && (
        <Alert severity="warning">
          The list of minions was too long for this address, and only the browser tab where it was
          chosen knows it. Choose the minions again.
        </Alert>
      )}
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
          <Grid size={{ xs: 12, md: 6 }}>
            <TargetFields tgt={form.tgt} tgtType={form.tgtType} onChange={update} />
          </Grid>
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

      {testable && (
        <Tooltip
          describeChild
          title={
            written ? 'The keyword arguments set this. Remove test= there to change it here.' : ''
          }
        >
          <FormControlLabel
            sx={{ alignSelf: 'flex-start' }}
            disabled={written !== null}
            control={
              <Checkbox
                checked={testing}
                onChange={(event) => update({ test: event.target.checked })}
              />
            }
            label="Test only: show what would change without changing it"
          />
        </Tooltip>
      )}

      {error && <Alert severity="error">{error}</Alert>}

      <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: 1 }}>
        {!scheduling && (
          <Button
            disabled={!ready || pillar?.error}
            onClick={() => void attempt(() => onSave(readCommand()))}
          >
            {testing ? 'Save test as job' : 'Save job'}
          </Button>
        )}
        <Button
          variant="contained"
          color={testing ? 'warning' : 'primary'}
          disabled={!ready || pillar?.error || counting}
          onClick={() => void submit()}
        >
          {testing ? (scheduling ? 'Schedule test' : 'Test') : verb}
        </Button>
      </Box>

      {confirming && (
        <ConfirmDialog
          title={`${confirming.verb} ${confirming.fun}?`}
          action={confirming.verb}
          onClose={() => setConfirming(null)}
          onConfirm={confirming.run}
        >
          <Typography sx={{ overflowWrap: 'anywhere' }}>
            {confirming.reach
              ? `This ${confirming.changes ? 'changes' : 'runs on'} ${describeReach(confirming.reach)}, matching ${confirming.target}.`
              : 'This runs on the Salt master and changes the minions that the orchestration names.'}
          </Typography>
        </ConfirmDialog>
      )}
    </Box>
  );
};

export default FormattedView;
