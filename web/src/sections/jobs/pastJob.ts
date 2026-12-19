import type { JobDetails } from 'src/hooks/jid/useJobDetails.ts';

import { TARGET_TYPES, type RunCommand } from '../run/command.ts';

const isDict = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value);

/**
 * Rebuilds the command from the job data that Salt stored. Returns null for jobs that weren't
 * published to minions, such as runners, whose data doesn't hold enough to run them again.
 */
export function commandFromLoad(load: unknown): RunCommand | null {
  if (!isDict(load) || typeof load.fun !== 'string' || !load.fun) return null;
  const tgt = Array.isArray(load.tgt) ? load.tgt.join(',') : load.tgt;
  if (typeof tgt !== 'string' || !tgt) return null;
  if (/^(runner|wheel)\./.test(load.fun)) return null;
  const tgtType = Array.isArray(load.tgt) ? 'list' : (load.tgt_type ?? 'glob');
  if (!TARGET_TYPES.includes(tgtType as string)) return null;

  const command: RunCommand = {
    client: 'local',
    async: false,
    batch: '',
    timeout: '',
    tgt,
    tgtType: tgtType as string,
    fun: load.fun,
    args: [],
    kwargs: {},
  };
  (Array.isArray(load.arg) ? load.arg : []).forEach((arg: unknown) => {
    if (isDict(arg) && arg.__kwarg__ === true) {
      const { __kwarg__: _marker, ...kwargs } = arg;
      Object.assign(command.kwargs, kwargs);
    } else {
      command.args.push(arg);
    }
  });
  return command;
}

/** The minions that failed or, when the targets are known, never answered. */
export function unsuccessfulMinions({ load, returns }: JobDetails): string[] {
  const minions = isDict(load) ? (load.Minions ?? load.minions) : undefined;
  const targets = Array.isArray(minions)
    ? minions.filter((id): id is string => typeof id === 'string')
    : [];
  const succeeded = new Set(returns.filter((row) => row.success).map((row) => row.id));
  const candidates = new Set([...targets, ...returns.map((row) => row.id)]);
  return [...candidates].filter((id) => !succeeded.has(id)).sort();
}
