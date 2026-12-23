import { isDict, isStateReturn } from 'src/utils/saltOutput.ts';

import { FILTERS, statesOf, type StateEntry } from '../conformityDetails/states.ts';

export interface Outcome {
  severity: 'success' | 'info' | 'error' | 'warning';
  text: string;
}

export interface Preview extends Outcome {
  /** Empty when the preview gave no states. */
  states: StateEntry[];
}

const countStates = (count: number) => (count === 1 ? '1 state' : `${count} states`);

/** Reads what a minion answered: its states, or why there are none. */
function readAnswer(response: unknown, minionID: string, run: string): StateEntry[] | Outcome {
  const answers = isDict(response) && Array.isArray(response.return) ? response.return : [];
  const answer: unknown = isDict(answers[0]) ? answers[0][minionID] : undefined;

  if (answer === undefined || answer === false) {
    return {
      severity: 'warning',
      text: `The minion didn’t answer in time. The ${run} may still be running.`,
    };
  }
  if (isStateReturn(answer)) return statesOf(answer);
  // Salt answers with text instead of states when it couldn't run them.
  const details = Array.isArray(answer) ? answer.join(' ') : answer;
  return {
    severity: 'error',
    text: `The ${run} didn’t run: ${typeof details === 'string' ? details : JSON.stringify(details)}`,
  };
}

/** Sums up what Salt answered to a highstate. The request succeeds even when states fail. */
export function highstateOutcome(response: unknown, minionID: string): Outcome {
  const states = readAnswer(response, minionID, 'highstate');
  if (!Array.isArray(states)) return states;
  const failed = states.filter(({ state }) => FILTERS.failed.matches(state)).length;
  return failed > 0
    ? { severity: 'error', text: `Highstate finished, but ${countStates(failed)} failed.` }
    : { severity: 'success', text: `Highstate finished: ${countStates(states.length)} applied.` };
}

/** Sums up what Salt answered to a highstate with test=True. */
export function previewOutcome(response: unknown, minionID: string): Preview {
  const states = readAnswer(response, minionID, 'preview');
  if (!Array.isArray(states)) return { ...states, states: [] };
  const failed = states.filter(({ state }) => FILTERS.failed.matches(state)).length;
  const pending = states.filter(({ state }) => FILTERS.pending.matches(state)).length;
  const changes = pending > 0 ? `${countStates(pending)} would change` : 'Nothing would change';
  const text =
    failed > 0
      ? `${changes}, but ${countStates(failed)} failed in the preview.`
      : `${changes}. The preview itself changed nothing.`;
  return { severity: failed > 0 ? 'error' : pending > 0 ? 'info' : 'success', text, states };
}
