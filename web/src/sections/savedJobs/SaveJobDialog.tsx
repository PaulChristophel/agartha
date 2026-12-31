import React, { useState } from 'react';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import MenuItem from '@mui/material/MenuItem';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import DialogTitle from '@mui/material/DialogTitle';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';

import type { PlaybookJob } from 'src/hooks/runs/useRuns.ts';
import { usePlaybooks } from 'src/hooks/playbooks/usePlaybooks.ts';
import { reachesAll, type Sharing } from 'src/hooks/teams/useTeams.ts';
import { useSaveJob, type SavedJob } from 'src/hooks/savedJobs/useSavedJobs.ts';
import { notifyValid, type Notifications } from 'src/hooks/schedules/useSchedules.ts';
import {
  INVENTORY,
  findInventory,
  useInventories,
  withInventoryName,
} from 'src/hooks/inventories/useInventories.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { useSession } from 'src/api/session.ts';

import OverlapField from './OverlapField.tsx';
import type { RunCommand } from '../run/command.ts';
import SurveyEditor from '../survey/SurveyEditor.tsx';
import SharingFields from '../teams/SharingFields.tsx';
import NotifyFields from '../schedules/NotifyFields.tsx';
import { command as newCommand } from '../playbooks/salt.ts';
import { parseCommandLine, formatCommandLine } from '../run/cli.ts';
import { newQuestion, type SurveyQuestion } from '../survey/survey.ts';

interface SaveJobDialogProps {
  /** The command to save as a new job. */
  command?: RunCommand;
  /** The playbook run to save, as a new job or in the given one. */
  playbook?: PlaybookJob;
  /** An existing job to change instead. */
  job?: SavedJob;
  /** Whether to save the job as a new one. */
  copy?: boolean;
  onClose: () => void;
}

