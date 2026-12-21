import type { RolloutStep } from 'src/hooks/savedJobs/useSavedJobs.ts';

const MAX_MINUTES = 10_080;

/** Minutes as people say them, such as 1 h 30 min. */
export function formatMinutes(minutes: number): string {
  const [hours, rest] = [Math.floor(minutes / 60), minutes % 60];
  return [...(hours ? [`${hours} h`] : []), ...(rest || !hours ? [`${rest} min`] : [])].join(' ');
}

/** A step as the form holds it. Numbers stay text until they are saved. */
export interface StepDraft extends Omit<RolloutStep, 'wait' | 'time_limit'> {
  key: number;
  wait: string;
  time_limit: string;
}

export const newStep = (key: number): StepDraft => ({
  key,
  job_id: 0,
  answers: {},
  tgt: '',
  tgtType: 'glob',
  wait: '0',
  time_limit: '60',
});

export const draftSteps = (steps: RolloutStep[]): StepDraft[] =>
  steps.map((step, key) => ({
    ...step,
    key,
    answers: step.answers ?? {},
    tgtType: step.tgtType || 'glob',
    wait: String(step.wait),
    time_limit: String(step.time_limit),
  }));

const isMinutes = (text: string, min: number) =>
  /^\d+$/.test(text) && Number(text) >= min && Number(text) <= MAX_MINUTES;

export const waitValid = (step: StepDraft) => isMinutes(step.wait, 0);
export const limitValid = (step: StepDraft) => isMinutes(step.time_limit, 1);

/** Turns the form into what is saved. The first step has nothing to wait for, and whoever starts it approves it. */
export const savedSteps = (drafts: StepDraft[]): RolloutStep[] =>
  drafts.map(({ key: _key, wait, time_limit, tgt, ...step }, index) => ({
    ...step,
    tgt: tgt.trim(),
    wait: index === 0 ? 0 : Number(wait),
    approval: index > 0 && Boolean(step.approval),
    time_limit: Number(time_limit),
  }));

/** How long the whole rollout may take, in minutes. */
export const totalMinutes = (steps: Pick<RolloutStep, 'wait' | 'time_limit'>[]) =>
  steps.reduce((sum, { wait, time_limit }) => sum + wait + time_limit, 0);

/** Moves an item up or down. */
export function moved<T>(items: T[], from: number, to: number): T[] {
  const next = [...items];
  next.splice(to, 0, ...next.splice(from, 1));
  return next;
}
