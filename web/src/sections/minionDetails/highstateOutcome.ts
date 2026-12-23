import { isDict, isStateReturn } from 'src/utils/saltOutput.ts';

export interface Outcome {
  severity: 'success' | 'error' | 'warning';
  text: string;
}

const countStates = (count: number) => (count === 1 ? '1 state' : `${count} states`);

/** Sums up what Salt answered to a highstate. The request succeeds even when states fail. */
export function highstateOutcome(response: unknown, minionID: string): Outcome {
  const answers = isDict(response) && Array.isArray(response.return) ? response.return : [];
  const answer: unknown = isDict(answers[0]) ? answers[0][minionID] : undefined;

  if (answer === undefined || answer === false) {
    return {
      severity: 'warning',
      text: 'The minion didn’t answer in time. The highstate may still be running.',
    };
  }
  if (isStateReturn(answer)) {
    const states = Object.values(answer);
    const failed = states.filter((state) => state.result === false).length;
    return failed > 0
      ? { severity: 'error', text: `Highstate finished, but ${countStates(failed)} failed.` }
      : { severity: 'success', text: `Highstate finished: ${countStates(states.length)} applied.` };
  }
  // Salt answers with text instead of states when it couldn't run them.
  const details = Array.isArray(answer) ? answer.join(' ') : answer;
  return {
    severity: 'error',
    text: `The highstate didn’t run: ${typeof details === 'string' ? details : JSON.stringify(details)}`,
  };
}
