import React, { useState } from 'react';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import Paper from '@mui/material/Paper';
import Stack from '@mui/material/Stack';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import MenuItem from '@mui/material/MenuItem';
import Checkbox from '@mui/material/Checkbox';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import DialogTitle from '@mui/material/DialogTitle';
import ToggleButton from '@mui/material/ToggleButton';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import FormControlLabel from '@mui/material/FormControlLabel';
import ToggleButtonGroup from '@mui/material/ToggleButtonGroup';

import { reachesAll, type Sharing } from 'src/hooks/teams/useTeams.ts';
import { notifyValid, type Notifications } from 'src/hooks/schedules/useSchedules.ts';
import { useSaveJob, useSavedJobs, type SavedJob } from 'src/hooks/savedJobs/useSavedJobs.ts';
import {
  INVENTORY,
  useInventories,
  withInventoryName,
} from 'src/hooks/inventories/useInventories.ts';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { hasTarget } from '../run/command.ts';
import RolloutGraph from './RolloutGraph.tsx';
import ConditionFields from './ConditionFields.tsx';
import SurveyEditor from '../survey/SurveyEditor.tsx';
import SurveyFields from '../survey/SurveyFields.tsx';
import SharingFields from '../teams/SharingFields.tsx';
import OverlapField from '../savedJobs/OverlapField.tsx';
import NotifyFields from '../schedules/NotifyFields.tsx';
import TargetFields from '../inventories/TargetFields.tsx';
import { command as newCommand } from '../playbooks/salt.ts';
import {
  answered,
  newQuestion,
  missingAnswer,
  initialAnswers,
  type SurveyQuestion,
} from '../survey/survey.ts';
import {
  moved,
  newStep,
  canMoveUp,
  waitValid,
  connected,
  draftSteps,
  limitValid,
  savedAfter,
  savedSteps,
  addedAfter,
  startsFirst,
  withoutStep,
  type StepDraft,
  changedCondition,
  approvalTimeoutValid,
} from './steps.ts';

const MAX_STEPS = 20;

interface StepFieldsProps {
  step: StepDraft;
  index: number;
  steps: StepDraft[];
  jobs: SavedJob[];
  /** The variables that the rollout itself asks for. */
  asked: Set<string>;
  onChange: (change: Partial<StepDraft>) => void;
  onMove: (to: number) => void;
  onRemove: () => void;
  /** Whether the steps show as a graph, where their order follows from their conditions. */
  inGraph?: boolean;
}

const openQuestions = (job: SavedJob | undefined, asked: Set<string>) =>
  (job?.survey ?? []).filter(({ variable }) => !asked.has(variable));

