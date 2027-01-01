import { useMutation } from '@tanstack/react-query';
import React, { lazy, Suspense, useState } from 'react';

import Box from '@mui/material/Box';
import Grid from '@mui/material/Grid';
import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Checkbox from '@mui/material/Checkbox';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import Autocomplete from '@mui/material/Autocomplete';
import FormControlLabel from '@mui/material/FormControlLabel';

import type { SavedJob } from 'src/hooks/savedJobs/useSavedJobs.ts';
import { startRun, type PlaybookJob } from 'src/hooks/runs/useRuns.ts';
import type { PlaybookDetail } from 'src/hooks/playbooks/usePlaybooks.ts';
import { useCredentials, useCredentialStatus } from 'src/hooks/credentials/useCredentials.ts';
import {
  INVENTORY,
  listsDevices,
  useInventories,
  withInventoryName,
} from 'src/hooks/inventories/useInventories.ts';

import { isDict } from 'src/utils/saltOutput.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import { useSession } from 'src/api/session.ts';
import { useSaltAccess } from 'src/api/saltAccess.ts';
import { usePreferences } from 'src/api/preferences.ts';

import HelpLink from 'src/components/HelpLink.tsx';
import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import RunOutcome from './RunOutcome.tsx';
import { parsePillar } from '../run/command.ts';
import CapableMinions from './CapableMinions.tsx';
import TargetFields from '../inventories/TargetFields.tsx';
import SaveJobDialog from '../savedJobs/SaveJobDialog.tsx';
import { environmentValid } from '../inventories/environments.ts';
import CredentialPicker from '../credentials/CredentialPicker.tsx';

const PillarEditor = lazy(() => import('../run/PillarEditor.tsx'));

// ansible.playbooks doesn't quote these, so anything else could add options to the command.
const TAGS = /^[\w.,-]*$/;

// The groups become section names in an inventory file, and part of its name.
const GROUP = /^\w[\w.-]*$/;
const MAX_GROUPS_LENGTH = 200;

const MAX_FORKS = 100;
const VERBOSITY = ['Normal', '-v', '-vv', '-vvv', '-vvvv'];

const MINION_HELP =
  'Agartha copies the playbook to each minion, which then runs it on itself. No SSH keys are involved. Minions don’t wait for each other, so a playbook can’t coordinate steps between servers.';
const MASTER_HELP =
  'One Ansible on the Salt master reaches the minions through Salt, so it can coordinate steps between servers. The minions need Python, but neither Ansible nor SSH keys. Every task takes several Salt jobs, so this is slow for many minions.';

const RUNNER_HELP =
  'One Ansible on a runner reaches devices that have no Salt minion, such as Raspberry Pis, over SSH. The devices and their runner come from a device list on the Inventories page. Tasks for localhost run on the runner itself.';
const HELP = { minions: MINION_HELP, master: MASTER_HELP, runner: RUNNER_HELP };
// What Ansible takes as a host pattern, as the server checks it.
const LIMIT = /^[\w.,:*!&[\]-]*$/;

function parseVariables(text: string): { variables: Record<string, unknown>; error: string } {
  try {
    const value = parsePillar(text) ?? {};
    if (isDict(value)) return { variables: value, error: '' };
    return { variables: {}, error: 'Variables must be written as name: value.' };
  } catch (error) {
    return { variables: {}, error: errorMessage(error) };
  }
}

interface RunPlaybookProps {
  playbook: PlaybookDetail;
  disabled: boolean;
  /** A saved run of this playbook that fills in the form. */
  saved?: SavedJob;
}

