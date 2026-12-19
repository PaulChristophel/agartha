import {
  red,
  clean,
  isDict,
  scalar,
  lightYellow,
  formatMinion,
  formatNested,
  isStateReturn,
  isStateFunction,
} from 'src/utils/saltOutput.ts';

import type { RunCommand } from './command.ts';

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
        // salt-ssh wraps each return in its job data.
        const unwrapped =
          command.client === 'ssh' && isDict(value) && 'return' in value && 'jid' in value
            ? value.return
            : value;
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
