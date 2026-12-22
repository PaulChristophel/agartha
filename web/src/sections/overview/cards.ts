import type { Run } from 'src/hooks/runs/useRuns.ts';

export const DAY = 24 * 60 * 60_000;

/** Where a run is shown. */
export const runPage = (run: Run) =>
  run.steps ? `/rollout/${run.id}` : run.jid ? `/job/${run.jid}` : undefined;

/** Seven days, the longest and the default time that a step waits for its approval. */
const LONGEST_WAIT = 10_080;

/** What waits for an approval in a rollout, and when it fails if nobody gives it. */
export function waitingSteps(run: Run) {
  return (run.steps ?? []).flatMap((step, index) =>
    step.state === 'approval' && step.asked_at
      ? [
          {
            step: index + 1,
            name: step.name,
            failsAt: new Date(
              new Date(step.asked_at).getTime() + (step.approval_timeout || LONGEST_WAIT) * 60_000
            ),
          },
        ]
      : []
  );
}