const StepFields: React.FC<StepFieldsProps> = ({
  step,
  index,
  steps,
  jobs,
  asked,
  onChange,
  onMove,
  onRemove,
  inGraph = false,
}) => {
  const job = jobs.find(({ id }) => id === step.job_id);
  const questions = openQuestions(job, asked);
  const first = startsFirst(step, index);
  const ownTarget = job?.playbook ?? (job && hasTarget(job.command.client) ? job.command : null);
  const { data: inventories = [] } = useInventories();
  const own = ownTarget && withInventoryName(ownTarget, inventories);
  return (
    <Paper variant="outlined" role="group" aria-label={`Step ${index + 1}`} sx={{ p: 2 }}>
      <Stack spacing={2}>
        <Stack direction="row" sx={{ justifyContent: 'space-between', alignItems: 'center' }}>
          <Typography variant="subtitle2">Step {index + 1}</Typography>
          <Box>
            {!inGraph && (
              <>
                <Button
                  size="small"
                  disabled={!canMoveUp(steps, index)}
                  onClick={() => onMove(index - 1)}
                >
                  Up
                </Button>
                <Button
                  size="small"
                  disabled={index === steps.length - 1 || !canMoveUp(steps, index + 1)}
                  onClick={() => onMove(index + 1)}
                >
                  Down
                </Button>
              </>
            )}
            <Button size="small" color="error" disabled={steps.length === 1} onClick={onRemove}>
              Remove
            </Button>
          </Box>
        </Stack>
        <TextField
          select
          required
          label="Saved job"
          value={job ? job.id : ''}
          error={step.job_id !== 0 && !job}
          helperText={
            step.job_id !== 0 && !job
              ? 'The job was deleted or isn’t shared any more.'
              : job?.description || undefined
          }
          onChange={(event) =>
            onChange({ job_id: Number(event.target.value), answers: {}, tgt: '', tgtType: 'glob' })
          }
        >
          {jobs.map(({ id, name }) => (
            <MenuItem key={id} value={id}>
              {name}
            </MenuItem>
          ))}
        </TextField>
        {index > 0 && (
          <ConditionFields
            step={step}
            earlier={steps.slice(0, index).map(({ key, job_id }) => ({
              key,
              name: jobs.find(({ id }) => id === job_id)?.name ?? 'No job yet',
            }))}
            onChange={onChange}
          />
        )}
        {ownTarget && (
          <TargetFields
            tgt={step.tgt}
            tgtType={step.tgtType}
            label="Other target (optional)"
            typeLabel="Target type"
            devices={job?.playbook?.place === 'runner'}
            placeholder={own?.tgt}
            helperText={
              step.tgt
                ? undefined
                : `Runs on ${own?.tgtType === 'glob' ? '' : `${own?.tgtType} `}${own?.tgt}, as in the job.`
            }
            onChange={onChange}
          />
        )}
        {questions.length > 0 && (
          <SurveyFields
            questions={questions}
            answers={{ ...initialAnswers(questions), ...step.answers }}
            onChange={(answers) => onChange({ answers })}
          />
        )}
        {questions.length > 0 && job?.playbook && !first && (
          <Typography variant="body2" sx={{ color: 'text.secondary' }}>
            If a playbook of an earlier step sets one of these variables with set_stats, that value
            is used instead.
          </Typography>
        )}
        <Stack direction={{ xs: 'column', sm: 'row' }} spacing={2}>
          {!first && (
            <TextField
              fullWidth
              required
              type="number"
              label={
                step.after ? 'Minutes to wait after that' : `Minutes to wait after step ${index}`
              }
              value={step.wait}
              error={!waitValid(step)}
              onChange={(event) => onChange({ wait: event.target.value })}
              slotProps={{ htmlInput: { min: 0, max: 10_080 } }}
            />
          )}
          <TextField
            fullWidth
            required
            type="number"
            label="Time limit in minutes"
            value={step.time_limit}
            error={!limitValid(step)}
            onChange={(event) => onChange({ time_limit: event.target.value })}
            slotProps={{ htmlInput: { min: 1, max: 10_080 } }}
          />
        </Stack>
        {!first && (
          <FormControlLabel
            control={
              <Checkbox
                checked={step.approval ?? false}
                onChange={(event) => onChange({ approval: event.target.checked })}
              />
            }
            label="Wait until someone approves this step"
          />
        )}
        {!first && step.approval && (
          <>
            <FormControlLabel
              control={
                <Checkbox
                  checked={step.approval_by_other ?? false}
                  onChange={(event) => onChange({ approval_by_other: event.target.checked })}
                />
              }
              label="Someone other than whoever started the rollout must approve it"
            />
            <TextField
              type="number"
              label="Minutes to wait for the approval"
              placeholder="7 days"
              value={step.approval_timeout}
              error={!approvalTimeoutValid(step)}
              onChange={(event) => onChange({ approval_timeout: event.target.value })}
              slotProps={{ htmlInput: { min: 1, max: 10_080 }, inputLabel: { shrink: true } }}
            />
            <Typography variant="body2" sx={{ color: 'text.secondary' }}>
              {step.approval_by_other
                ? 'The owner of this rollout, teams that may edit it and superusers can approve the step, but not whoever started the rollout. For schedules and webhooks, that is the owner of the schedule. Whoever may edit this rollout can turn this off for later runs.'
                : 'Whoever started the rollout can approve it, and so can its owner, teams that may edit it, and superusers.'}{' '}
              If nobody does in time, at most 7 days, the step counts as failed: steps that follow
              its failure start, and the others don’t.
            </Typography>
          </>
        )}
      </Stack>
    </Paper>
  );
};

