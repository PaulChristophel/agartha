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
import LinearProgress from '@mui/material/LinearProgress';
import FormControlLabel from '@mui/material/FormControlLabel';

import type { PlaybookDetail } from 'src/hooks/playbooks/usePlaybooks.ts';

import { isDict } from 'src/utils/saltOutput.ts';
import { errorMessage } from 'src/utils/errorMessage.ts';

import ConfirmDialog from 'src/components/ConfirmDialog.tsx';

import JobDetailsPanel from '../jobs/JobDetailsPanel.tsx';
import { parsePillar, TARGET_TYPES } from '../run/command.ts';
import { runPlaybook, checkMinions, type PlaybookRun } from './runPlaybook.ts';

const PillarEditor = lazy(() => import('../run/PillarEditor.tsx'));

// ansible.playbooks doesn't quote these, so anything else could add options to the command.
const TAGS = /^[\w.,-]*$/;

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
  const [tgt, setTgt] = useState('');
  const [tgtType, setTgtType] = useState('glob');
  const [variableText, setVariableText] = useState('');
  const [tags, setTags] = useState('');
  const [skipTags, setSkipTags] = useState('');
  const [check, setCheck] = useState(true);
  const [confirming, setConfirming] = useState(false);

  const minions = useMutation({
    mutationFn: () => checkMinions(tgt.trim(), tgtType),
  });
  const run = useMutation({
    mutationFn: async (options: PlaybookRun) => ({
      ...(await runPlaybook(playbook, options)),
      submittedAt: Date.now(),
    }),
  });

  const { variables, error } = parseVariables(variableText);
  const tagsValid = TAGS.test(tags) && !tags.startsWith('-');
  const skipTagsValid = TAGS.test(skipTags) && !skipTags.startsWith('-');
  const ready =
    !disabled && tgt.trim() !== '' && !error && tagsValid && skipTagsValid && !run.isPending;
  const start = () => {
    setConfirming(false);
    run.mutate({ tgt: tgt.trim(), tgtType, variables, tags, skipTags, check });
  };

  return (
    <Stack spacing={2}>
      <Typography variant="h5">Run version {playbook.content_version}</Typography>
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        Agartha copies the playbook to each minion, which then runs it on itself. The minions need
        Ansible; no SSH keys are involved.
      </Typography>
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
            onChange={(event) => {
              setTgtType(event.target.value);
              minions.reset();
            }}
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
            onChange={(event) => {
              setTgt(event.target.value);
              minions.reset();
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
        <Button disabled={!tgt.trim() || minions.isPending} onClick={() => minions.mutate()}>
          Find capable minions
        </Button>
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

      {minions.isPending && <LinearProgress aria-label="Asking the minions" />}
      {minions.error && <Alert severity="error">{errorMessage(minions.error)}</Alert>}
      {minions.data && (
        <Alert severity={minions.data.able.length > 0 ? 'info' : 'warning'}>
          <div>Can run playbooks: {minions.data.able.join(', ') || 'none'}</div>
          {minions.data.unable.length > 0 && (
            <div>
              Can’t, or didn’t answer: {minions.data.unable.join(', ')}. They need Ansible and a
              UTF-8 locale.
            </div>
          )}
        </Alert>
      )}

      {run.isPending && <LinearProgress aria-label="Starting the playbook" />}
      {run.error && <Alert severity="error">{errorMessage(run.error)}</Alert>}
      {run.data && run.data.problems.length > 0 && (
        <Alert severity="error">
          The playbook could not be copied to these minions, so it doesn’t run there:
          {run.data.problems.map(({ minion, message }) => (
            <div key={minion}>
              {minion}: {message}
            </div>
          ))}
        </Alert>
      )}
      {run.data?.jid && (
        <JobDetailsPanel key={run.data.jid} jid={run.data.jid} submittedAt={run.data.submittedAt} />
      )}

      {confirming && (
        <ConfirmDialog
          title={`Run ${playbook.name}?`}
          action="Run"
          onClose={() => setConfirming(false)}
          onConfirm={start}
        >
          <Typography>
            This changes the minions that match {tgtType} “{tgt.trim()}”.
          </Typography>
        </ConfirmDialog>
      )}
    </Stack>
  );
};

export default RunPlaybook;
