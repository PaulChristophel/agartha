import type { PlaybookDetail } from 'src/hooks/playbooks/usePlaybooks.ts';

import { isDict } from 'src/utils/ansi.ts';

import { ask, start, command } from './salt.ts';
import { installRequirements } from './installRequirements.ts';

export interface PlaybookRun {
  tgt: string;
  tgtType: string;
  /** The inventory groups that the minions belong to. */
  groups: string[];
  variables: Record<string, unknown>;
  tags: string;
  skipTags: string;
  check: boolean;
}

export interface Problem {
  minion: string;
  message: string;
}

export interface PlaybookStart {
  jid?: string;
  problems: Problem[];
}

// Only root can write below this folder, so nobody else on a minion can swap files before they run.
const FOLDER = '/var/cache/salt/agartha/playbooks';

/** The name holds the playbook's ID and version, so that a job shows exactly what it ran. */
const baseOf = ({ id, content_version, checksum }: PlaybookDetail) =>
  `${FOLDER}/${id}-v${content_version}-${checksum.slice(0, 12)}`;

/** Finds the stored playbook behind a path on a minion. */
export function playbookFromPath(path: unknown): { id: string; version: string } | null {
  const match =
    typeof path === 'string' && path.startsWith(`${FOLDER}/`)
      ? /^(\d+)-v(\d+)-[0-9a-f]{12}(?:\.yml$|\/)/.exec(path.slice(FOLDER.length + 1))
      : null;
  return match && { id: match[1], version: match[2] };
}

// How long to wait, in milliseconds, for minions that may be down. The others take a second or two.
export const FIRST_ANSWER = 20_000;

// Minions that answered before are up, but unpacking a large project can take them a while.
const NEXT_ANSWER = 120_000;

/** Sorts the minions by whether they can run playbooks. */
export async function checkMinions(tgt: string, tgtType: string) {
  const returned = await ask(
    command({ tgt, tgtType, fun: 'sys.list_functions', args: ['ansible.playbooks'] }),
    FIRST_ANSWER
  );
  const able: string[] = [];
  const unable: string[] = [];
  const silent: string[] = [];
  Object.entries(returned).forEach(([minion, functions]) => {
    if (!Array.isArray(functions)) silent.push(minion);
    else if (functions.includes('ansible.playbooks')) able.push(minion);
    else unable.push(minion);
  });
  return { able: able.sort(), unable: unable.sort(), silent: silent.sort() };
}

interface Target {
  tgt: string;
  tgtType: string;
}

const listOf = (minions: string[]): Target => ({ tgt: minions.join(','), tgtType: 'list' });

/** Runs a step of the copy. Minions where it fails are reported and left out of the next steps. */
async function step(
  target: Target,
  fun: string,
  args: unknown[],
  kwargs: Record<string, unknown>,
  succeeded: (result: unknown) => boolean,
  problems: Problem[],
  patience = NEXT_ANSWER
): Promise<string[]> {
  const returned = await ask(command({ ...target, fun, args, kwargs }), patience);
  const ready: string[] = [];
  Object.entries(returned).forEach(([minion, result]) => {
    if (succeeded(result)) {
      ready.push(minion);
      return;
    }
    const message = isDict(result) ? result.comment : result;
    problems.push({
      minion,
      message: typeof message === 'string' && message ? message : 'The minion did not answer.',
    });
  });
  return ready;
}

const writeFile = (
  target: Target,
  path: string,
  contents: string,
  problems: Problem[],
  patience?: number
) =>
  step(
    target,
    'file.manage_file',
    [path],
    {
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
      contents,
      show_changes: false,
    },
    (result) => isDict(result) && result.result === true,
    problems,
    patience
  );

/** Puts the project's archive on the minions that don't have it yet, and unpacks it. */
async function copyProject(playbook: PlaybookDetail, minions: string[], problems: Problem[]) {
  const base = baseOf(playbook);
  const archive = `${base}.zip`;
  const content = playbook.archive ?? '';
  // Salt repeats the arguments of a job in every return, so the archive is sent only where needed.
  const present = await ask(
    command({
      ...listOf(minions),
      fun: 'file.find',
      args: [FOLDER],
      // The name holds the checksum. The size tells whether the file is complete.
      kwargs: {
        name: archive.slice(FOLDER.length + 1),
        type: 'f',
        size: `${atob(content).length}b`,
        maxdepth: 1,
      },
    }),
    NEXT_ANSWER
  );
  const has = (minion: string) => {
    const found = present[minion];
    return Array.isArray(found) && found.includes(archive);
  };
  const missing = minions.filter((minion) => !has(minion));
  let ready = minions;
  if (missing.length > 0) {
    const received = await step(
      listOf(missing),
      'hashutil.base64_decodefile',
      [],
      { instr: content, outfile: archive },
      (result) => result === true,
      problems
    );
    ready = minions.filter((minion) => has(minion) || received.includes(minion));
  }
  if (ready.length === 0) return [];
  return step(listOf(ready), 'archive.unzip', [archive, base], {}, Array.isArray, problems);
}

const inventoryOf = (groups: string[]) =>
  ['localhost ansible_connection=local', ...groups.flatMap((name) => [`[${name}]`, 'localhost'])]
    .map((line) => `${line}\n`)
    .join('');

/**
 * Copies a playbook to the minions and starts it on those that received it. Each minion runs the
 * playbook on itself, as a member of the chosen groups.
 */
export async function runPlaybook(
  playbook: PlaybookDetail,
  run: PlaybookRun
): Promise<PlaybookStart> {
  const problems: Problem[] = [];
  const groups = [...new Set(run.groups)].sort();
  const base = baseOf(playbook);
  const inventory = `${FOLDER}/inventory${groups.map((name) => `+${name}`).join('')}.ini`;
  const path = playbook.archive ? `${base}/${playbook.entry}` : `${base}.yml`;

  // This also creates the folder.
  let ready = await writeFile(run, inventory, inventoryOf(groups), problems, FIRST_ANSWER);
  if (ready.length === 0 && problems.length === 0)
    throw new Error('No minions matched the target.');
  if (ready.length > 0) {
    ready = playbook.archive
      ? await copyProject(playbook, ready, problems)
      : await writeFile(listOf(ready), path, playbook.content, problems);
  }
  if (ready.length > 0 && playbook.archive && playbook.requirements.length > 0) {
    const { ready: complete, problems: failed } = await installRequirements(playbook, base, ready);
    ready = complete;
    problems.push(...failed);
  }
  if (ready.length === 0) return { problems };

  const { jid } = await start(
    command({
      ...listOf(ready),
      fun: 'ansible.playbooks',
      args: [path],
      kwargs: {
        inventory,
        ...(playbook.archive && { rundir: base }),
        ...(Object.keys(run.variables).length > 0 && { extra_vars: run.variables }),
        ...(run.tags && { tags: run.tags }),
        ...(run.skipTags && { skip_tags: run.skipTags }),
        ...(run.check && { check: true, diff: true }),
      },
    })
  );
  if (!jid) throw new Error('Salt did not start the playbook.');
  return { jid, problems };
}
