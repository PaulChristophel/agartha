import type { JobDetails } from 'src/hooks/jid/useJobDetails.ts';

import { isKwargs, TARGET_TYPES, type RunCommand } from '../run/command.ts';

const isDict = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value);

/**
 * Rebuilds the command from the job data that Salt stored. Returns null for jobs that weren't
 * published to minions, such as runners, whose data doesn't hold enough to run them again.
 */
export function commandFromLoad(load: unknown): RunCommand | null {
  if (!isDict(load)) return null;
  if (Array.isArray(load.fun)) return combinedFromLoad(load, load.fun);
  if (typeof load.fun !== 'string' || !load.fun) return null;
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
    if (isKwargs(arg)) {
      const { __kwarg__: _marker, ...kwargs } = arg;
      Object.assign(command.kwargs, kwargs);
    } else {
      command.args.push(arg);
    }
  });
  return command;
}

/** Rebuilds a command that ran several functions, with a list of arguments for each. */
function combinedFromLoad(load: Record<string, unknown>, functions: unknown[]) {
  const args: unknown[] = Array.isArray(load.arg) ? load.arg : [];
  const known = functions.every((name) => typeof name === 'string' && name && !name.includes(','));
  if (!known || args.length !== functions.length || !args.every(Array.isArray)) return null;
  if (functions.length === 1) return commandFromLoad({ ...load, fun: functions[0], arg: args[0] });
  const command = commandFromLoad({ ...load, fun: functions.join(','), arg: [] });
  return command && { ...command, args };
}

/** The targeted minions that haven't answered, if the targets are known. */
export function pendingMinions({ targets, returns }: JobDetails): string[] {
  const answered = new Set(returns.map((row) => row.id));
  return (targets ?? []).filter((id) => !answered.has(id)).sort();
}

/** The minions that failed or, when the targets are known, never answered. */
export function unsuccessfulMinions({ targets, returns }: JobDetails): string[] {
  const succeeded = new Set(returns.filter((row) => row.success).map((row) => row.id));
  const candidates = new Set([...(targets ?? []), ...returns.map((row) => row.id)]);
  return [...candidates].filter((id) => !succeeded.has(id)).sort();
}
