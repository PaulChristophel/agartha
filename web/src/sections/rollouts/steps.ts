import type { StepAfter, RolloutStep } from 'src/hooks/savedJobs/useSavedJobs.ts';

const MAX_MINUTES = 10_080;

/** Minutes as people say them, such as 1 h 30 min. */
export function formatMinutes(minutes: number): string {
  const [hours, rest] = [Math.floor(minutes / 60), minutes % 60];
  return [...(hours ? [`${hours} h`] : []), ...(rest || !hours ? [`${rest} min`] : [])].join(' ');
}

/** A condition as the form holds it. It names the key of a step, because steps can move. */
export interface DraftAfter {
  key: number;
  when: StepAfter['when'];
}

/** A step as the form holds it. Numbers stay text until they are saved. */
export interface StepDraft extends Omit<
  RolloutStep,
  'wait' | 'time_limit' | 'after' | 'approval_timeout'
> {
  key: number;
  after: DraftAfter[] | null;
  wait: string;
  time_limit: string;
  /** Empty for 7 days. */
  approval_timeout: string;
}

export const newStep = (key: number): StepDraft => ({
  key,
  job_id: 0,
  answers: {},
  tgt: '',
  tgtType: 'glob',
  after: null,
  any: false,
  wait: '0',
  time_limit: '60',
  approval_timeout: '',
});

export const draftSteps = (steps: RolloutStep[]): StepDraft[] =>
  steps.map((step, key) => ({
    ...step,
    key,
    answers: step.answers ?? {},
    tgtType: step.tgtType || 'glob',
    // The keys start as the numbers of the steps.
    after: step.after?.map(({ step: earlier, when }) => ({ key: earlier, when })) ?? null,
    any: step.any ?? false,
    wait: String(step.wait),
    time_limit: String(step.time_limit),
    approval_timeout: step.approval_timeout ? String(step.approval_timeout) : '',
  }));

const isMinutes = (text: string, min: number) =>
  /^\d+$/.test(text) && Number(text) >= min && Number(text) <= MAX_MINUTES;

export const waitValid = (step: StepDraft) => isMinutes(step.wait, 0);
export const limitValid = (step: StepDraft) => isMinutes(step.time_limit, 1);
/** Empty means 7 days. */
export const approvalTimeoutValid = (step: StepDraft) =>
  !step.approval || step.approval_timeout === '' || isMinutes(step.approval_timeout, 1);

/** Whether a step starts together with the rollout. */
export const startsFirst = (step: StepDraft, index: number) =>
  index === 0 || step.after?.length === 0;

/** The conditions of a step as they are saved, with the current numbers of the steps. */
export const savedAfter = (step: StepDraft, index: number, drafts: StepDraft[]) =>
  index === 0 || !step.after
    ? null
    : step.after.map(({ key, when }) => ({
        step: drafts.findIndex((other) => other.key === key),
        when,
      }));

/** Whether a step can go up by one: not above a step that it names. */
export const canMoveUp = (drafts: StepDraft[], index: number) =>
  index > 0 && !drafts[index].after?.some(({ key }) => key === drafts[index - 1].key);

/** Removes a step and the conditions that name it. Steps without any left follow the one before. */
export const withoutStep = (drafts: StepDraft[], removed: number): StepDraft[] =>
  drafts
    .filter(({ key }) => key !== removed)
    .map((step) => {
      if (!step.after?.some(({ key }) => key === removed)) return step;
      const after = step.after.filter(({ key }) => key !== removed);
      return { ...step, after: after.length ? after : null };
    });

/**
 * Turns the form into what is saved. A step that starts with the rollout has nothing to wait for,
 * and whoever starts the rollout approves it.
 */
export const savedSteps = (drafts: StepDraft[]): RolloutStep[] =>
  drafts.map((draft, index) => {
    const { key: _key, wait, time_limit, approval_timeout, tgt, ...step } = draft;
    const first = startsFirst(draft, index);
    return {
      ...step,
      tgt: tgt.trim(),
      after: savedAfter(draft, index, drafts),
      any: Boolean(step.any) && index > 0 && (step.after?.length ?? 0) > 1,
      wait: first ? 0 : Number(wait),
      approval: !first && Boolean(step.approval),
      approval_timeout:
        !first && step.approval && approval_timeout !== '' ? Number(approval_timeout) : 0,
      time_limit: Number(time_limit),
    };
  });

/** How long the whole rollout may take, in minutes. */
export const totalMinutes = (steps: Pick<RolloutStep, 'wait' | 'time_limit'>[]) =>
  steps.reduce((sum, { wait, time_limit }) => sum + wait + time_limit, 0);

/** Moves an item up or down. */
export function moved<T>(items: T[], from: number, to: number): T[] {
  const next = [...items];
  next.splice(to, 0, ...next.splice(from, 1));
  return next;
}
