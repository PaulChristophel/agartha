import type { PlaybookDetail } from 'src/hooks/playbooks/usePlaybooks.ts';

import { isDict } from 'src/utils/saltOutput.ts';

import { apiClient } from 'src/api/client.ts';

import { buildPayload, type RunCommand } from '../run/command.ts';

export interface PlaybookRun {
  tgt: string;
  tgtType: string;
  variables: Record<string, unknown>;
  tags: string;
  skipTags: string;
  check: boolean;
}

export interface Problem {
  minion: string;
  message: string;
}

// Only root can write below this folder, so nobody else on a minion can swap the file before it runs.
const FOLDER = '/var/cache/salt/agartha/playbooks';

/** The name holds the playbook's ID and version, so that a job shows exactly what it ran. */
const pathOf = ({ id, content_version, checksum }: PlaybookDetail) =>
  `${FOLDER}/${id}-v${content_version}-${checksum.slice(0, 12)}.yml`;

/** Finds the stored playbook behind a path made by pathOf. */
export function playbookFromPath(path: unknown): { id: string; version: string } | null {
  const match =
    typeof path === 'string' && path.startsWith(`${FOLDER}/`)
      ? /\/(\d+)-v(\d+)-[0-9a-f]{12}\.yml$/.exec(path)
      : null;
  return match && { id: match[1], version: match[2] };
}

const command = (change: Partial<RunCommand>): RunCommand => ({
  client: 'local',
  async: false,
  batch: '',
  timeout: '',
  tgt: '',
  tgtType: 'glob',
  fun: '',
  args: [],
  kwargs: {},
  ...change,
});

async function send(value: RunCommand): Promise<Record<string, unknown>> {
  const { data } = await apiClient.post<{ return: unknown[] }>('/api/v1/netapi/', [
    buildPayload(value),
  ]);
  const [returned] = data.return;
  return isDict(returned) ? returned : {};
}

/** Splits the minions by whether they can run playbooks. */
export async function checkMinions(tgt: string, tgtType: string) {
  const returned = await send(
    command({ tgt, tgtType, fun: 'sys.list_functions', args: ['ansible.playbooks'] })
  );
  const able: string[] = [];
  const unable: string[] = [];
  Object.entries(returned).forEach(([minion, functions]) =>
    (Array.isArray(functions) && functions.includes('ansible.playbooks') ? able : unable).push(
      minion
    )
  );
  return { able: able.sort(), unable: unable.sort() };
}

/** Copies the playbook to the minions and reports those that didn't get it. */
async function copy(playbook: PlaybookDetail, { tgt, tgtType }: PlaybookRun) {
  const returned = await send(
    command({
      tgt,
      tgtType,
      fun: 'file.manage_file',
      args: [pathOf(playbook)],
      kwargs: {
        sfn: '',
        ret: null,
        source: null,
        source_sum: null,
        user: null,
        group: null,
        mode: '0600',
        attrs: null,
        saltenv: 'base',
        backup: '',
        makedirs: true,
        dir_mode: '0700',
        contents: playbook.content,
        show_changes: false,
      },
    })
  );
  const ready: string[] = [];
  const problems: Problem[] = [];
  Object.entries(returned).forEach(([minion, result]) => {
    if (isDict(result) && result.result === true) ready.push(minion);
    else {
      const message = isDict(result) ? result.comment : result;
      problems.push({
        minion,
        message: typeof message === 'string' && message ? message : 'The minion did not answer.',
      });
    }
  });
  return { ready, problems };
}

/**
 * Copies a playbook to the minions and starts it on those that received it. Each minion runs the
 * playbook on itself.
 */
export async function runPlaybook(
  playbook: PlaybookDetail,
  run: PlaybookRun
): Promise<{ jid?: string; problems: Problem[] }> {
  const { ready, problems } = await copy(playbook, run);
  if (ready.length === 0) {
    if (problems.length === 0) throw new Error('No minions matched the target.');
    return { problems };
  }
  const returned = await send(
    command({
      async: true,
      tgt: ready.join(','),
      tgtType: 'list',
      fun: 'ansible.playbooks',
      args: [pathOf(playbook)],
      kwargs: {
        inventory: 'localhost,',
        playbook_kwargs: { connection: 'local' },
        ...(Object.keys(run.variables).length > 0 && { extra_vars: run.variables }),
        ...(run.tags && { tags: run.tags }),
        ...(run.skipTags && { skip_tags: run.skipTags }),
        ...(run.check && { check: true, diff: true }),
      },
    })
  );
  if (typeof returned.jid !== 'string') throw new Error('Salt did not start the playbook.');
  return { jid: returned.jid, problems };
}
