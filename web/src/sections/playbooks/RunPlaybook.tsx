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
  useInventories,
  withInventoryName,
} from 'src/hooks/inventories/useInventories.ts';

import { isDict } from 'src/utils/saltOutput.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import { useSession } from 'src/api/session.ts';
import { useSaltAccess } from 'src/api/saltAccess.ts';
import { usePreferences } from 'src/api/preferences.ts';

import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import RunOutcome from './RunOutcome.tsx';
import { parsePillar } from '../run/command.ts';
import CapableMinions from './CapableMinions.tsx';
import TargetFields from '../inventories/TargetFields.tsx';
import SaveJobDialog from '../savedJobs/SaveJobDialog.tsx';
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
  'One Ansible on the Salt master reaches the minions through Salt, so it can coordinate steps between servers. The minions need Python, but neither Ansible nor SSH keys. Every task takes several Salt jobs, so this is slow for many minions. The fetch module doesn’t work.';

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
  const [place, setPlace] = useState<PlaybookJob['place']>(initial?.place ?? 'minions');
  const onMaster = masterAllowed && place === 'master';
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
  const [forkText, setForkText] = useState(initial?.forks ? String(initial.forks) : '');
  const [verbosity, setVerbosity] = useState(initial?.verbosity ?? 0);
  const [credentialIds, setCredentialIds] = useState<number[]>(initial?.credentials ?? []);
  const { data: credentialsEnabled = false } = useCredentialStatus();
  const { data: credentials = [] } = useCredentials(false, credentialsEnabled);
  const { data: inventories = [] } = useInventories(tgtType === INVENTORY);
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
  const leftOut = playbook.groups.filter((name) => !groups.includes(name));
  const ready =
    !disabled &&
    groupsValid &&
    !groupText.trim() &&
    tgt.trim() !== '' &&
    !error &&
    tagsValid &&
    skipTagsValid &&
    (!onMaster || forksValid);
  const job: PlaybookJob = {
    playbook_id: playbook.id,
    version: playbook.content_version,
    place: onMaster ? 'master' : 'minions',
    tgt: tgt.trim(),
    tgtType,
    groups,
    variables,
    tags,
    skipTags,
    check,
    diff,
    forks: onMaster ? forks : 0,
    verbosity: onMaster ? verbosity : 0,
    credentials: credentialIds,
  };
  const start = () => {
    setConfirming(false);
    run.mutate(job);
  };

  return (
    <Stack spacing={2}>
      <Typography variant="h5">Run version {playbook.content_version}</Typography>
      {masterAllowed && (
        <TextField
          select
          label="Run Ansible"
          value={place}
          onChange={(event) => setPlace(event.target.value as PlaybookJob['place'])}
          sx={{ maxWidth: 320 }}
        >
          <MenuItem value="minions">On each minion</MenuItem>
          <MenuItem value="master">From the Salt master</MenuItem>
        </TextField>
      )}
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        {onMaster ? MASTER_HELP : MINION_HELP}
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
      {onMaster && (
        <Stack direction={{ xs: 'column', sm: 'row' }} spacing={2}>
          <TextField
            label="Forks"
            value={forkText}
            placeholder="5"
            error={!forksValid}
            helperText={`How many minions to work on at once, up to ${MAX_FORKS}. Empty uses Ansible’s setting.`}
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
      {!onMaster && (
        <CapableMinions key={`${tgtType} ${tgt.trim()}`} tgt={tgt.trim()} tgtType={tgtType} />
      )}
      <Autocomplete
        multiple
        freeSolo
        options={playbook.groups}
        value={groups}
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
            This changes the minions that match {tgtType} “{withInventoryName(job, inventories).tgt}
            ”{groups.length > 0 && `, as members of ${groups.join(', ')}`}.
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
