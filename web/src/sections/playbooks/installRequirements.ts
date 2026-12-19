import type { JobDetails } from 'src/hooks/jid/useJobDetails.ts';
import type { PlaybookDetail } from 'src/hooks/playbooks/usePlaybooks.ts';

import { clean, isDict } from 'src/utils/ansi.ts';

import { apiClient, isApiError } from 'src/api/client.ts';

import { send, command } from './salt.ts';

const POLL_INTERVAL = 3_000;
const TIME_LIMIT = 15 * 60_000;

/**
 * Installs roles and collections next to the playbook, where Ansible always looks and where they
 * can't affect other playbooks. A finished installation is kept for the next runs of this version.
 */
export function requirementsScript({ entry, requirements }: PlaybookDetail): string {
  const folder = entry.includes('/') ? entry.slice(0, entry.lastIndexOf('/')) : '.';
  const done = `'${folder}/.agartha-requirements'`;
  return [
    'set -e',
    `[ ! -e ${done} ] || exit 0`,
    // Ansible needs UTF-8, but Salt sets the C locale for commands.
    'unset LANG LANGUAGE LC_ALL LC_CTYPE LC_COLLATE LC_MESSAGES LC_MONETARY LC_NUMERIC LC_TIME',
    'unset LC_PAPER LC_NAME LC_ADDRESS LC_TELEPHONE LC_MEASUREMENT LC_IDENTIFICATION',
    ...requirements.map(
      ({ file, type }) =>
        `ansible-galaxy ${type} install -r '${file}' -p '${folder}/${type}s' </dev/null`
    ),
    `touch ${done}`,
  ].join('\n');
}

function failure(result: unknown): string {
  if (!isDict(result)) return typeof result === 'string' && result ? result : 'No details.';
  const output = [result.stderr, result.stdout].find((text) => typeof text === 'string' && text);
  const text = clean(String(output ?? 'No details.')).trim();
  // Skip the warnings that Ansible prints before the error.
  const start = text.search(/^.*\bERROR\b/m);
  return start > 0 ? text.slice(start) : text;
}

/** Waits for the job in Agartha's records, so that no request has to stay open for minutes. */
async function waitForReturns(jid: string, minions: string[]) {
  const deadline = Date.now() + TIME_LIMIT;
  let returns: JobDetails['returns'] = [];
  while (returns.length < minions.length && Date.now() < deadline) {
    await new Promise((resolve) => {
      setTimeout(resolve, POLL_INTERVAL);
    });
    try {
      const { data } = await apiClient.get<JobDetails>(`/api/v1/jobs/${jid}`);
      returns = data.returns.filter(({ id }) => minions.includes(id));
    } catch (error) {
      // The job isn't recorded yet, or the server is briefly unavailable.
      const status = isApiError(error) ? error.status : null;
      if (status !== null && status !== 404 && status < 500) throw error;
    }
  }
  return returns;
}

export async function installRequirements(
  playbook: PlaybookDetail,
  base: string,
  minions: string[]
) {
  const { jid } = await send(
    command({
      async: true,
      tgt: minions.join(','),
      tgtType: 'list',
      fun: 'cmd.run_all',
      args: [requirementsScript(playbook)],
      kwargs: { cwd: base, shell: '/bin/sh', python_shell: true },
    })
  );
  if (typeof jid !== 'string') throw new Error('Salt did not start installing the requirements.');

  const returns = await waitForReturns(jid, minions);
  const ready: string[] = [];
  const problems: { minion: string; message: string }[] = [];
  minions.forEach((minion) => {
    const found = returns.find(({ id }) => id === minion);
    if (!found) {
      problems.push({
        minion,
        message: `The requirements were not installed in time (job ${jid}).`,
      });
    } else if (isDict(found.return) && found.return.retcode === 0) {
      ready.push(minion);
    } else {
      problems.push({
        minion,
        message: `The requirements can’t be installed: ${failure(found.return)}`,
      });
    }
  });
  return { ready, problems };
}