const RunPlaybook: React.FC<RunPlaybookProps> = ({ playbook, disabled, saved }) => {
  const initial = saved?.playbook;
  const preferences = usePreferences();
  const username = useSession().authUser?.username;
  const masterAllowed = useSaltAccess()?.master_commands ?? false;
  const [place, setPlace] = useState<PlaybookJob['place']>(
    // The master is the default where the user may use it; otherwise this falls back to minions.
    initial?.place ?? 'master'
  );
  const { data: inventories = [] } = useInventories();
  const runnerAllowed = initial?.place === 'runner' || inventories.some(listsDevices);
  const onMaster = masterAllowed && place === 'master';
  const onRunner = runnerAllowed && place === 'runner';
  const central = onMaster || onRunner;
  const [tgt, setTgt] = useState(initial?.tgt ?? preferences.target);
  const [tgtType, setTgtType] = useState(initial?.tgtType ?? preferences.target_type);
  // With one group there is nothing to choose: without it, nothing would run.
  const [groups, setGroups] = useState(
    initial?.groups ?? (playbook.groups.length === 1 ? playbook.groups : [])
  );
  const [groupText, setGroupText] = useState('');
  const [variableText, setVariableText] = useState(() =>
    Object.keys(initial?.variables ?? {}).length > 0
      ? JSON.stringify(initial?.variables, null, 2)
      : ''
  );
  const [tags, setTags] = useState(initial?.tags ?? '');
  const [skipTags, setSkipTags] = useState(initial?.skipTags ?? '');
  const [check, setCheck] = useState(initial?.check ?? true);
  const [diff, setDiff] = useState(initial?.diff ?? false);
  const [limit, setLimit] = useState(initial?.limit ?? '');
  const [forkText, setForkText] = useState(initial?.forks ? String(initial.forks) : '');
  const [verbosity, setVerbosity] = useState(initial?.verbosity ?? 0);
  const [restartSilent, setRestartSilent] = useState(initial?.restart_silent ?? false);
  const [sshFallback, setSSHFallback] = useState(initial?.ssh_fallback ?? false);
  const [environment, setEnvironment] = useState(initial?.environment ?? '');
  const [credentialIds, setCredentialIds] = useState<number[]>(initial?.credentials ?? []);
  const { data: credentialsEnabled = false } = useCredentialStatus();
  const { data: credentials = [] } = useCredentials(false, credentialsEnabled);
  const [saving, setSaving] = useState(false);
  const [confirming, setConfirming] = useState(false);

  const run = useMutation({
    mutationFn: (job: PlaybookJob) => startRun({ name: playbook.name, playbook: job }),
  });

  const { variables, error } = parseVariables(variableText);
  const tagsValid = TAGS.test(tags) && !tags.startsWith('-');
  const skipTagsValid = TAGS.test(skipTags) && !skipTags.startsWith('-');
  const forks = Number(forkText);
  const forksValid = forkText === '' || (/^\d+$/.test(forkText) && forks > 0 && forks <= MAX_FORKS);
  const groupsValid =
    groups.every((name) => GROUP.test(name)) && groups.join('+').length <= MAX_GROUPS_LENGTH;
  // The inventory knows better which minions belong to its groups.
  const ansible =
    !onRunner && tgtType === INVENTORY
      ? inventories.find(({ id }) => String(id) === tgt)?.ansible
      : undefined;
  const inventoryGroups = ansible?.groups?.map(({ name }) => name) ?? [];
  const inventoryVariables = Object.keys(ansible?.variables ?? {});
  const chosenGroups = groups.filter((name) => !inventoryGroups.includes(name));
  const leftOut = playbook.groups.filter(
    (name) => !groups.includes(name) && !inventoryGroups.includes(name)
  );
  const ready =
    !disabled &&
    (onRunner || (groupsValid && !groupText.trim())) &&
    tgt.trim() !== '' &&
    !error &&
    tagsValid &&
    skipTagsValid &&
    (!central || forksValid) &&
    (!onRunner || (LIMIT.test(limit) && environmentValid(environment)));
  const job: PlaybookJob = {
    playbook_id: playbook.id,
    version: playbook.content_version,
    place: (onMaster && 'master') || (onRunner && 'runner') || 'minions',
    tgt: tgt.trim(),
    tgtType,
    groups: onRunner ? [] : chosenGroups,
    variables,
    tags,
    skipTags,
    limit: onRunner ? limit : '',
    check,
    diff,
    forks: central ? forks : 0,
    verbosity: central ? verbosity : 0,
    restart_silent: !onRunner && restartSilent,
    ssh_fallback: onMaster && sshFallback,
    environment: onRunner ? environment : '',
    credentials: credentialIds,
  };
  const start = () => {
    setConfirming(false);
    run.mutate(job);
  };

  return (
    <Stack spacing={2}>
      <Typography variant="h5">Run version {playbook.content_version}</Typography>
      {(masterAllowed || runnerAllowed) && (
        <TextField
          select
          label="Run Ansible"
          value={job.place}
          onChange={(event) => {
            const next = event.target.value as PlaybookJob['place'];
            // Devices are no targets for Salt, nor the other way round.
            if ((next === 'runner') !== onRunner) {
              setTgt('');
              setTgtType(next === 'runner' ? INVENTORY : preferences.target_type);
            }
            setPlace(next);
          }}
          sx={{ maxWidth: 320 }}
        >
          <MenuItem value="minions">On each minion</MenuItem>
          {masterAllowed && <MenuItem value="master">From the Salt master</MenuItem>}
          {runnerAllowed && <MenuItem value="runner">From a runner, on devices</MenuItem>}
        </TextField>
      )}
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        {HELP[job.place]}
      </Typography>
      {onMaster && playbook.owner !== username && (
        <Alert severity="warning">
          {playbook.owner} wrote this playbook. From the Salt master it runs with the master’s
          rights and can reach every minion, even in a check, so read it first.
        </Alert>
      )}
      {playbook.warnings.length > 0 && (
        <Alert severity="warning">
          {playbook.warnings.map((warning) => (
            <div key={warning}>{warning}</div>
          ))}
        </Alert>
      )}
      <Grid container spacing={2}>
        <Grid size={{ xs: 12, md: 6 }}>
          <TargetFields
            tgt={tgt}
            tgtType={tgtType}
            devices={onRunner}
            label={onRunner ? 'Device list' : undefined}
            onChange={(target) => {
              setTgt(target.tgt);
              setTgtType(target.tgtType);
            }}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6, md: 3 }}>
          <TextField
            fullWidth
            label="Only tags"
            value={tags}
            error={!tagsValid}
            helperText="Separate with commas, without spaces."
            onChange={(event) => setTags(event.target.value)}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6, md: 3 }}>
          <TextField
            fullWidth
            label="Skip tags"
            value={skipTags}
            error={!skipTagsValid}
            helperText="Separate with commas, without spaces."
            onChange={(event) => setSkipTags(event.target.value)}
          />
        </Grid>
      </Grid>
      {onRunner && (
        <TextField
          label="Limit"
          value={limit}
          error={!LIMIT.test(limit)}
          helperText="Only these devices or groups, such as displays:!pi-lobby. Empty means all."
          onChange={(event) => setLimit(event.target.value.trim())}
        />
      )}
      {onRunner && (
        <TextField
          label="Ansible environment"
          value={environment}
          error={!environmentValid(environment)}
          placeholder="Default"
          helperText="A version that the runner has in /opt/agartha/ansible, such as 2.16. Empty uses its default."
          onChange={(event) => setEnvironment(event.target.value.trim())}
          slotProps={{ inputLabel: { shrink: true } }}
        />
      )}
      {central && (
        <Stack direction={{ xs: 'column', sm: 'row' }} spacing={2}>
          <TextField
            label="Forks"
            value={forkText}
            placeholder="5"
            error={!forksValid}
            helperText={`How many ${onRunner ? 'devices' : 'minions'} to work on at once, up to ${MAX_FORKS}. Empty uses Ansible’s setting.`}
            onChange={(event) => setForkText(event.target.value.trim())}
            sx={{ flex: 1 }}
            slotProps={{ htmlInput: { inputMode: 'numeric' }, inputLabel: { shrink: true } }}
          />
          <TextField
            select
            label="Verbosity"
            value={verbosity}
            helperText="Adds details below the output. They can show secrets that tasks use."
            onChange={(event) => setVerbosity(Number(event.target.value))}
            sx={{ flex: 1 }}
          >
            {VERBOSITY.map((label, level) => (
              <MenuItem key={label} value={level}>
                {label}
              </MenuItem>
            ))}
          </TextField>
        </Stack>
      )}
      {!central && (
        <CapableMinions key={`${tgtType} ${tgt.trim()}`} tgt={tgt.trim()} tgtType={tgtType} />
      )}
      {(inventoryGroups.length > 0 || inventoryVariables.length > 0) && (
        <Alert severity="info">
          The inventory sets{' '}
          {[
            inventoryGroups.length > 0 && `the groups ${inventoryGroups.join(', ')}`,
            inventoryVariables.length > 0 && `the variables ${inventoryVariables.join(', ')}`,
          ]
            .filter(Boolean)
            .join(' and ')}
          . Variables below win over those of the inventory.
        </Alert>
      )}
      {!onRunner && (
        <Autocomplete
          multiple
          freeSolo
          options={playbook.groups.filter((name) => !inventoryGroups.includes(name))}
          value={chosenGroups}
          inputValue={groupText}
          onInputChange={(_event, value) => setGroupText(value)}
          onChange={(_event, value) => setGroups(value.map((name) => name.trim()).filter(Boolean))}
          renderInput={(params) => (
            <TextField
              {...params}
              label="Groups that the targeted minions belong to"
              error={!groupsValid}
              helperText={
                (groupText.trim() && 'Press Enter to add this group.') ||
                (leftOut.length > 0 &&
                  `Plays that are only for ${leftOut.join(', ')} will be skipped.`) ||
                'Choose from the playbook’s groups, or type a name and press Enter.'
              }
            />
          )}
        />
      )}
      <Box>
        <Typography variant="subtitle2">Variables (YAML or JSON)</Typography>
        <Suspense fallback={<div>Loading editor…</div>}>
          <PillarEditor value={variableText} onChange={setVariableText} />
        </Suspense>
        <Typography variant="caption" color={error ? 'error' : 'textSecondary'}>
          {error ||
            (credentialsEnabled
              ? 'Salt keeps these in its job history, so put passwords in credentials.'
              : 'Salt keeps these in its job history, so leave out passwords.')}
        </Typography>
      </Box>
      {credentialsEnabled && (
        <CredentialPicker
          credentials={credentials}
          value={credentialIds}
          onChange={setCredentialIds}
        />
      )}
      {!onRunner && (
        <Box>
          <Typography variant="subtitle2">
            If minions don’t answer (
            <HelpLink to="getting-started#minions-without-an-answer">what this needs</HelpLink>)
          </Typography>
          <FormControlLabel
            control={
              <Checkbox
                checked={restartSilent}
                onChange={(event) => setRestartSilent(event.target.checked)}
              />
            }
            label="Restart them with salt-ssh first, also for a check"
          />
          {onMaster && (
            <FormControlLabel
              control={
                <Checkbox
                  checked={sshFallback}
                  onChange={(event) => setSSHFallback(event.target.checked)}
                />
              }
              label="Reach them over SSH instead"
            />
          )}
        </Box>
      )}
      <FormControlLabel
        control={<Checkbox checked={check} onChange={(event) => setCheck(event.target.checked)} />}
        label="Check only: show what would change without changing it"
      />
      {!check && (
        <FormControlLabel
          control={<Checkbox checked={diff} onChange={(event) => setDiff(event.target.checked)} />}
          label="Show what changed in files. The job then holds those lines, including any passwords in them."
        />
      )}
      <Stack direction="row" spacing={1} sx={{ justifyContent: 'flex-end' }}>
        <Button disabled={!ready} onClick={() => setSaving(true)}>
          Save as job…
        </Button>
        <Button
          variant="contained"
          color={check ? 'warning' : 'primary'}
          disabled={!ready || run.isPending}
          onClick={() => (check ? start() : setConfirming(true))}
        >
          {check ? 'Check' : 'Run'}
        </Button>
      </Stack>
      {disabled && <Typography variant="body2">Save your changes to run them.</Typography>}

      <RunOutcome isPending={run.isPending} error={run.error} run={run.data} />

      {saving && (
        <SaveJobDialog
          playbook={job}
          job={saved?.editable ? saved : undefined}
          onClose={() => setSaving(false)}
        />
      )}
      {confirming && (
        <ConfirmDialog
          title={`Run ${playbook.name}?`}
          action="Run"
          onClose={() => setConfirming(false)}
          onConfirm={start}
        >
          <Typography>
            This changes the {onRunner ? 'devices of' : `minions that match ${tgtType}`} “
            {withInventoryName(job, inventories).tgt}”{onRunner && limit && `, limited to ${limit}`}
            {!onRunner && chosenGroups.length > 0 && `, as members of ${chosenGroups.join(', ')}`}.
          </Typography>
          {onMaster && (
            <Typography sx={{ mt: 2 }}>
              It runs with the rights of the Salt master, not yours. Tasks for localhost change the
              master itself.
            </Typography>
          )}
        </ConfirmDialog>
      )}
    </Stack>
  );
};

export default RunPlaybook;
