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
import LinearProgress from '@mui/material/LinearProgress';
import FormControlLabel from '@mui/material/FormControlLabel';

import type { PlaybookDetail } from 'src/hooks/playbooks/usePlaybooks.ts';

import { isDict } from 'src/utils/saltOutput.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import { useSession } from 'src/api/session.ts';
import { useSaltAccess } from 'src/api/saltAccess.ts';
import { usePreferences } from 'src/api/preferences.ts';

import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import CapableMinions from './CapableMinions.tsx';
import { runFromMaster } from './masterPlaybook.ts';
import JobDetailsPanel from '../jobs/JobDetailsPanel.tsx';
import { parsePillar, TARGET_TYPES } from '../run/command.ts';
import { runPlaybook, type PlaybookRun } from './runPlaybook.ts';

const PillarEditor = lazy(() => import('../run/PillarEditor.tsx'));

// ansible.playbooks doesn't quote these, so anything else could add options to the command.
const TAGS = /^[\w.,-]*$/;

// The groups become section names in an inventory file, and part of its name.
const GROUP = /^\w[\w.-]*$/;
const MAX_GROUPS_LENGTH = 200;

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

const RunPlaybook: React.FC<{ playbook: PlaybookDetail; disabled: boolean }> = ({
  playbook,
  disabled,
}) => {
  const preferences = usePreferences();
  const username = useSession().authUser?.username;
  const masterAllowed = useSaltAccess()?.master_commands ?? false;
  const [place, setPlace] = useState('minions');
  const onMaster = masterAllowed && place === 'master';
  const [tgt, setTgt] = useState(preferences.target);
  const [tgtType, setTgtType] = useState(preferences.target_type);
  // With one group there is nothing to choose: without it, nothing would run.
  const [groups, setGroups] = useState(playbook.groups.length === 1 ? playbook.groups : []);
  const [groupText, setGroupText] = useState('');
  const [variableText, setVariableText] = useState('');
  const [tags, setTags] = useState('');
  const [skipTags, setSkipTags] = useState('');
  const [check, setCheck] = useState(true);
  const [confirming, setConfirming] = useState(false);

  const run = useMutation({
    mutationFn: async (options: PlaybookRun) => ({
      ...(await (onMaster ? runFromMaster : runPlaybook)(playbook, options)),
      onMaster,
      submittedAt: Date.now(),
    }),
  });

  const { variables, error } = parseVariables(variableText);
  const tagsValid = TAGS.test(tags) && !tags.startsWith('-');
  const skipTagsValid = TAGS.test(skipTags) && !skipTags.startsWith('-');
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
    !run.isPending;
  const requirementFiles = [...new Set(playbook.requirements.map(({ file }) => file))];
  const start = () => {
    setConfirming(false);
    run.mutate({ tgt: tgt.trim(), tgtType, groups, variables, tags, skipTags, check });
  };

  return (
    <Stack spacing={2}>
      <Typography variant="h5">Run version {playbook.content_version}</Typography>
      {masterAllowed && (
        <TextField
          select
          label="Run Ansible"
          value={place}
          onChange={(event) => setPlace(event.target.value)}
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
        <Grid size={{ xs: 12, sm: 4, md: 2 }}>
          <TextField
            select
            fullWidth
            label="Target Type"
            value={tgtType}
            onChange={(event) => setTgtType(event.target.value)}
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
            placeholder={tgtType === 'list' ? 'minion1,minion2' : undefined}
            value={tgt}
            onChange={(event) => setTgt(event.target.value)}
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
          {error || 'Salt keeps these in its job history, so leave out passwords.'}
        </Typography>
      </Box>
      <FormControlLabel
        control={<Checkbox checked={check} onChange={(event) => setCheck(event.target.checked)} />}
        label="Check only: show what would change without changing it"
      />
      <Stack direction="row" spacing={1} sx={{ justifyContent: 'flex-end' }}>
        <Button
          variant="contained"
          color={check ? 'warning' : 'primary'}
          disabled={!ready}
          onClick={() => (check ? start() : setConfirming(true))}
        >
          {check ? 'Check' : 'Run'}
        </Button>
      </Stack>
      {disabled && <Typography variant="body2">Save your changes to run them.</Typography>}

      {run.isPending && <LinearProgress aria-label="Starting the playbook" />}
      {run.isPending && !onMaster && playbook.requirements.length > 0 && (
        <Typography variant="body2">
          The minions first install what {requirementFiles.join(' and ')} lists, which can take
          minutes. Keep this page open until the playbook starts.
        </Typography>
      )}
      {run.error && <Alert severity="error">{errorMessage(run.error)}</Alert>}
      {run.data && run.data.problems.length > 0 && (
        <Alert severity="error">
          {run.data.onMaster
            ? 'These minions are left out of the playbook:'
            : 'These minions could not be prepared, so the playbook doesn’t run there:'}
          {run.data.problems.map(({ minion, message }) => (
            <div key={minion}>
              {minion}: {message}
            </div>
          ))}
        </Alert>
      )}
      {run.data?.jid && (
        <JobDetailsPanel
          key={run.data.jid}
          jid={run.data.jid}
          submittedAt={run.data.submittedAt}
          onMaster={run.data.onMaster}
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
            This changes the minions that match {tgtType} “{tgt.trim()}”
            {groups.length > 0 && `, as members of ${groups.join(', ')}`}.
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
