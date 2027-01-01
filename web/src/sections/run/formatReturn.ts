import {
  red,
  clean,
  isDict,
  scalar,
  unwrapSsh,
  lightYellow,
  formatMinion,
  formatNested,
  isStateReturn,
  isStateFunction,
} from 'src/utils/saltOutput.ts';

import { type RunCommand, combinedFunctions } from './command.ts';

const NO_MINIONS = red('No minions matched the target. No command was sent, no jid was assigned.');

/** Formats the `return` list of a salt-api response to the given command. */
export function formatReturn(command: RunCommand, returned: unknown[]): string {
  const [first] = returned;

  if (command.client === 'local' || command.client === 'ssh') {
    // A batch returns one item for each minion or sub-batch rather than a single one.
    if (!returned.every(isDict)) return formatNested(returned.length === 1 ? first : returned);
    const minions = returned.flatMap((item) => Object.entries(item));
    if (minions.length === 0) return NO_MINIONS;

    if (command.async && !command.batch && isDict(first) && typeof first.jid === 'string') {
      const ids = Array.isArray(first.minions) ? first.minions : [];
      return [
        `Executed command with job ID: ${lightYellow(clean(first.jid))}`,
        ...(ids.length > 0 ? [formatNested({ minions: ids })] : []),
      ].join('\n');
    }
    return minions
      .map(([id, value]) => {
        const unwrapped = command.client === 'ssh' ? unwrapSsh(value) : value;
        return formatMinion(id, unwrapped, isStateFunction(command.fun));
      })
      .join('\n');
  }

  let result: unknown = returned.length === 1 ? first : returned;
  if (command.async && isDict(result) && typeof result.jid === 'string') {
    return `Executed command with job ID: ${lightYellow(clean(result.jid))}`;
  }
  if (command.client === 'wheel' && isDict(result) && isDict(result.data)) {
    const { data } = result;
    result = 'return' in data ? data.return : data;
    if (data.success === false) return red(scalar(result));
  }
  // Orchestrations and jobs.lookup_jid put the return of each minion or master in an envelope.
  const hosts = isDict(result) && isDict(result.data) ? result.data : result;
  if (isDict(hosts) && Object.values(hosts).some(isStateReturn)) {
    return Object.entries(hosts)
      .map(([id, value]) => formatMinion(id, value, true))
      .join('\n');
  }
  return formatNested(result);
}

// Salt answers with these texts instead of a result.
const ERROR_TEXT =
  /^(Minion did not return|ERROR|Passed invalid arguments|'[^']+' is not available)/;

/** Whether the return of one minion tells that the command failed there. */
function failedThere(value: unknown): boolean {
  if (typeof value === 'string') return ERROR_TEXT.test(value);
  if (isStateReturn(value)) return Object.values(value).some((state) => state.result === false);
  if (isDict(value) && typeof value.retcode === 'number') {
    // salt-ssh wraps the return, which can be a state run, in its job data.
    return value.retcode !== 0 || ('return' in value && failedThere(value.return));
  }
  return false;
}

/**
 * The minions where a command that ran while the request was open failed. Commands that only
 * started a job answer with no results, and their job page tells which minions failed.
 */
export function failedMinions(command: RunCommand, returned: unknown[]): string[] {
  if ((command.client !== 'local' && command.client !== 'ssh') || !returned.every(isDict)) {
    return [];
  }
  if (command.async && !command.batch) return [];
  // Several functions return one result for each.
  const combined = combinedFunctions(command).length > 0;
  // What salt-ssh returns is in an object, unless it never came to that.
  const failed = (value: unknown) =>
    failedThere(value) || (command.client === 'ssh' && !isDict(value));
  return returned
    .flatMap((item) => Object.entries(item))
    .filter(([, value]) =>
      combined && isDict(value) ? Object.values(value).some(failedThere) : failed(value)
    )
    .map(([id]) => id)
    .sort();
}