const SaveJobDialog: React.FC<SaveJobDialogProps> = ({ copy = false, job, onClose, ...props }) => {
  const playbook = props.playbook ?? job?.playbook;
  const original = props.command ?? job?.command;
  const { data: inventories = [] } = useInventories();
  const originalLine =
    original && !playbook ? formatCommandLine(withInventoryName(original, inventories)) : '';
  const username = useSession().authUser?.username;
  const { data: playbooks = [] } = usePlaybooks(Boolean(playbook));
  const stored = playbooks.find(({ id }) => id === playbook?.playbook_id);
  // Whoever owns the playbook could otherwise change what a scheduled job does.
  const mayFollow = stored?.owner === username;
  const [name, setName] = useState(job ? `${job.name}${copy ? ' copy' : ''}` : '');
  const [description, setDescription] = useState(job?.description ?? '');
  const [changedLine, setLine] = useState<string | null>(null);
  const line = changedLine ?? originalLine;
  const [sharing, setSharing] = useState<Sharing>({
    shared: (!copy && job?.shared) ?? false,
    teams: (!copy && job?.teams) || [],
  });
  const [overlap, setOverlap] = useState(job?.overlap ?? 'allow');
  const [notifications, setNotifications] = useState<Notifications>({
    notify: job?.notify ?? 'never',
    channels: job?.channels ?? [],
  });
  const [latest, setLatest] = useState(
    job?.playbook ? job.playbook.version === 0 : playbook?.version === 0
  );
  const [lineError, setLineError] = useState('');
  const [questions, setQuestions] = useState<SurveyQuestion[]>(job?.survey ?? []);
  const [surveyOpen, setSurveyOpen] = useState(questions.length > 0);
  const saveJob = useSaveJob();
  const target = playbook ?? original;
  const inventory =
    target?.tgtType === INVENTORY ? findInventory(inventories, target.tgt) : undefined;
  const fixed = playbook?.version || stored?.version || 0;

  const submit = (event: React.SyntheticEvent) => {
    event.preventDefault();
    let parsed = newCommand({});
    if (!playbook) {
      try {
        // Writing the command out and reading it back could change the type of an argument.
        parsed = original && line === originalLine ? original : parseCommandLine(line.trim());
      } catch (error) {
        setLineError(errorMessage(error));
        return;
      }
      if (parsed !== original && parsed.tgtType === INVENTORY) {
        const found = findInventory(inventories, parsed.tgt);
        if (!found) {
          setLineError(`There is no inventory ${parsed.tgt}.`);
          return;
        }
        parsed = { ...parsed, tgt: String(found.id) };
      }
    }
    saveJob.mutate(
      {
        id: copy ? undefined : job?.id,
        input: {
          name,
          description,
          command: parsed,
          playbook: playbook ? { ...playbook, version: latest ? 0 : fixed } : null,
          survey: questions.map((question) => ({
            ...question,
            label: question.label.trim(),
            choices: question.choices?.map((choice) => choice.trim()).filter(Boolean) ?? null,
          })),
          overlap,
          ...notifications,
          ...sharing,
        },
      },
      { onSuccess: onClose }
    );
  };

  return (
    <Dialog open fullWidth maxWidth={surveyOpen ? 'md' : 'sm'} onClose={onClose}>
      <form onSubmit={submit}>
        <DialogTitle>{job && !copy ? 'Edit saved job' : 'Save job'}</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            <TextField
              autoFocus
              required
              label="Name"
              value={name}
              onChange={(event) => setName(event.target.value)}
              slotProps={{ htmlInput: { maxLength: 255 } }}
            />
            <TextField
              multiline
              label="Description"
              value={description}
              onChange={(event) => setDescription(event.target.value)}
            />
            {playbook ? (
              <>
                <TextField
                  select
                  label="Playbook version"
                  value={latest ? 'latest' : 'fixed'}
                  onChange={(event) => setLatest(event.target.value === 'latest')}
                  helperText={
                    latest && stored && !mayFollow
                      ? `${stored.owner} can change what this job does, so it can’t be scheduled.`
                      : undefined
                  }
                >
                  <MenuItem value="fixed" disabled={!fixed}>
                    Always version {fixed || '…'}
                  </MenuItem>
                  <MenuItem value="latest">The latest version at the time of the run</MenuItem>
                </TextField>
                {!props.playbook && (
                  <Typography variant="body2" sx={{ color: 'text.secondary' }}>
                    To change the target and the options, open the job from the list.
                  </Typography>
                )}
              </>
            ) : (
              <TextField
                required
                multiline
                label="Command"
                placeholder="salt '*' state.apply"
                value={line}
                error={lineError !== ''}
                helperText={
                  lineError ||
                  'Written as on the command line. Use --inventory with its name for a saved inventory.'
                }
                onChange={(event) => {
                  setLineError('');
                  setLine(event.target.value);
                }}
                slotProps={{ htmlInput: { style: { fontFamily: 'monospace' } } }}
              />
            )}
            {surveyOpen ? (
              <Box>
                <Typography variant="subtitle2" sx={{ mb: 1 }}>
                  Survey
                </Typography>
                <SurveyEditor
                  questions={questions}
                  help={
                    playbook
                      ? 'Each answer becomes a variable of the playbook. It can also fill in the target as {{ variable }}.'
                      : 'Each answer replaces {{ variable }} in the target and the arguments of the command.'
                  }
                  onChange={setQuestions}
                />
              </Box>
            ) : (
              <Button
                size="small"
                sx={{ alignSelf: 'flex-start' }}
                onClick={() => {
                  setSurveyOpen(true);
                  setQuestions([newQuestion()]);
                }}
              >
                Ask for values when it runs…
              </Button>
            )}
            <OverlapField value={overlap} onChange={setOverlap} />
            <NotifyFields
              value={notifications}
              onChange={setNotifications}
              ownEmail="Email address of whoever runs it"
              help="For runs that someone starts by hand or with an API token. Schedules have their own setting."
            />
            <SharingFields
              value={sharing}
              disabled={!copy && job?.manageable === false}
              onChange={setSharing}
            />
            {(sharing.shared || sharing.teams.length > 0) && (
              <Alert severity="info">
                Whoever it is shared with will see the whole job, so leave out passwords.
                {!reachesAll(stored, sharing) && ' To run it, they also need to see the playbook.'}
                {!reachesAll(inventory, sharing) && ' To run it, they also need the inventory.'}
              </Alert>
            )}
            {!copy && job?.edited_by && (
              <Alert severity="warning">
                {job.edited_by} changed what this job runs. Schedules, webhooks and API tokens can
                use it again once the owner has checked and saved it.
              </Alert>
            )}
            {saveJob.error && <Alert severity="error">{errorMessage(saveJob.error)}</Alert>}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={onClose}>Cancel</Button>
          <Button
            type="submit"
            variant="contained"
            disabled={
              !name.trim() ||
              !notifyValid(notifications) ||
              (playbook ? !latest && !fixed : !line.trim()) ||
              saveJob.isPending
            }
          >
            Save
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
};

export default SaveJobDialog;