interface RolloutDialogProps {
  /** An existing rollout to change. */
  job?: SavedJob;
  /** Whether to save it as a new one. */
  copy?: boolean;
  onClose: () => void;
}

/** Creates or changes a rollout: saved jobs that run one after another. */
const RolloutDialog: React.FC<RolloutDialogProps> = ({ job, copy = false, onClose }) => {
  const { data: saved = [] } = useSavedJobs();
  const jobs = saved.filter(({ steps }) => !steps?.length);
  const [name, setName] = useState(job ? `${job.name}${copy ? ' copy' : ''}` : '');
  const [description, setDescription] = useState(job?.description ?? '');
  const [steps, setSteps] = useState<StepDraft[]>(() =>
    job?.steps?.length ? draftSteps(job.steps) : [newStep(0), newStep(1)]
  );
  const [sharing, setSharing] = useState<Sharing>({
    shared: (!copy && job?.shared) ?? false,
    teams: (!copy && job?.teams) || [],
  });
  const [overlap, setOverlap] = useState(job?.overlap ?? 'allow');
  const [notifications, setNotifications] = useState<Notifications>({
    notify: job?.notify ?? 'never',
    channels: job?.channels ?? [],
  });
  const [questions, setQuestions] = useState<SurveyQuestion[]>(job?.survey ?? []);
  const [surveyOpen, setSurveyOpen] = useState(questions.length > 0);
  const [view, setView] = useState<'graph' | 'list'>('graph');
  const [selectedKey, setSelectedKey] = useState<number | null>(null);
  const save = useSaveJob();

  const asked = new Set(questions.map(({ variable }) => variable));
  const jobOf = (step: StepDraft) => jobs.find(({ id }) => id === step.job_id);
  const complete = (step: StepDraft) => {
    const open = openQuestions(jobOf(step), asked);
    return (
      jobOf(step) !== undefined &&
      (step.tgtType !== INVENTORY || step.tgt !== '') &&
      waitValid(step) &&
      limitValid(step) &&
      approvalTimeoutValid(step) &&
      missingAnswer(open, { ...initialAnswers(open), ...step.answers }) === null
    );
  };
  const hidden = steps.some((step) => !reachesAll(jobOf(step), sharing));
  // Whoever is in a team isn't known here, so a team counts as someone else.
  const onlySuperusers =
    savedSteps(steps).some((step) => step.approval_by_other) &&
    !sharing.teams.some(({ role }) => role === 'edit');
  const nextKey = () => Math.max(...steps.map(({ key }) => key)) + 1;
  const selected = Math.max(
    0,
    steps.findIndex(({ key }) => key === selectedKey)
  );
  const changeStep = (step: StepDraft) => (change: Partial<StepDraft>) =>
    setSteps((current) =>
      current.map((item) => (item.key === step.key ? { ...item, ...change } : item))
    );
  const stepFields = (step: StepDraft, index: number) => (
    <StepFields
      key={step.key}
      step={step}
      index={index}
      steps={steps}
      jobs={jobs}
      asked={asked}
      inGraph={view === 'graph'}
      onChange={changeStep(step)}
      onMove={(to) => setSteps((current) => moved(current, index, to))}
      onRemove={() => {
        setSteps((current) => withoutStep(current, step.key));
        setSelectedKey(null);
      }}
    />
  );
  const graphSteps = steps.map((step, index) => ({
    name: jobOf(step)?.name ?? 'Choose a job',
    after: savedAfter(step, index, steps),
    incomplete: !complete(step),
  }));

  const submit = (event: React.SyntheticEvent) => {
    event.preventDefault();
    save.mutate(
      {
        id: copy ? undefined : job?.id,
        input: {
          name,
          description,
          command: newCommand({}),
          playbook: null,
          steps: savedSteps(
            steps.map((step) => {
              const open = openQuestions(jobOf(step), asked).map(({ variable }) => variable);
              const answers = Object.entries(answered(step.answers));
              return {
                ...step,
                answers: Object.fromEntries(answers.filter(([key]) => open.includes(key))),
              };
            })
          ),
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
    <Dialog open fullWidth maxWidth="md" onClose={onClose}>
      <form onSubmit={submit}>
        <DialogTitle>{job && !copy ? 'Edit rollout' : 'New rollout'}</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            <Typography variant="body2" sx={{ color: 'text.secondary' }}>
              Runs saved jobs one after another. A step only starts if the one before succeeded on
              all its minions, unless you choose something else: steps can also run at the same
              time, or only if another one failed. To try a change on a few minions first, use the
              same job twice with different targets.
            </Typography>
            {saved.length > 0 && jobs.length === 0 && (
              <Alert severity="info">Save the jobs for the steps first.</Alert>
            )}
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
            <Stack direction="row" spacing={2} sx={{ alignItems: 'center' }}>
              <Typography variant="subtitle2" sx={{ flexGrow: 1 }}>
                Steps
              </Typography>
              <ToggleButtonGroup
                exclusive
                size="small"
                aria-label="Show the steps"
                value={view}
                onChange={(_event, value: 'graph' | 'list' | null) => value && setView(value)}
              >
                <ToggleButton value="graph">Graph</ToggleButton>
                <ToggleButton value="list">List</ToggleButton>
              </ToggleButtonGroup>
            </Stack>
            {view === 'graph' ? (
              <>
                <Typography variant="body2" sx={{ color: 'text.secondary' }}>
                  Click a step to change it. Click the + of a step to add one after it, or drag it
                  onto another step, which then waits for this one. Click a line to change or remove
                  it.
                </Typography>
                <RolloutGraph
                  steps={graphSteps}
                  editing={{
                    selected,
                    canAdd: steps.length < MAX_STEPS,
                    onSelect: (index) => setSelectedKey(steps[index].key),
                    onAdd: (index, when) => {
                      const key = nextKey();
                      setSteps(addedAfter(steps, steps[index].key, when, key));
                      setSelectedKey(key);
                    },
                    onConnect: (from, to, when) => {
                      const next = connected(steps, steps[from].key, steps[to].key, when);
                      if (typeof next === 'string') return next;
                      setSteps(next);
                      return null;
                    },
                    onCondition: (from, to, when) =>
                      setSteps(changedCondition(steps, steps[from].key, steps[to].key, when)),
                  }}
                />
                {stepFields(steps[selected], selected)}
              </>
            ) : (
              <>
                {steps.map(stepFields)}
                <Button
                  size="small"
                  sx={{ alignSelf: 'flex-start' }}
                  disabled={steps.length >= MAX_STEPS}
                  onClick={() => setSteps((current) => [...current, newStep(nextKey())])}
                >
                  Add step
                </Button>
                <RolloutGraph steps={graphSteps} />
              </>
            )}
            {surveyOpen ? (
              <Box>
                <Typography variant="subtitle2" sx={{ mb: 1 }}>
                  Survey
                </Typography>
                <SurveyEditor
                  questions={questions}
                  help="Each answer goes to all steps whose jobs ask for the same variable. It can also fill in the other target of a step as {{ variable }}."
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
              help="For rollouts that someone starts by hand or with an API token, also when a step waits for an approval. Schedules have their own setting."
            />
            <SharingFields
              value={sharing}
              disabled={!copy && job?.manageable === false}
              onChange={setSharing}
            />
            {(sharing.shared || sharing.teams.length > 0) && (
              <Alert severity="info">
                Whoever it is shared with can see and run it, with their own Salt permissions.
                {hidden && ' To run it, they also need the jobs of all steps.'}
              </Alert>
            )}
            {onlySuperusers && (
              <Alert severity="warning">
                When the owner starts this rollout, only other superusers can approve the steps that
                need someone else. Share it with a team that may edit it to let its members approve
                them.
              </Alert>
            )}
            {!copy && job?.edited_by && (
              <Alert severity="warning">
                {job.edited_by} changed what this rollout runs. Schedules, webhooks and API tokens
                can use it again once the owner has checked and saved it.
              </Alert>
            )}
            {save.error && <Alert severity="error">{errorMessage(save.error)}</Alert>}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={onClose}>Cancel</Button>
          <Button
            type="submit"
            variant="contained"
            disabled={
              !name.trim() ||
              !steps.every(complete) ||
              !notifyValid(notifications) ||
              save.isPending
            }
          >
            Save
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
};

export default RolloutDialog;
